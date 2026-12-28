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
	// ErrScopeClosed refuses new work. If a cancellation ended the scope, the error also
	// matches its cause.
	ErrScopeClosed = errors.New("program: task scope is closed")
	ErrTaskAborted = errors.New("program: worker exited without returning")
)

// Scope is a lifetime for background work. Closing it cancels the work and drops results
// that were not delivered. Work is started on the UI goroutine. A nil or zero Scope fails
// with [ErrScopeClosed]. A Scope must not be copied after construction.
type Scope struct {
	ctx context.Context //nolint:containedctx // The scope owns cancellation for all resources attached to its lifetime.
	// Admission checks both lifetimes itself, because the cancellation they cause comes
	// later.
	attachmentDone <-chan struct{}
	cancel         context.CancelCauseFunc
	slot           *reservation
	parent         atomic.Pointer[scopeParent]
	closeOnce      sync.Once
}

// Closing releases both callbacks, so that a scope that is kept does not keep the external
// context.
type scopeParent struct {
	done      <-chan struct{}
	propagate func()
	stop      func() bool
}

// ScopeConfig can end a scope before the session does, with a context, an attachment or
// both.
type ScopeConfig struct {
	Context context.Context //nolint:containedctx // This optional lifetime parent is retained by construction, not by an individual request.
	// Attachment may be nil. An empty or ended one is an error.
	Attachment *scene.Attachment
}

// NewScope opens a lifetime for background work.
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
	// An external context can run code that panics before the scope is returned.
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

// Context ends when the scope closes.
func (s *Scope) Context() context.Context { return s.ctx }

// Close cancels the work and drops later results, without waiting for the workers.
func (s *Scope) Close() {
	var parent *scopeParent
	s.closeOnce.Do(func() {
		s.cancel(ErrScopeClosed)
		s.slot.close()
		parent = s.parent.Swap(nil)
	})
	// An external context can call Close again or panic, so everything else comes first.
	if parent != nil {
		parent.stop()
	}
}

// The reservation refers to neither the terminal nor the canvas nor the interface.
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

// TaskState is how the worker ended, whatever was asked of it.
type TaskState uint8

// Only a bare cancellation, deadline or closed scope counts as canceled. A wrapped or
// joined error is a failure.
const (
	TaskRunning TaskState = iota
	TaskSucceeded
	TaskFailed
	TaskCancelled
)

// DeliveryState is what became of the result.
type DeliveryState uint8

// Delivered means that Apply, or the last Consume of a stream, was entered.
const (
	DeliveryPending DeliveryState = iota
	DeliveryDelivered
	DeliveryRevoked
)

type TaskStatus struct {
	ID              uint64
	State           TaskState
	Delivery        DeliveryState
	CancelRequested bool
	Err             error
	DiscardErr      error
}

// Task follows background work. The result goes from Run to Apply and is not kept here. A
// Task must not be copied after construction.
type Task struct {
	mu                      sync.Mutex
	status                  TaskStatus
	cancel                  context.CancelCauseFunc
	done, delivery, settled chan struct{}
	stopDelivery            func() bool
}

// Work passes the result of Run on a worker to Apply on the UI goroutine. Run must honor
// its context. If it panics, the task fails with [ErrTaskAborted], and with the error it
// panicked with. Apply must not block. It is not called once the scope has closed, and its
// panic unwinds the program.
type Work[T any] struct {
	Run   func(context.Context) (T, error)
	Apply func(T, error)
	// Discard receives a result that was not delivered, on the worker. It may block. The
	// program waits for it before it returns the host, and Run reports its error.
	Discard func(T, error) error
}

// Start starts work. A full queue cannot lose its result.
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
	// The scope may be ending while AfterFunc installs its callback.
	task.mu.Lock()
	task.stopDelivery = context.AfterFunc(s.ctx, task.revoke)
	task.mu.Unlock()
	return task, ctx
}

func (t *Task) run[T any](ctx context.Context, run func(context.Context) (T, error), finished func(T, error)) {
	stopCancellation := context.AfterFunc(ctx, t.noteCancellation)
	var value T
	err := ErrTaskAborted
	// Formatting a recovered value can panic again, so it must not share the defer that
	// settles the task.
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
	// Revocation releases what the queued completion holds, even without another turn of
	// the UI goroutine.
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

// Snapshot may be called from any goroutine.
func (t *Task) Snapshot() TaskStatus {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.status
}

// Cancel asks the worker to stop and reports whether it was the first to ask. The worker
// may still succeed, and its result is still delivered. A nil Task reports false.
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

// Done closes when the worker has ended, before its result is applied.
func (t *Task) Done() <-chan struct{} { return t.done }

// Settled closes when the result was applied, discarded or dropped. Without Discard the
// worker of a dropped one may still be running.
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
	t.finishDeliveryLocked()
}

func (t *Task) finishApply() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.finishDeliveryLocked()
}

// A task that is kept must not keep the parent context, which the callback that revokes
// delivery holds.
func (t *Task) finishDeliveryLocked() {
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
