package program

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/counter"
	"github.com/Tangerg/oolong/ui/internal/enum"
)

var (
	// ErrScopeClosed revokes new work and application of later results.
	ErrScopeClosed = errors.New("program: task scope is closed")
	// ErrForeignScope prevents resources crossing runtime ownership boundaries.
	ErrForeignScope = errors.New("program: task scope belongs to another session")
	// ErrTaskAborted settles a worker that exited without returning an outcome.
	ErrTaskAborted = errors.New("program: worker exited without returning")
)

// Scope owns cancellation and delivery eligibility, not the worker's outcome.
// Closing a scope requests cooperative cancellation and revokes UI delivery.
// A Scope must not be copied after construction.
type Scope struct {
	ctx context.Context //nolint:containedctx // The scope owns cancellation for all resources attached to its lifetime.
	// Admission observes external cancellation directly; its bridge may run later.
	externalDone <-chan struct{}
	cancel       context.CancelCauseFunc
	queue        *taskQueue
	slot         *reservation
	attachment   *scene.Attachment
	closeOnce    sync.Once
	stopParent   func() bool
}

// ScopeConfig combines an optional external lifetime with attachment lifetime.
// Either ending revokes result delivery; the runtime remains the parent owner.
type ScopeConfig struct {
	Context context.Context //nolint:containedctx // This optional lifetime parent is retained by construction, not by an individual request.
	// Nil leaves the scope session-bound; a supplied empty or ended lease is invalid.
	Attachment *scene.Attachment
}

// NewScope reserves bounded lifetime capacity before starting its cancellation
// watcher. A detached attachment is rejected before any work is accepted.
func (r *Runtime) NewScope(cfg ScopeConfig) (*Scope, error) {
	p := r.owner()
	if p == nil || p.ctx == nil {
		return nil, ErrStopped
	}
	var attachment *scene.Attachment
	if cfg.Attachment != nil {
		lease := *cfg.Attachment
		if !p.root.Valid(lease.Target()) {
			return nil, ErrScopeClosed
		}
		attachment = &lease
	}
	if cfg.Context != nil && cfg.Context.Err() != nil {
		return nil, context.Cause(cfg.Context)
	}
	slot, err := p.tasks.reserve()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancelCause(p.ctx)
	external := cfg.Context
	scope := &Scope{ctx: ctx, cancel: cancel, queue: p.tasks, slot: slot, attachment: attachment}
	constructed := false
	// External context observation can exit before the scope is returned.
	defer func() {
		if !constructed {
			scope.Close()
		}
	}()
	if external != nil {
		scope.externalDone = external.Done()
		scope.stopParent = context.AfterFunc(external, func() { cancel(context.Cause(external)) })
	}
	var detached <-chan struct{}
	if attachment != nil {
		detached = attachment.Done()
	}
	go func() {
		select {
		case <-ctx.Done():
		case <-detached:
			cancel(ErrScopeClosed)
		}
		scope.Close()
	}()
	constructed = true
	return scope, nil
}

// Context shares cancellation with accepted work without granting UI access.
// A nil or unconstructed scope is a programming error and panics.
func (s *Scope) Context() context.Context {
	if s == nil || s.ctx == nil {
		panic("program: unconstructed task scope")
	}
	return s.ctx
}

// Close requests cancellation and revokes application of later results. It does
// not report a worker as finished or wait for workers to return.
func (s *Scope) Close() {
	if s == nil {
		return
	}
	var stop func() bool
	s.closeOnce.Do(func() {
		s.cancel(ErrScopeClosed)
		s.slot.close()
		stop, s.stopParent = s.stopParent, nil
	})
	// External observation may reenter Close or exit; owned cleanup must already be complete.
	if stop != nil {
		stop()
	}
}

// admit is the one admission rule for work started under a scope: a live
// owner, a scope from this session, and a lifetime that has not ended.
func (r *Runtime) admit(scope *Scope) (*program, error) {
	p := r.owner()
	if p == nil {
		return nil, ErrStopped
	}
	if scope == nil || scope.queue != p.tasks {
		return nil, ErrForeignScope
	}
	if !scope.eligible(p) {
		return nil, ErrScopeClosed
	}
	return p, nil
}

func (s *Scope) eligible(p *program) bool {
	if s == nil || s.queue != p.tasks || s.ctx.Err() != nil {
		return false
	}
	select {
	case <-s.externalDone:
		return false
	default:
	}
	return s.attachment == nil || p.root.Valid(s.attachment.Target())
}

// TaskState records the worker outcome, independently of cancellation requests.
type TaskState uint8

// Worker outcomes change once. Only bare cancellation, deadline or scope closure
// denotes a cancelled outcome; wrapped and joined errors retain a failed outcome.
const (
	TaskRunning TaskState = iota
	TaskSucceeded
	TaskFailed
	TaskCancelled
)

// DeliveryState records whether a completed result reached its current UI owner.
type DeliveryState uint8

// Delivery has its own terminal state because successful work can outlive a view.
// Delivered means Apply was entered, even if it exited by panic or runtime.Goexit.
const (
	DeliveryPending DeliveryState = iota
	DeliveryDelivered
	DeliveryRevoked
)

// TaskStatus is a detached observation of execution, cancellation and delivery.
type TaskStatus struct {
	ID              uint64
	State           TaskState
	Delivery        DeliveryState
	CancelRequested bool
	Err             error
	DiscardErr      error
}

// Task owns execution status. Results move from Run to Apply; the handle does
// not retain a second writable copy of an application result.
// A Task must not be copied after construction.
type Task struct {
	mu                      sync.Mutex
	status                  TaskStatus
	cancel                  context.CancelCauseFunc
	done, delivery, settled chan struct{}
	claimed                 bool
	stopDelivery            func() bool
}

// Work transfers a result from Run on a worker to Apply on the UI owner. Run
// must cooperate with cancellation. A Run panic becomes an ErrTaskAborted failure
// on that task; an error panic remains discoverable via errors.Is. Apply runs
// synchronously, must not block, and may be revoked before entry. An Apply panic
// propagates on the UI owner; it does not change the worker outcome or revoke a
// result already delivered to application code.
type Work[T any] struct {
	Run   func(context.Context) (T, error)
	Apply func(T, error)
	// Discard receives Run's result on its worker if delivery was revoked before
	// Apply began. It may block while releasing the result. The program joins
	// these disposals before returning the host and reports their errors from Run.
	Discard func(T, error) error
}

// Start reserves completion capacity before launching work. Ordinary Post
// saturation cannot lose the result or leave an accepted task permanently busy.
func (r *Runtime) Start[T any](scope *Scope, work Work[T]) (*Task, error) {
	p, err := r.admit(scope)
	if err != nil {
		return nil, err
	}
	if work.Run == nil {
		return nil, errors.New("program: work requires Run")
	}
	slot, err := p.tasks.reserve()
	if err != nil {
		return nil, err
	}
	id, ok := counter.Next(p.nextTask)
	if !ok {
		slot.close()
		return nil, errors.New("program: task identity exhausted")
	}
	p.nextTask = id
	ctx, cancel := context.WithCancelCause(scope.ctx)
	task := &Task{
		status: TaskStatus{ID: p.nextTask}, cancel: cancel,
		done: make(chan struct{}), settled: make(chan struct{}),
	}
	task.delivery = task.settled
	if work.Discard != nil {
		task.delivery = make(chan struct{})
		p.disposals.Add(1)
	}
	// A scope may already be cancelling while AfterFunc installs its callback.
	task.mu.Lock()
	task.stopDelivery = context.AfterFunc(scope.ctx, task.revoke)
	task.mu.Unlock()
	go task.run(ctx, scope, p, slot, work)
	return task, nil
}

func (t *Task) run[T any](ctx context.Context, scope *Scope, p *program, slot *reservation, work Work[T]) {
	stopCancellation := context.AfterFunc(ctx, t.noteCancellation)
	var value T
	err := ErrTaskAborted
	if work.Discard != nil {
		defer p.disposals.Done()
		defer func() {
			discardErr := error(ErrTaskAborted)
			defer func() { t.finishDisposition(p, discardErr) }()
			defer catchWorkerPanic(&discardErr)
			if t.Snapshot().Delivery == DeliveryRevoked {
				discardErr = work.Discard(value, err)
			} else {
				discardErr = nil
			}
		}()
	}
	// Formatting a recovered value can itself exit. Its diagnostics cannot
	// share the defer that must settle the already accepted task.
	defer func() {
		stopCancellation()
		if ctx.Err() != nil {
			t.noteCancellation()
		}
		t.complete(err)
		if work.Apply == nil || t.Snapshot().Delivery != DeliveryPending {
			slot.close()
			t.settle(DeliveryRevoked)
			return
		}
		if !slot.post(func() bool {
			defer slot.close()
			delivery := DeliveryRevoked
			defer func() { t.settle(delivery) }()
			if scope.eligible(p) && t.claimDelivery() {
				delivery = DeliveryDelivered
				work.Apply(value, err)
			}
			return delivery == DeliveryDelivered
		}) {
			slot.close()
			t.settle(DeliveryRevoked)
		} else {
			// Revocation can settle delivery before the owner takes the queued
			// completion. Its captures must not wait for another owner turn to expire.
			select {
			case <-t.delivery:
			case <-p.tasks.done:
				t.settle(DeliveryRevoked)
			}
			slot.close()
		}
	}()
	defer catchWorkerPanic(&err)
	value, err = work.Run(ctx)
}

func catchWorkerPanic(err *error) {
	if v := recover(); v != nil {
		cause, ok := v.(error)
		if !ok {
			cause = fmt.Errorf("panic: %v", v)
		}
		*err = errors.Join(ErrTaskAborted, cause)
	}
}

// Snapshot is safe from any goroutine and never grants access to the result.
func (t *Task) Snapshot() TaskStatus {
	if t == nil {
		return TaskStatus{State: TaskFailed, Delivery: DeliveryRevoked, Err: ErrStopped}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.status
}

// Cancel requests cooperative cancellation once. A worker may still succeed;
// closing its Scope is the operation that independently revokes UI delivery.
func (t *Task) Cancel() bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	if t.status.State != TaskRunning || t.status.CancelRequested {
		t.mu.Unlock()
		return false
	}
	t.status.CancelRequested = true
	cancel := t.cancel
	t.mu.Unlock()
	cancel(context.Canceled)
	return true
}

func (t *Task) noteCancellation() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.status.State == TaskRunning {
		t.status.CancelRequested = true
	}
}

// Done closes on the worker outcome, before application or frame publication.
func (t *Task) Done() <-chan struct{} {
	if t == nil {
		return closedSignal
	}
	return t.done
}

// Settled closes after Apply unwinds or revoked delivery settles. With Discard,
// it includes completion of the disposition. Otherwise a revoked worker may still be running. DeliveryDelivered records entry into Apply, not successful
// completion of application effects or publication of a resulting frame.
func (t *Task) Settled() <-chan struct{} {
	if t == nil {
		return closedSignal
	}
	return t.settled
}

func (t *Task) complete(err error) {
	t.mu.Lock()
	cancel := t.cancel
	t.cancel = nil
	t.status.Err = err
	switch err {
	case nil:
		t.status.State = TaskSucceeded
	case context.Canceled, context.DeadlineExceeded, ErrScopeClosed: //nolint:errorlint // A cancellation branch cannot erase additional worker diagnostics.
		t.status.State = TaskCancelled
	default:
		t.status.State = TaskFailed
	}
	close(t.done)
	t.mu.Unlock()
	cancel(nil)
}

func (t *Task) claimDelivery() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.status.Delivery != DeliveryPending {
		return false
	}
	t.claimed = true
	return true
}

func (t *Task) revoke() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.claimed || t.status.Delivery != DeliveryPending {
		return
	}
	t.finishDelivery(DeliveryRevoked)
}

func (t *Task) settle(delivery DeliveryState) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.status.Delivery != DeliveryPending {
		return
	}
	t.finishDelivery(delivery)
}

// A retained task needs only its receipt after settlement. The callback used
// to revoke delivery otherwise keeps the entire parent context alive.
func (t *Task) finishDelivery(state DeliveryState) {
	t.stopDelivery()
	t.stopDelivery = nil
	t.status.Delivery = state
	close(t.delivery)
}

func (t *Task) finishDisposition(p *program, err error) {
	t.mu.Lock()
	t.status.DiscardErr = err
	close(t.settled)
	t.mu.Unlock()
	if err != nil {
		p.disposalMu.Lock()
		p.disposalErr = errors.Join(p.disposalErr, err)
		p.disposalMu.Unlock()
	}
}

var taskStateNames = [...]string{TaskRunning: "running", TaskSucceeded: "succeeded", TaskFailed: "failed", TaskCancelled: "cancelled"}

func (s TaskState) String() string { return enum.Name(taskStateNames[:], s, "TaskState") }

var deliveryStateNames = [...]string{DeliveryPending: "pending", DeliveryDelivered: "delivered", DeliveryRevoked: "revoked"}

func (s DeliveryState) String() string { return enum.Name(deliveryStateNames[:], s, "DeliveryState") }
