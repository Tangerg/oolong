package main

import (
	"errors"

	"github.com/Tangerg/oolong/examples/internal/markdownlook"
	"github.com/Tangerg/oolong/examples/internal/outcome"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/preparation"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	retainedCompletedItems = 8
	maxMarkdownSourceBytes = 1 << 20
	stickyMinRows          = 1
	stickyGapRows          = 1
)

type conversation struct {
	theme      kit.Theme
	publisher  base.TranscriptPublisher
	transcript *base.Transcript
	group      *scene.Group
	render     content.Renderer
	prepare    *preparation.Queue
	// document is the one that still receives text. Earlier ones can be unsettled too.
	document  *content.StreamDocument
	unsettled int
	waiting   []func(error)
	resultErr error
}

type conversationConfig struct {
	Runtime   *program.Runtime
	Scope     *program.Scope
	Theme     kit.Theme
	Locale    string
	Publisher base.TranscriptPublisher
}

func newConversation(cfg conversationConfig) (*conversation, error) {
	c := &conversation{
		theme: cfg.Theme, publisher: cfg.Publisher,
		render: agentMarkdownLook(cfg.Theme, cfg.Locale).Renderer(),
	}
	c.prepare = preparation.New(preparation.Config{Runtime: cfg.Runtime, Scope: cfg.Scope})
	c.group = scene.NewGroup(scene.GroupConfig{Overlay: true})
	if err := c.resetView(); err != nil {
		return nil, err
	}
	if err := cfg.Runtime.SetFramePreparation(func(width, _ int) (bool, error) { return c.prepare.Ready(width, c.transcript) }); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// resetView keeps the previous transcript if it fails.
func (c *conversation) resetView() error {
	var behavior base.TranscriptConfig
	if c.publisher != nil {
		behavior = base.TranscriptConfig{Publisher: c.publisher, PublishPartial: true, KeepCompleted: retainedCompletedItems}
	}
	view := kit.NewTranscript(kit.TranscriptConfig{Behavior: behavior, Scope: c.theme.Scope()})
	transcript := view.Controller()
	transcript.Sticky().SetMinHeight(stickyMinRows)
	transcript.Sticky().SetGap(stickyGapRows)
	view.Element().SetFocusable(nil)
	if err := c.group.Set(scene.Item{Element: view.Element()}); err != nil {
		transcript.Close()
		return err
	}
	c.transcript = transcript
	return nil
}

func (c *conversation) Element() scene.Element { return c.group.Element() }

func (c *conversation) User(prompt string) error {
	if err := c.FinishMarkdown(); err != nil {
		return err
	}
	c.resultErr = nil
	item, err := c.transcript.Add(&kit.Entry{Theme: c.theme, Label: "you", LabelStyle: c.theme.Accent, Body: kit.NewParagraph(prompt, c.theme.Text)})
	if err == nil && item.State() != base.ContentRetired {
		c.transcript.Sticky().Add(item.ID())
	}
	return err
}

func (c *conversation) Append(blocks ...grid.Drawable) error {
	if err := c.FinishMarkdown(); err != nil {
		return err
	}
	for _, block := range blocks {
		if _, err := c.transcript.Add(block); err != nil {
			return err
		}
	}
	return nil
}

func (c *conversation) beginMarkdown() (*base.TranscriptItem, error) {
	document, err := content.NewStreamDocument(content.StreamConfig{MaxSourceBytes: maxMarkdownSourceBytes})
	if err != nil {
		return nil, err
	}
	item, err := c.transcript.AddDocument(document)
	if err != nil {
		return nil, err
	}
	c.document = document
	c.unsettled++
	document.Subscribe(func(change content.DocumentChange) {
		if change.State.Settled() {
			c.settle(change.Err())
		}
	})
	return item, nil
}

// AppendMarkdown does not render the last batch, because SettleRun ends the document and
// renders it then.
func (c *conversation) AppendMarkdown(batch program.ByteBatch) error {
	if c.document == nil {
		if _, err := c.beginMarkdown(); err != nil {
			return err
		}
	}
	if err := c.document.Append(batch.Data); err != nil || batch.Final {
		return err
	}
	c.prepare.Prepare(c.document, c.render)
	return nil
}

func (c *conversation) FinishMarkdown() error { return c.endMarkdown(nil) }

// endMarkdown ends the open document with cause, which the document reports when it has
// settled. It returns cause if no document is open.
func (c *conversation) endMarkdown(cause error) error {
	doc := c.document
	if doc == nil {
		return cause
	}
	c.document = nil
	if err := doc.End(cause); err != nil {
		return errors.Join(cause, err)
	}
	c.prepare.Prepare(doc, c.render)
	return nil
}

func (c *conversation) settle(result error) {
	c.recordFailure(result)
	c.unsettled--
	if c.unsettled > 0 {
		return
	}
	waiting := c.waiting
	c.waiting = nil
	for _, receive := range waiting {
		receive(c.resultErr)
	}
}

// recordFailure does not join a single error, so that a bare context.Canceled is still
// recognized.
func (c *conversation) recordFailure(err error) {
	if err == nil {
		return
	}
	if c.resultErr == nil {
		c.resultErr = err
		return
	}
	c.resultErr = errors.Join(c.resultErr, err)
}

// SettleRun ends the open document and calls receive once, when all documents of the run
// have settled.
func (c *conversation) SettleRun(cause error, receive func(outcome.Outcome)) {
	c.recordFailure(c.endMarkdown(cause))
	c.Settled(func(result error) { receive(c.reportResult(result)) })
}

func (c *conversation) reportResult(result error) outcome.Outcome {
	settled := outcome.Of(result)
	if settled.Kind == outcome.Failed {
		entry := &kit.Entry{Theme: c.theme, Label: "runtime", Body: kit.NewParagraph(settled.Detail, c.theme.Text)}
		if _, err := c.transcript.Add(entry); err != nil {
			c.recordFailure(err)
			return outcome.Of(c.resultErr)
		}
	}
	return settled
}

// Settled calls receive at once if every document has settled.
func (c *conversation) Settled(receive func(error)) {
	if c.unsettled > 0 {
		c.waiting = append(c.waiting, receive)
		return
	}
	receive(c.resultErr)
}

// Reset must not be called while a document is open or unsettled.
func (c *conversation) Reset() error {
	previous := c.transcript
	if err := c.resetView(); err != nil {
		return err
	}
	previous.Close()
	c.resultErr = nil
	return nil
}

func (c *conversation) Close() { c.transcript.Close() }

func agentMarkdownLook(theme kit.Theme, locale string) markdown.Look {
	look := markdownlook.New(theme, locale)
	look.Struck, look.Block = theme.Muted, theme.Sunken
	return look
}
