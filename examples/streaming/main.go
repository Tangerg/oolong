// Command streaming is a chat that shows an answer while it arrives.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/Tangerg/oolong/examples/internal/markdownlook"
	"github.com/Tangerg/oolong/examples/internal/outcome"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/preparation"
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

// replySource writes the answer to a prompt until ctx ends. It returns a bare
// context.Canceled if it was canceled. Any other error is shown to the user.
type replySource func(ctx context.Context, prompt string, dst io.Writer) error

const (
	send         keymap.Action = "send"
	cancelSource keymap.Action = "cancel-source"
	quit         keymap.Action = "quit"

	ingressLimit        = 64 << 10
	maxReplySourceBytes = 1 << 20
	mockChunkBytes      = 13
	mockChunkInterval   = 24 * time.Millisecond
	// composerMaxRows keeps a long prompt from covering the answer.
	composerMaxRows = 6
)

type chat struct {
	scope   *program.Scope
	runtime *program.InlineRuntime
	source  replySource
	theme   kit.Theme

	content     *base.Transcript
	view        *kit.Transcript
	composer    *kit.Editor
	spinner     kit.Spinner
	outcome     outcome.Outcome
	confirm     *base.Select[bool]
	form        *base.Form
	dialog      *kit.Dialog
	pending     string
	document    *content.StreamDocument
	render      content.Renderer
	preparation *preparation.Queue

	producer *program.Task

	// sending wraps the prompt and leaving everything.
	sending, leaving *base.Shortcuts
}

func sendingKeys() *keymap.Map {
	keys := &keymap.Map{}
	keys.Bind(send, input.Chord{Code: input.Enter})
	keys.Bind(cancelSource, input.Ctrl.Rune('x'))
	return keys
}

func leavingKeys() *keymap.Map {
	keys := &keymap.Map{}
	keys.Bind(quit, input.Ctrl.Rune('c'))
	return keys
}

func newChat(runtime *program.InlineRuntime) (*chat, error) {
	return newChatWithSource(runtime, defaultReplySource)
}

func newChatWithSource(runtime *program.InlineRuntime, source replySource) (*chat, error) {
	theme := kit.Suited(runtime.Environment().Ground(), runtime.Environment().Locale())
	scope, err := runtime.NewScope(program.ScopeConfig{})
	if err != nil {
		return nil, err
	}
	c := &chat{
		scope:   scope,
		runtime: runtime,
		source:  source,
		theme:   theme,
		spinner: kit.Spinner{Theme: theme},
	}
	c.preparation = preparation.New(preparation.Config{Runtime: runtime.Runtime, Scope: scope})
	c.view = kit.NewTranscript(kit.TranscriptConfig{
		Behavior: base.TranscriptConfig{
			Publisher:      runtime.Publisher(),
			PublishPartial: true,
		},
		Scope: theme.Scope(),
	})
	c.content = c.view.Controller()
	if err := runtime.SetFramePreparation(func(width, _ int) (bool, error) { return c.preparation.Ready(width, c.content) }); err != nil {
		c.content.Close()
		scope.Close()
		return nil, err
	}
	c.view.Element().SetFocusable(nil)
	c.render = markdownlook.New(theme, runtime.Environment().Locale()).Renderer()
	c.buildComposer()
	c.buildApproval()
	c.buildPage()
	// A terminal without titles is no failure.
	_ = runtime.Session().SetTitle("streaming")
	return c, nil
}

func (c *chat) buildComposer() {
	c.composer = kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{
			Placeholder: "Ask something",
			MaxRows:     composerMaxRows,
			Clipboard:   c.runtime.Clipboard(),
		},
		Scope:  c.theme.Scope(),
		Prompt: kit.Glyphs.Prompt,
	})
	c.sending = base.NewShortcuts(base.ShortcutsConfig{Content: c.composer.Element(), Keys: sendingKeys(), Do: c.act})
}

func (c *chat) buildPage() {
	status := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { c.drawStatus(frame.View) }})
	help := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { c.drawHelp(frame.View) }})
	body := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{
		{Size: layout.Flex(1), Element: c.view.Element()},
		{Size: layout.Fixed(1), Element: status},
		{Size: layout.Measured(1, 0), Element: c.sending.Element()},
		{Size: layout.Fixed(1), Element: help},
	}})
	page := scene.NewGroup(scene.GroupConfig{
		Overlay: true,
		Element: scene.ElementConfig{
			Key: "streaming",
			Detached: func() {
				c.scope.Close()
				c.content.Close()
			},
		},
		Items: []scene.Item{{Element: body.Element()}, {Element: c.dialog.Element()}},
	})
	// Quitting also works while the approval is open.
	c.leaving = base.NewShortcuts(base.ShortcutsConfig{
		Content: page.Element(),
		Keys:    leavingKeys(),
		First:   true,
		Do: func(keymap.Action) bool {
			c.runtime.Quit()
			return true
		},
	})
}

func (c *chat) Element() scene.Element { return c.leaving.Element() }

func (c *chat) act(action keymap.Action) bool {
	switch action {
	case send:
		c.requestApproval()
	case cancelSource:
		c.stopSource()
	default:
		return false
	}
	return true
}

func (c *chat) drawHelp(view grid.View) {
	kit.Help{
		Theme: c.theme, Keys: kit.KeySources{c.leaving.Bindings(), c.composer.Controller().Bindings(), c.sending.Bindings()},
		Show: []keymap.Action{send, base.InsertNewline, cancelSource, quit},
	}.Draw(view)
}

func (c *chat) status() outcome.Outcome {
	return c.outcome.WithPublication(c.content.PublicationError())
}

func (c *chat) drawStatus(view grid.View) {
	if c.document == nil {
		c.status().Label(c.theme).Draw(view)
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
		return "canceling"
	default:
		return "receiving"
	}
}
