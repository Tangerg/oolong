package main

import (
	"context"
	"errors"
	"io"

	"github.com/Tangerg/oolong/examples/internal/outcome"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/kit"
)

func (c *chat) startReply(prompt string) {
	_, err := c.content.Add(&kit.Entry{Theme: c.theme, Label: "you", LabelStyle: c.theme.Accent, Body: kit.NewParagraph(prompt, c.theme.Text)})
	if err != nil {
		c.outcome = outcome.Of(err)
		c.Element().Invalidate()
		return
	}
	c.composer.Controller().Clear()
	c.content.Selection().Clear()
	document, err := c.openReply()
	if err != nil {
		c.settleReply(err)
		return
	}
	_ = c.runtime.Session().SetTitle("receiving")
	source := c.source
	c.producer, err = c.scope.StartStream(program.StreamWork{
		Limit: ingressLimit,
		Produce: func(ctx context.Context, dst io.Writer) error {
			return source(ctx, prompt, dst)
		},
		Consume: func(batch program.ByteBatch) { c.accept(document, batch) },
	})
	if err != nil {
		c.finishReply(err)
		return
	}
	c.Element().Invalidate()
}

// openReply makes a new document the current reply. The document says how the reply
// ended, whether its source, its last rendering or the start of either failed. The
// transcript subscribed first, so by then it shows the settled content.
func (c *chat) openReply() (*content.StreamDocument, error) {
	document, err := content.NewStreamDocument(content.StreamConfig{MaxSourceBytes: maxReplySourceBytes})
	if err != nil {
		return nil, err
	}
	if _, err = c.content.AddDocument(document); err != nil {
		return nil, err
	}
	c.document = document
	document.Subscribe(func(change content.DocumentChange) {
		if c.document == document && change.State.Settled() {
			c.settleReply(change.Err())
		}
	})
	return document, nil
}

// The ingress owner appends each accepted batch once. Rendering consumes immutable
// source snapshots; the preparation queue coalesces pending revisions without
// pretending that cancellation has stopped an executing parser.
func (c *chat) accept(document *content.StreamDocument, batch program.ByteBatch) {
	// Closing an ingress does not withdraw a batch already queued on the UI owner.
	if c.document != document || document.Current().State == content.Finalizing {
		return
	}
	if len(batch.Data) > 0 {
		if err := c.document.Append(batch.Data); err != nil {
			c.finishReply(errors.Join(batch.Err, err))
			return
		}
		c.spinner.Tick()
	}
	if batch.Final {
		c.finishReply(batch.Err)
		return
	}
	c.preparation.Prepare(document, c.render)
}

func (c *chat) finishReply(err error) {
	document := c.document
	if endErr := document.End(err); endErr != nil {
		document.Abort(endErr)
		return
	}
	c.preparation.Prepare(document, c.render)
}

func (c *chat) settleReply(err error) {
	c.document = nil
	c.producer.Cancel()
	c.producer = nil
	c.outcome = outcome.Of(err)
	if c.outcome.Kind == outcome.Failed {
		if _, appendErr := c.content.Add(&kit.Entry{Theme: c.theme, Label: "source", Body: kit.NewParagraph(err.Error(), c.theme.Text)}); appendErr != nil {
			c.outcome = outcome.Of(errors.Join(err, appendErr))
		}
	}
	if c.status().Kind == outcome.Completed {
		_ = c.runtime.Session().Notify("the answer is complete")
	}
	_ = c.runtime.Session().SetTitle("streaming")
	c.Element().Invalidate()
}

func (c *chat) stopSource() {
	if c.producer.Cancel() {
		c.Element().Invalidate()
	}
}
