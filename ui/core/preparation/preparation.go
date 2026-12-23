// Package preparation does ahead of a frame what the frame must not wait for: a
// background worker renders streamed documents and lays retained content out at
// the width it is about to be painted at.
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

// Config places a queue in a session. Both fields are required.
type Config struct {
	Runtime *program.Runtime
	// Scope is the queue's lifetime, so a queue has nothing to close itself.
	// Closing the scope cancels the worker and revokes every result: a document
	// still waiting stays as it is, and only its owner can settle it.
	Scope *program.Scope
}

// Queue does one piece of work at a time. A body memoizes its layout and shares
// parts of it with the body rendered after it, so two workers could replace what
// the other had just prepared. A layout goes first, because a frame waits for it.
//
// A Queue belongs to the UI owner. Construct it with New; it must not be copied.
type Queue struct {
	_       identity.NoCopy
	runtime *program.Runtime
	scope   *program.Scope
	// busy lasts until a result has been delivered, so a delivery that asks for more
	// work only adds to what waits.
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

// rendering is a document waiting for its content to be rendered.
type rendering struct {
	document *content.StreamDocument
	render   content.Renderer
}

// Prepare has the content of document rendered and laid out at the current width.
// Call it after a change of the source and after a Refresh. It costs one rendering
// however often the document changed while it waited, and the latest renderer counts.
//
// The document carries the outcome, whether the renderer returned it or the work
// failed or was refused, so subscribing to the document is how to hear of it.
// Once the scope has ended, the refusal has arrived when Prepare returns.
// A refusal changes the document, so do not call Prepare from its notification.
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

// accept lets the document decide. It refuses a result that newer content, a
// Refresh or an Abort has overtaken, and then nobody misses that result.
func (r rendering) accept(result content.Prepared) {
	_ = r.document.Accept(result)
}

// Content is what a frame paints. A base.Transcript is one. It is compared with
// ==, so implement it on a pointer.
type Content interface {
	// Bodies yields everything that has to be laid out before the frame.
	Bodies() iter.Seq[grid.Drawable]
	// ContentRevision changes whenever Bodies yields something else.
	ContentRevision() uint64
	// RetryPublication runs after bodies have been laid out, for content that
	// could not leave for the scrollback without a layout.
	RetryPublication()
}

// frame identifies what one frame paints and how wide it is.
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
// started for, so what it finds out about a frame nobody wants any more ends with that.
type request struct {
	frame
	// err is why the frame cannot be laid out. Asking again would only repeat it.
	err error
}

// Ready reports whether a frame can paint shown at width without laying anything
// out, and otherwise has it laid out. Its delivery then brings the frame back, as
// [program.Runtime.SetFramePreparation] requires of the check that calls Ready.
//
// An error means that the layout failed or will never be made, because the scope
// was closed while the session went on. At the end of a session Ready reports false
// for what is missing. It keeps answering true for what is prepared.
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

// layingOut holds a frame back even when its own width is prepared, because the
// worker may be about to replace that layout with another width's. It asks the
// worker and not the delivery, which a closed scope revokes.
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

// advance starts what comes next unless something is under way.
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

// start runs work and delivers its outcome to the UI owner. Work that is refused
// is delivered as failed before start returns.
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
