// Command streaming owns source work in a scope so cancellation can settle the
// producer, bounded ingress and accepted output as one lifecycle.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/Tangerg/oolong/examples/internal/docprep"
	"github.com/Tangerg/oolong/examples/internal/markdownlook"
	"github.com/Tangerg/oolong/examples/internal/outcome"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/kit"
)

func main() {
	app := program.InlineConfig{Terminal: term.Features{Probe: true}, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
		chat, err := newChat(runtime)
		if err != nil {
			return scene.Element{}, err
		}
		return chat.Element(), nil
	}}
	if err := app.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "streaming:", err)
		os.Exit(1)
	}
}

// replySource is the application's one background boundary. Implementations may read
// a model, network or process, but must honor ctx and write bytes in source order.
// They know nothing about frames, components, publication or terminal ownership.
// Bare context.Canceled reports cancellation; every other error retains its diagnostics.
type replySource func(ctx context.Context, prompt string, dst io.Writer) error

const (
	send         keymap.Action = "send"
	cancelSource keymap.Action = "cancel-source"
	quit         keymap.Action = "quit"

	ingressLimit        = 64 << 10
	maxReplySourceBytes = 1 << 20
	mockChunkBytes      = 13
	mockChunkInterval   = 24 * time.Millisecond
	// composerMaxRows keeps a long prompt from pushing the reply off the screen.
	composerMaxRows = 6
)

// chat owns the product state and composes the lower-level state machines. Each
// mutable value has one owner: only the program goroutine calls its methods; the
// source writes through the bounded writer supplied by its scope.
type chat struct {
	scope   *program.Scope
	runtime *program.InlineRuntime
	source  replySource
	theme   kit.Theme
	glyphs  kit.Glyphs

	content     *base.Transcript
	view        *kit.Transcript
	composer    *kit.Editor
	spinner     kit.Spinner
	outcome     outcome.Outcome
	element     scene.Element
	confirm     *base.Confirm
	form        *base.Form
	dialog      *kit.Dialog
	pending     string
	document    *content.StreamDocument
	item        *base.TranscriptItem
	render      content.Renderer
	preparation *docprep.Queue

	producer *program.Task
}

func newChat(runtime *program.InlineRuntime) (*chat, error) {
	return newChatWithSource(runtime, defaultReplySource)
}

func newChatWithSource(runtime *program.InlineRuntime, source replySource) (*chat, error) {
	theme := kit.Suited(runtime.Environment().Ground())
	glyphs := kit.GlyphsFor(runtime.Environment().Locale())
	keys := base.DefaultEditorKeys()
	keys.Bind(send, input.Chord{Code: input.Enter})
	keys.Bind(cancelSource, input.Ctrl.Rune('x'))
	keys.Bind(quit, input.Ctrl.Rune('c'))

	scope, err := runtime.NewScope(program.ScopeConfig{})
	if err != nil {
		return nil, err
	}
	c := &chat{
		scope:   scope,
		runtime: runtime,
		source:  source,
		theme:   theme,
		glyphs:  glyphs,
		spinner: kit.Spinner{Theme: theme, Glyphs: glyphs},
	}
	c.preparation = docprep.New(docprep.Config{Runtime: runtime.Runtime, Scope: scope, Failed: c.setOutcome})
	c.view = kit.NewTranscript(kit.TranscriptConfig{
		Behavior: base.TranscriptConfig{
			Publisher:      runtime.Publisher(),
			PublishPartial: true,
		},
		Scope:  theme.Scope(),
		Glyphs: glyphs,
	})
	c.content = c.view.Controller()
	if err := runtime.SetFramePreparation(func(width, _ int) (bool, error) { return c.preparation.Ready(width, c.content) }); err != nil {
		c.content.Close()
		scope.Close()
		return nil, err
	}
	c.content.Scroll().SetWheel(runtime.Environment().Wheel())
	c.view.Element().SetFocusable(nil)
	c.composer = kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{
			Placeholder: "Ask something",
			MaxRows:     composerMaxRows,
			Keys:        keys,
			Clipboard:   runtime.Clipboard(),
		},
		Scope:  theme.Scope(),
		Glyphs: glyphs,
		Prompt: glyphs.Marker + " ",
		Hints:  []keymap.Action{send, base.InsertNewline, cancelSource, quit},
	})
	c.composer.Controller().Scroll().SetWheel(runtime.Environment().Wheel())
	c.render = markdownlook.New(theme, runtime.Environment().Locale()).Renderer()
	status := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { c.drawStatus(frame.View) }})
	body := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{
		{Size: layout.Flex(1), Element: c.view.Element()},
		{Size: layout.Fixed(1), Element: status},
		{Size: layout.Measured(1, 0), Element: c.composer.Element()},
	}})
	c.buildApproval()
	c.element = scene.NewGroup(scene.GroupConfig{Overlay: true, Element: scene.ElementConfig{
		Key: "streaming",
		// Quitting is a shortcut, so it still works behind the approval dialog.
		Shortcut: func(event scene.Event) scene.EventResult { return event.Result(c.quitKey(event.Input())) },
		Preview:  func(event scene.Event) scene.EventResult { return event.Result(c.Handle(event.Input())) },
		Detached: func() {
			c.scope.Close()
			c.preparation.Close()
			c.content.Close()
		},
	}, Items: []scene.Item{{Element: body.Element()}, {Element: c.dialog.Element()}}}).Element()
	// Optional window metadata has no bearing on source acceptance.
	_ = runtime.Session().SetTitle("streaming")
	return c, nil
}

func (c *chat) Element() scene.Element { return c.element }

func (c *chat) Handle(event input.Event) bool {
	key, ok := event.(input.Key)
	if !ok {
		return false
	}
	action, _ := c.composer.Controller().Keys().ActionFor(key)
	switch action {
	case send:
		c.requestApproval()
		return true
	case cancelSource:
		c.stopSource()
		return true
	default:
		return false
	}
}

func (c *chat) quitKey(event input.Event) bool {
	key, ok := event.(input.Key)
	if !ok {
		return false
	}
	if action, _ := c.composer.Controller().Keys().ActionFor(key); action != quit {
		return false
	}
	c.runtime.Quit()
	return true
}

// The status line projects facts owned elsewhere: a reply in progress shows the
// spinner and its phase, and otherwise the last settled outcome shows without a
// spinner, which would claim work that is no longer happening.
func (c *chat) drawStatus(view grid.View) {
	if c.document == nil {
		c.outcome.Label(c.theme, c.glyphs).Draw(view)
		return
	}
	spinner := c.spinner
	spinner.Label = c.phase()
	spinner.Draw(view)
}

func (c *chat) phase() string {
	switch {
	case c.document.Current().State == content.Finalizing:
		return "preparing final answer"
	case c.producer != nil && c.producer.Snapshot().CancelRequested:
		return "cancelling"
	default:
		return "receiving"
	}
}
