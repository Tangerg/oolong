package program

import (
	"context"
	"errors"
	"sync"
)

// ErrInvocationAborted means that a callback panicked or exited its goroutine. The panic
// still propagates from Run.
var ErrInvocationAborted = errors.New("program: invoked callback did not return")

// Invoke runs fn on the UI goroutine, in order with Post, and returns its error. It must be
// called from another goroutine.
//
// If ctx ends before fn has begun, fn never runs and the cause is returned. Once fn has
// begun, Invoke waits for it, so fn never runs after Invoke returned. If the program ends
// first, Invoke fails with [ErrStopped], and if fn panics, with [ErrInvocationAborted].
//
// A frame is requested when fn returns. Invoke does not wait for it.
func (d Dispatcher) Invoke(ctx context.Context, fn func() error) error {
	return d.dispatch(ctx, fn, true)
}

// Dispatch is Invoke, but requests a frame only if fn changed the scene, whether or not fn
// failed.
func (d Dispatcher) Dispatch(ctx context.Context, fn func() error) error {
	return d.dispatch(ctx, fn, false)
}

func (d Dispatcher) dispatch(ctx context.Context, fn func() error, invalidate bool) error {
	if fn == nil {
		return errors.New("program: invoke requires a callback")
	}
	if err := ctx.Err(); err != nil {
		return context.Cause(ctx)
	}
	call := &invocation{
		pending: func() (bool, error) {
			if err := ctx.Err(); err != nil {
				return false, context.Cause(ctx)
			}
			return invalidate, fn()
		},
		done: make(chan struct{}),
	}
	if d.tasks == nil {
		return ErrStopped
	}
	if err := d.tasks.enqueue(call.run); err != nil {
		return err
	}
	select {
	case <-call.done:
	case <-ctx.Done():
		call.cancel(context.Cause(ctx))
	case <-d.Done():
		call.cancel(ErrStopped)
	}
	<-call.done
	return call.err
}

// Taking pending under mu decides whether run or cancel completes the call. It also
// releases the callback while a canceled task still waits in the queue.
type invocation struct {
	mu      sync.Mutex
	pending func() (bool, error)
	done    chan struct{}
	err     error
}

func (i *invocation) run() bool {
	i.mu.Lock()
	fn := i.pending
	i.pending = nil
	i.mu.Unlock()
	if fn == nil {
		return false
	}
	err := ErrInvocationAborted
	defer func() { i.complete(err) }()
	changed, err := fn()
	return changed
}

func (i *invocation) cancel(err error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.pending == nil {
		return
	}
	i.pending = nil
	i.complete(err)
}

func (i *invocation) complete(err error) {
	i.err = err
	close(i.done)
}
