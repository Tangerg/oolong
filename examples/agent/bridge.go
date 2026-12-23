package main

import (
	"context"
	"io"

	"github.com/Tangerg/oolong/ui/core/program"
)

// agentBridge passes the output of a run to the UI goroutine. Text goes through the bounded
// stream of the run. The other calls wait until the UI goroutine has handled them, so they
// stay in order with earlier text.
type agentBridge struct {
	io.Writer
	dispatch program.Dispatcher
	owner    *agent
	run      *agentRun
}

func (b *agentBridge) Step(ctx context.Context, update stepUpdate) error {
	return b.post(ctx, func() error { return b.owner.workflow.Apply(update) })
}

func (b *agentBridge) Tool(ctx context.Context, result toolResult) error {
	return b.post(ctx, func() error { return b.owner.showTool(result) }) //nolint:contextcheck // ctx governs dispatch admission; a claimed UI callback uses the session scope to finish its visible transition.
}

func (b *agentBridge) Review(ctx context.Context, proposal changeProposal) (bool, error) {
	request := newReviewRequest(ctx, proposal)
	if err := b.post(ctx, func() error { return b.owner.openReview(request) }); err != nil { //nolint:contextcheck // Request cancellation governs admission and the reply wait; UI callbacks use the session scope.
		return false, err
	}
	select {
	case <-request.done:
	case <-b.dispatch.Done():
		select {
		case <-request.done:
		default:
			return false, program.ErrStopped
		}
	}
	return request.approved, request.err
}

// post fails once the run has stopped streaming, so that a late call cannot change a
// finished run or the one after it.
func (b *agentBridge) post(ctx context.Context, fn func() error) error {
	return b.dispatch.Invoke(ctx, func() error {
		if !b.owner.streaming(b.run) {
			return context.Canceled
		}
		return fn()
	})
}
