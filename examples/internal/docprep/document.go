package docprep

import (
	"context"
	"errors"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/program"
)

type documentRequest struct {
	document *content.StreamDocument
	source   content.SourceSnapshot
	render   content.Renderer
	finished func(error)
}

// Resolve at admission and again when the worker is free. The document may
// have accepted a result or been aborted while another request was running.
func (request *documentRequest) resolve() bool {
	if request.document.NeedsPreparation() {
		return false
	}
	if current := request.document.Current(); current.State.Settled() && request.finished != nil {
		finished := request.finished
		request.finished = nil
		finished(current.Err())
	}
	return true
}

func (request *documentRequest) start(q *Queue, active *execution) (*program.Task, error) {
	// A snapshot taken now covers the latest source and builds on the body the
	// work that just finished had accepted, not on whatever was shown at Prepare.
	request.source = request.document.Snapshot()
	source, render := request.source, request.render
	width, _ := q.runtime.Size()
	prepare := func(ctx context.Context, sourceText string, earlier grid.Drawable) (grid.Drawable, error) {
		body, err := render(ctx, sourceText, earlier)
		if grid.IsNilDrawable(body) {
			return body, err
		}
		if layoutErr := grid.PrepareWidth(ctx, body, width); layoutErr != nil {
			return nil, errors.Join(err, layoutErr)
		}
		return body, err
	}
	return q.launch(active, func(ctx context.Context) (content.Prepared, error) {
		return source.Prepare(ctx, prepare), nil
	}, func(prepared content.Prepared, err error) {
		request.accept(q, prepared, err)
	})
}

func (request *documentRequest) reject(q *Queue, err error) {
	if !request.accept(q, content.Prepared{}, err) && request.document != nil {
		q.failed(err)
	}
}

func (request *documentRequest) accept(q *Queue, prepared content.Prepared, workErr error) bool {
	if workErr != nil {
		prepared = request.source.Failed(workErr)
	}
	if err := request.document.Accept(prepared); err != nil && !errors.Is(err, content.ErrStalePreparation) {
		q.failed(err)
		return true
	}
	if request.source.Final() && request.finished != nil {
		return request.resolve()
	}
	return false
}

func (request *documentRequest) release() {
	*request = documentRequest{}
}
