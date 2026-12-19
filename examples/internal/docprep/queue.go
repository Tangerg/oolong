// Package docprep admits one actual worker at a time. Cancellation cannot release
// that admission; pending render requests coalesce by document.
package docprep

import (
	"context"
	"errors"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/program"
)

const maxPendingDocuments = 64

var ErrCapacity = errors.New("docprep: pending document budget exhausted")

type request interface {
	start(queue *Queue, active *execution) (*program.Task, error)
	reject(queue *Queue, err error)
	release()
}

// Clearing callbacks leaves the worker kind visible until it exits: a layout
// may still be changing a cache required by the next frame.
type execution struct {
	request  request
	task     *program.Task
	released bool
}

func (e *execution) release() {
	if !e.released {
		e.request.release()
		e.released = true
	}
}

// Queue belongs to the UI owner. Runtime owns worker outcomes and delivery;
// StreamDocument alone owns source revisions and accepted preparation results.
type Queue struct {
	runtime       *program.Runtime
	scope         *program.Scope
	active        *execution
	documents     []*documentRequest
	layout        *layoutRequest
	layoutFailure *layoutFailure
	after         []func()
	failed        func(error)
	closed        bool
	pumping       bool
}

type Config struct {
	Runtime *program.Runtime
	Scope   *program.Scope
	// Failed receives source scheduling failures without a final callback.
	// Finished owns final document outcomes; Ready reports retained layout errors.
	Failed func(error)
}

func New(cfg Config) *Queue {
	if cfg.Runtime == nil || cfg.Scope == nil || cfg.Failed == nil {
		panic("docprep: runtime, scope and failure receiver are required")
	}
	return &Queue{runtime: cfg.Runtime, scope: cfg.Scope, failed: cfg.Failed}
}

// Prepare coalesces work by document. Refresh the document first when changing
// the renderer. A newer request keeps the previous final callback unless it
// supplies a replacement. Immediate refusal returns the error without calling
// finished and aborts a document awaiting its first final result.
func (q *Queue) Prepare(document *content.StreamDocument, render content.Renderer, finished func(error)) error {
	if document == nil {
		return errors.New("docprep: document is nil")
	}
	err := q.AdmissionError()
	if err == nil {
		next := &documentRequest{document: document, render: render, finished: finished}
		if next.resolve() {
			return nil
		}
		err = q.enqueue(next)
	}
	if err != nil && document.Current().State == content.Finalizing {
		return document.Abort(err).Err()
	}
	return err
}

// A running preview can still land as progress as the source grows. Let it
// finish and leave the decision to Accept, which also knows when a display
// refresh or source correction revoked the snapshot.
func (q *Queue) enqueue(next *documentRequest) error {
	for _, pending := range q.documents {
		if pending.document == next.document {
			pending.render = next.render
			if next.finished != nil {
				pending.finished = next.finished
			}
			return nil
		}
	}
	var running *documentRequest
	if q.active != nil {
		running, _ = q.active.request.(*documentRequest)
		if running != nil && next.document.IsCurrent(running.source) {
			if next.finished != nil {
				running.finished = next.finished
			}
			return nil
		}
	}
	if len(q.documents) == maxPendingDocuments {
		return ErrCapacity
	}
	// The newest request inherits responsibility for the document's final
	// callback even if a refresh superseded the running snapshot.
	if running != nil && running.document == next.document {
		if next.finished == nil {
			next.finished = running.finished
		}
		running.finished = nil
	}
	q.documents = append(q.documents, next)
	q.start()
	return nil
}

// AdmissionError reports a closed queue or scope before adding source.
// Capacity depends on the document and is checked when Prepare admits it.
func (q *Queue) AdmissionError() error {
	if q.closed {
		return program.ErrScopeClosed
	}
	return context.Cause(q.scope.Context())
}

func (q *Queue) start() {
	if q.pumping || q.active != nil || q.closed {
		return
	}
	q.pumping = true
	defer func() { q.pumping = false }()
	for !q.closed && q.active == nil {
		next := q.take()
		if next == nil {
			if len(q.after) == 0 {
				return
			}
			fn := q.after[0]
			q.after[0], q.after = nil, q.after[1:]
			fn()
			continue
		}
		active := &execution{request: next}
		q.active = active
		task, err := next.start(q, active)
		if err == nil {
			active.task = task
			return
		}
		q.deliver(active, func() { next.reject(q, err) })
	}
}

func (q *Queue) take() request {
	for q.layout == nil && len(q.documents) > 0 {
		next := q.documents[0]
		q.documents[0], q.documents = nil, q.documents[1:]
		if !next.resolve() {
			return next
		}
	}
	if q.layout != nil {
		next := q.layout
		q.layout = nil
		return next
	}
	return nil
}

func (q *Queue) launch[T any](active *execution, run func(context.Context) (T, error), apply func(T, error)) (*program.Task, error) {
	return q.scope.Start(program.Work[T]{
		Run: run,
		Apply: func(result T, err error) {
			q.deliver(active, func() { apply(result, err) })
			q.start()
		},
	})
}

// Even synchronous refusal can notify a subscriber that clears the queue.
// Keep the request revocable until its entire delivery has returned.
func (q *Queue) deliver(active *execution, apply func()) {
	defer func() {
		active.release()
		q.active = nil
	}()
	if !active.released {
		apply()
	}
}

func (q *Queue) releaseRevoked() {
	active := q.active
	if active == nil || active.task == nil {
		return
	}
	select {
	case <-active.task.Done():
		if active.task.Snapshot().Delivery == program.DeliveryRevoked {
			q.Clear()
			q.active = nil
		}
	default:
	}
}

// After waits for actual worker completion while this queue's scope remains live.
// Clear and Close revoke callbacks; scope closure revokes runtime delivery.
func (q *Queue) After(fn func()) error {
	if err := q.AdmissionError(); err != nil {
		return err
	}
	if fn == nil {
		return nil
	}
	q.after = append(q.after, fn)
	q.start()
	return nil
}

// Clear revokes result delivery without admitting work over an executing worker.
func (q *Queue) Clear() {
	q.documents, q.after, q.layout = nil, nil, nil
	if q.active != nil {
		q.active.release()
		q.active.task.Cancel()
	}
}

func (q *Queue) Close() {
	if q.closed {
		return
	}
	q.closed = true
	q.Clear()
	q.active, q.layoutFailure = nil, nil
	q.runtime, q.scope, q.failed = nil, nil, nil
}
