package program

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/enum"
)

var (
	// ErrScopeClosed revokes new work and application of later results.
	// When cancellation ends a scope, admission errors also match its cause
	// through errors.Is, even before the external notification runs.
	ErrScopeClosed = errors.New("program: task scope is closed")
	// ErrTaskAborted settles a worker that exited without returning an outcome.
	ErrTaskAborted = errors.New("program: worker exited without returning")
)

// Scope owns cancellation and delivery eligibility, not the worker's outcome.
// Closing a scope requests cooperative cancellation and revokes UI delivery.
// Start, StartStream, After and Every belong to the UI owner that created the scope.
// A nil or zero Scope refuses admission with ErrScopeClosed.
// A Scope must not be copied after construction.
type Scope struct {
	ctx context.Context //nolint:containedctx // The scope owns cancellation for all resources attached to its lifetime.
	// Admission observes both lifetimes directly while their cancellation bridges catch up.
	attachmentDone <-chan struct{}
	cancel         context.CancelCauseFunc
	slot           *reservation
	parent         atomic.Pointer[scopeParent]
	closeOnce      sync.Once
}

// Close releases both callbacks together so a retained scope cannot keep the
// external context alive. Admission can observe Done before AfterFunc runs.
type scopeParent struct {
	done      <-chan struct{}
	propagate func()
	stop      func() bool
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
	if p == nil {
		return nil, ErrStopped
	}
	var attachmentDone <-chan struct{}
	if cfg.Attachment != nil {
		lease := *cfg.Attachment
		if p.root == nil || !p.root.Valid(lease.Target()) {
			return nil, ErrScopeClosed
		}
		attachmentDone = lease.Done()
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
	scope := &Scope{ctx: ctx, cancel: cancel, slot: slot, attachmentDone: attachmentDone}
	constructed := false
	// External context observation can exit before the scope is returned.
	defer func() {
		if !constructed {
			scope.Close()
		}
	}()
	if external != nil {
		parent := &scopeParent{done: external.Done(), propagate: func() { cancel(context.Cause(external)) }}
		parent.stop = context.AfterFunc(external, parent.propagate)
		scope.parent.Store(parent)
	}
	go func() {
		select {
		case <-ctx.Done():
		case <-attachmentDone:
			cancel(ErrScopeClosed)
		}
		scope.Close()
	}()
	constructed = true
	return scope, nil
}

// Context shares cancellation with accepted work without granting UI access.
func (s *Scope) Context() context.Context { return s.ctx }

// Close requests cancellation and revokes application of later results. It does
// not report a worker as finished or wait for workers to return.
func (s *Scope) Close() {
	var parent *scopeParent
	s.closeOnce.Do(func() {
		s.cancel(ErrScopeClosed)
		s.slot.close()
		parent = s.parent.Swap(nil)
	})
	// External observation may reenter Close or exit; owned cleanup must already be complete.
	if parent != nil {
		parent.stop()
	}
}

// reserve charges the same session that admitted the scope. The reservation
// carries no reference back to the terminal, canvas or application tree.
func (s *Scope) reserve() (*reservation, error) {
	if s == nil || s.slot == nil {
		return nil, ErrScopeClosed
	}
	if s.eligible() {
		return s.slot.queue.reserve()
	}
	cause := context.Cause(s.ctx)
	if cause == nil {
		return nil, ErrScopeClosed
	}
	if errors.Is(cause, ErrScopeClosed) {
		return nil, cause
	}
	return nil, errors.Join(ErrScopeClosed, cause)
}

func (s *Scope) eligible() bool {
	parent := s.parent.Load()
	if s.ctx.Err() != nil {
		return false
	}
	if parent != nil {
		select {
		case <-parent.done:
			parent.propagate()
			return false
		default:
		}
	}
	select {
	case <-s.attachmentDone:
		return false
	default:
		return true
	}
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
// Delivered means Apply or a stream's final Consume was entered, including panic or runtime.Goexit.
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
func (s *Scope) Start[T any](work Work[T]) (*Task, error) {
	if work.Run == nil {
		return nil, errors.New("program: work requires Run")
	}
	slot, err := s.reserve()
	if err != nil {
		return nil, err
	}
	task, ctx := s.newTask(slot.queue, work.Discard != nil)
	go task.run(ctx, work.Run, func(value T, err error) {
		task.deliver(s, slot, work, value, err)
	})
	return task, nil
}

func (s *Scope) newTask(q *taskQueue, discard bool) (*Task, context.Context) {
	q.nextTask++
	ctx, cancel := context.WithCancelCause(s.ctx)
	task := &Task{
		status: TaskStatus{ID: q.nextTask}, cancel: cancel,
		done: make(chan struct{}), settled: make(chan struct{}),
	}
	task.delivery = task.settled
	if discard {
		task.delivery = make(chan struct{})
		q.disposals.Add(1)
	}
	// A scope may already be cancelling while AfterFunc installs its callback.
	task.mu.Lock()
	task.stopDelivery = context.AfterFunc(s.ctx, task.revoke)
	task.mu.Unlock()
	return task, ctx
}

func (t *Task) run[T any](ctx context.Context, run func(context.Context) (T, error), finished func(T, error)) {
	stopCancellation := context.AfterFunc(ctx, t.noteCancellation)
	var value T
	err := ErrTaskAborted
	// Formatting a recovered value can itself exit. Its diagnostics cannot
	// share the defer that must settle the already accepted task.
	defer func() {
		stopCancellation()
		if ctx.Err() != nil {
			t.noteCancellation()
		}
		t.complete(err)
		finished(value, err)
	}()
	defer catchWorkerPanic(&err)
	value, err = run(ctx)
}

func (t *Task) deliver[T any](scope *Scope, slot *reservation, work Work[T], value T, err error) {
	if work.Discard != nil {
		defer slot.queue.disposals.Done()
		defer func() {
			discardErr := ErrTaskAborted
			defer func() { t.finishDisposition(slot.queue, discardErr) }()
			defer catchWorkerPanic(&discardErr)
			if t.Snapshot().Delivery == DeliveryRevoked {
				discardErr = work.Discard(value, err)
			} else {
				discardErr = nil
			}
		}()
	}
	if work.Apply == nil || t.Snapshot().Delivery != DeliveryPending {
		slot.close()
		t.revoke()
		return
	}
	if !slot.post(func() bool {
		defer slot.close()
		return t.apply(scope, func() { work.Apply(value, err) })
	}) {
		slot.close()
		t.revoke()
		return
	}
	// Shutdown cancels the scope. Revocation can release the queued
	// completion's captures even when there is no later owner turn.
	<-t.delivery
	slot.close()
}

func (t *Task) apply(scope *Scope, fn func()) bool {
	if !scope.eligible() {
		t.revoke()
		return false
	}
	if !t.claimDelivery() {
		return false
	}
	defer t.finishApply()
	fn()
	return true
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
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.status
}

// Cancel requests cooperative cancellation once. A worker may still succeed;
// closing its Scope is the operation that independently revokes UI delivery.
// A nil Task is one that was never started and reports false.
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
func (t *Task) Done() <-chan struct{} { return t.done }

// Settled closes after Apply or a stream's final Consume unwinds, or on revocation. With Discard,
// it includes completion of the disposition. Otherwise a revoked worker may still be running. DeliveryDelivered records entry into Apply, not successful
// completion of application effects or publication of a resulting frame.
func (t *Task) Settled() <-chan struct{} { return t.settled }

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
	t.status.Delivery = DeliveryDelivered
	return true
}

func (t *Task) revoke() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.status.Delivery != DeliveryPending {
		return
	}
	t.status.Delivery = DeliveryRevoked
	t.finishDelivery()
}

func (t *Task) finishApply() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.finishDelivery()
}

// A retained task needs only its receipt after settlement. The callback used
// to revoke delivery otherwise keeps the entire parent context alive.
func (t *Task) finishDelivery() {
	t.stopDelivery()
	t.stopDelivery = nil
	close(t.delivery)
}

func (t *Task) finishDisposition(q *taskQueue, err error) {
	t.mu.Lock()
	t.status.DiscardErr = err
	close(t.settled)
	t.mu.Unlock()
	if err != nil {
		q.mu.Lock()
		q.disposalErr = errors.Join(q.disposalErr, err)
		q.mu.Unlock()
	}
}

var taskStateNames = [...]string{TaskRunning: "running", TaskSucceeded: "succeeded", TaskFailed: "failed", TaskCancelled: "cancelled"}

func (s TaskState) String() string { return enum.Name(taskStateNames[:], s, "TaskState") }

var deliveryStateNames = [...]string{DeliveryPending: "pending", DeliveryDelivered: "delivered", DeliveryRevoked: "revoked"}

func (s DeliveryState) String() string { return enum.Name(deliveryStateNames[:], s, "DeliveryState") }
