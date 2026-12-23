// Package preparation renders documents and lays out content on a worker, ahead of the
// frame that paints them.
package preparation

import (
	"context"
	"errors"
	"iter"
	"slices"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

type Config struct {
	Runtime *program.Runtime
	// Scope ends the queue. Closing it cancels the worker and drops every result, and a
	// document that still waits stays as it is.
	Scope *program.Scope
}

// Queue does one piece of work at a time, because a body shares layouts with the one
// rendered after it and two workers could replace each other's. A layout goes before a
// rendering, because a frame waits for it.
//
// A Queue belongs to the UI goroutine. Create it with [New]. It must not be copied.
type Queue struct {
	_       identity.NoCopy
	runtime *program.Runtime
	scope   *program.Scope
	// busy lasts until a result is delivered, so work asked for by the delivery waits.
	busy      bool
	documents []rendering
	// wanted is the latest frame until nothing in it is left to lay out.
	wanted *request
	layout *program.Task
}

// New panics without a runtime or a scope.
func New(cfg Config) *Queue {
	if cfg.Runtime == nil || cfg.Scope == nil {
		panic("preparation: runtime and scope are required")
	}
	return &Queue{runtime: cfg.Runtime, scope: cfg.Scope}
}

type rendering struct {
	document *content.StreamDocument
	render   content.Renderer
}

// Prepare has document rendered and laid out at the current width. Call it after a change
// of the source and after a Refresh. Calls made while the document waits share one
// rendering with the latest renderer.
//
// The document reports the outcome, including a failure and a refusal of the work. After
// the end of the scope that refusal arrives before Prepare returns. It changes the
// document, so do not call Prepare from the document's notification.
func (q *Queue) Prepare(document *content.StreamDocument, render content.Renderer) {
	next := rendering{document: document, render: render}
	if cause := context.Cause(q.scope.Context()); cause != nil {
		next.accept(document.Snapshot().Failed(cause))
		return
	}
	waiting := slices.IndexFunc(q.documents, func(other rendering) bool { return other.document == document })
	if waiting < 0 {
		q.documents = append(q.documents, next)
	} else {
		q.documents[waiting] = next
	}
	q.advance()
}

// The document refuses a result that newer content, a Refresh or an Abort has overtaken.
// Nobody misses that one.
func (r rendering) accept(result content.Prepared) {
	_ = r.document.Accept(result)
}

// Content is what a frame paints, such as a base.Transcript. It is compared with ==, so
// implement it on a pointer.
type Content interface {
	// Bodies yields everything the frame needs laid out.
	Bodies() iter.Seq[grid.Drawable]
	// ContentRevision changes whenever Bodies yields something else.
	ContentRevision() uint64
	// RetryPublication runs after a layout, for content that needed one to leave for the
	// scrollback.
	RetryPublication()
}

type frame struct {
	content  Content
	revision uint64
	width    int
}

func frameOf(shown Content, width int) frame {
	return frame{content: shown, revision: shown.ContentRevision(), width: width}
}

func (f frame) unprepared() iter.Seq[grid.Drawable] {
	return func(yield func(grid.Drawable) bool) {
		for body := range f.content.Bodies() {
			if _, prepared := grid.PreparedLayout(body, f.width); !prepared && !yield(body) {
				return
			}
		}
	}
}

func (f frame) prepared() bool {
	for range f.unprepared() {
		return false
	}
	return true
}

// request is a frame that has to be laid out. A worker reports to the request it was
// started for, so a failure ends with the frame it was about.
type request struct {
	frame
	// err is why the frame cannot be laid out. Asking again would only repeat it.
	err error
}

// Ready reports whether a frame can paint shown at width without laying anything out, and
// otherwise has it laid out. The result brings the frame back, as
// [program.Runtime.SetFramePreparation] requires.
//
// Ready fails if the layout failed, or if the scope was closed before the session ended.
// At the end of a session it reports false for what is missing.
func (q *Queue) Ready(width int, shown Content) (bool, error) {
	asked := frameOf(shown, width)
	if asked.prepared() {
		q.wanted = nil
		return !q.layingOut(), nil
	}
	if cause := context.Cause(q.scope.Context()); cause != nil {
		q.wanted = nil
		if errors.Is(cause, program.ErrScopeClosed) {
			return false, cause
		}
		return false, nil
	}
	current := q.wanted
	if current == nil || current.frame != asked {
		current = &request{frame: asked}
		q.wanted = current
		q.advance()
	}
	return false, current.err
}

// layingOut holds a frame back even if its own width is prepared, because the worker may
// be about to replace that layout. It asks the worker, because a closed scope revokes the
// delivery.
func (q *Queue) layingOut() bool {
	if q.layout == nil {
		return false
	}
	select {
	case <-q.layout.Done():
		q.layout = nil
		return false
	default:
		return true
	}
}

func (q *Queue) advance() {
	for !q.busy {
		switch {
		case q.wanted != nil && q.wanted.err == nil:
			q.layOut(q.wanted)
		case len(q.documents) > 0:
			next := q.documents[0]
			q.documents = slices.Delete(q.documents, 0, 1)
			q.render(next)
		default:
			return
		}
	}
}

func (q *Queue) render(next rendering) {
	// The document may have been settled or prepared since it was asked for.
	if !next.document.NeedsPreparation() {
		return
	}
	// Taken now, the snapshot has the latest source and builds on the latest body.
	source := next.document.Snapshot()
	width, _ := q.runtime.Size()
	q.start(func(ctx context.Context) (content.Prepared, error) {
		return source.Prepare(ctx, func(ctx context.Context, text string, earlier grid.Drawable) (grid.Drawable, error) {
			body, err := next.render(ctx, text, earlier)
			if layoutErr := grid.PrepareWidth(ctx, body, width); layoutErr != nil {
				return nil, errors.Join(err, layoutErr)
			}
			return body, err
		}), nil
	}, func(result content.Prepared, err error) {
		if err != nil {
			result = source.Failed(err)
		}
		next.accept(result)
	})
}

func (q *Queue) layOut(next *request) {
	// The content can have changed since the frame asked.
	bodies := slices.Collect(next.unprepared())
	if len(bodies) == 0 {
		q.wanted = nil
		return
	}
	q.layout = q.start(func(ctx context.Context) (struct{}, error) {
		for _, body := range bodies {
			if err := grid.PrepareWidth(ctx, body, next.width); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	}, func(_ struct{}, err error) {
		if err != nil {
			next.err = err
			return
		}
		next.content.RetryPublication()
	})
}

// start delivers the outcome of work on the UI goroutine. Work that is refused is
// delivered as failed before start returns.
func (q *Queue) start[T any](work func(context.Context) (T, error), deliver func(T, error)) *program.Task {
	q.busy = true
	task, err := q.scope.Start(program.Work[T]{Run: work, Apply: func(result T, err error) {
		deliver(result, err)
		q.busy = false
		q.advance()
	}})
	if err != nil {
		var none T
		deliver(none, err)
		q.busy = false
	}
	return task
}
