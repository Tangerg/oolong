package main

import (
	"errors"

	"github.com/Tangerg/oolong/examples/internal/docprep"
	"github.com/Tangerg/oolong/examples/internal/markdownlook"
	"github.com/Tangerg/oolong/examples/internal/outcome"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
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

// conversation composes a stream document with one transcript and one publisher.
// Only receiving source remains revisable; an accepted final capture has a receipt
// and no longer keeps its source bytes alive through the live transcript.
type conversation struct {
	theme      kit.Theme
	glyphs     kit.Glyphs
	publisher  base.TranscriptPublisher
	transcript *base.Transcript
	group      *scene.Group
	render     content.Renderer
	document   *content.StreamDocument
	prepare    *docprep.Queue
	resultErr  error
}

type conversationConfig struct {
	Runtime   *program.Runtime
	Scope     *program.Scope
	Theme     kit.Theme
	Glyphs    kit.Glyphs
	Locale    string
	Publisher base.TranscriptPublisher
}

func newConversation(cfg conversationConfig) (*conversation, error) {
	c := &conversation{
		theme: cfg.Theme, glyphs: cfg.Glyphs, publisher: cfg.Publisher,
		render: agentMarkdownLook(cfg.Theme, cfg.Locale).Renderer(),
	}
	c.prepare = docprep.New(docprep.Config{Runtime: cfg.Runtime, Scope: cfg.Scope, Failed: c.recordFailure})
	c.group = scene.NewGroup(scene.GroupConfig{Overlay: true})
	if err := c.resetView(); err != nil {
		c.prepare.Close()
		return nil, err
	}
	if err := cfg.Runtime.SetFramePreparation(func(width, _ int) (bool, error) { return c.prepare.Ready(width, c.transcript) }); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// resetView installs a fresh transcript. The previous one stays installed when
// construction fails, so a refused reset leaves the conversation usable.
func (c *conversation) resetView() error {
	var behavior base.TranscriptConfig
	if c.publisher != nil {
		behavior = base.TranscriptConfig{Publisher: c.publisher, PublishPartial: true, KeepCompleted: retainedCompletedItems}
	}
	view := kit.NewTranscript(kit.TranscriptConfig{Behavior: behavior, Scope: c.theme.Scope(), Glyphs: c.glyphs})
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
	if err == nil {
		c.document = document
	}
	return item, err
}

// AppendMarkdown only schedules previews for intermediate batches. The run
// seals the last batch with its source error, preparing that revision once.
func (c *conversation) AppendMarkdown(batch program.ByteBatch) error {
	if err := c.prepare.AdmissionError(); err != nil {
		return err
	}
	if c.document == nil {
		if _, err := c.beginMarkdown(); err != nil {
			return err
		}
	}
	doc := c.document
	if err := doc.Append(batch.Data); err != nil || batch.Final {
		return err
	}
	if err := c.prepare.Prepare(doc, c.render, nil); err != nil {
		// This application stops the source on preview refusal. Settle it
		// here so finishing the run cannot resubmit the refused work.
		c.document = nil
		return doc.Abort(err).Err()
	}
	return nil
}

// FinishMarkdown admits a boundary before another entry or a review.
func (c *conversation) FinishMarkdown() error {
	if err := c.prepare.AdmissionError(); err != nil {
		return err
	}
	return c.endMarkdown(nil)
}

// A document owns both source and preparation errors. The final result
// arrives through the callback, or synchronously if admission fails.
func (c *conversation) endMarkdown(cause error) error {
	doc := c.document
	if doc == nil {
		return cause
	}
	c.document = nil
	if err := doc.End(cause); err != nil {
		return errors.Join(cause, err)
	}
	return c.prepare.Prepare(doc, c.render, c.recordFailure)
}

// A single error must retain its identity so a cancelled source stays cancelled.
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

// SettleRun closes the source and delivers a single outcome that includes
// documents sealed earlier in the run, before a tool review.
func (c *conversation) SettleRun(cause error, receive func(outcome.Outcome)) {
	// A closed scope cannot take a final job or a continuation.
	err := c.prepare.AdmissionError()
	if err == nil {
		c.recordFailure(c.endMarkdown(cause))
		err = c.Settled(func(result error) { receive(c.reportResult(result)) })
	} else {
		c.recordFailure(cause)
	}
	if err != nil {
		c.recordFailure(err)
		receive(outcome.Of(c.resultErr))
	}
}

// Only a live queue can deliver here. No document remains open.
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

func (c *conversation) Settled(receive func(error)) error {
	return c.prepare.After(func() { receive(c.resultErr) })
}

func (c *conversation) Reset() error {
	previous := c.transcript
	if err := c.resetView(); err != nil {
		return err
	}
	c.prepare.Clear()
	previous.Close()
	c.document, c.resultErr = nil, nil
	return nil
}

func (c *conversation) Close() {
	c.prepare.Close()
	c.transcript.Close()
}

func agentMarkdownLook(theme kit.Theme, locale string) markdown.Look {
	look := markdownlook.New(theme, locale)
	look.Struck, look.Block = theme.Muted, theme.Sunken
	return look
}
