// Command composer is a prompt that shows a long paste as one element and keeps its text.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	submitPrompt    keymap.Action    = "submit"
	previousPrompt  keymap.Action    = "previous-prompt"
	nextPrompt      keymap.Action    = "next-prompt"
	quitPrompt      keymap.Action    = "quit"
	pasteElement    base.ElementKind = 1
	largePasteLines                  = 3
)

func main() {
	app := program.ScreenConfig{Terminal: term.Features{Probe: true, Mouse: true}, Build: func(runtime *program.Runtime) (scene.Element, error) {
		return newPrompt(runtime).Element(), nil
	}}
	if err := app.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "composer:", err)
		os.Exit(1)
	}
}

type prompt struct {
	runtime *program.Runtime
	theme   kit.Theme

	composer   *kit.Editor
	completion *kit.Completion
	history    *base.History[draft]
	output     kit.Paragraph
	status     string
	references []reference

	// drafting wraps the editor and leaving everything.
	drafting, leaving *base.Shortcuts
}

func draftingKeys() *keymap.Map {
	keys := &keymap.Map{}
	keys.Bind(submitPrompt, input.Chord{Code: input.Enter})
	keys.Bind(previousPrompt, input.Chord{Code: input.Up})
	keys.Bind(nextPrompt, input.Chord{Code: input.Down})
	return keys
}

func leavingKeys() *keymap.Map {
	keys := &keymap.Map{}
	keys.Bind(quitPrompt, input.Ctrl.Rune('c'))
	return keys
}

func newPrompt(runtime *program.Runtime) *prompt {
	theme := kit.Suited(runtime.Environment().Ground(), runtime.Environment().Locale())
	p := &prompt{
		runtime: runtime,
		theme:   theme,
		status:  fmt.Sprintf("paste %d or more lines to make one atomic chip", largePasteLines),
		history: base.NewHistory(base.HistoryConfig[draft]{Equal: draft.equal}),
		references: []reference{
			{name: "README.md", detail: "project introduction"},
			{name: "docs/core/architecture.md", detail: "ownership and layering"},
			{name: "ui/core/program", detail: "runtime and ingress"},
			{name: "ui/base", detail: "behavior without appearance"},
		},
	}
	p.output.SetText([]text.Line{
		text.Of("A prompt can carry text and application-owned elements without becoming a new widget kind.", theme.Text),
	})
	p.buildComposer()
	p.buildPage()
	return p
}

func (p *prompt) buildComposer() {
	p.composer = kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{
			Placeholder: "Type @ to reference something",
			SingleLine:  true,
			MaxRows:     1,
			Clipboard:   p.runtime.Clipboard(),
		},
		Scope:  p.theme.Scope(),
		Prompt: kit.Glyphs.Prompt,
	})
	// History gets the arrow keys before the editor.
	p.drafting = base.NewShortcuts(base.ShortcutsConfig{Content: p.composer.Element(), Keys: draftingKeys(), First: true, Do: p.draft})
}

func (p *prompt) buildPage() {
	body := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{
		{Element: scene.NewElement(scene.ElementConfig{Paint: p.drawHeader}), Size: layout.Fixed(2)},
		{Element: scene.NewElement(scene.Passive(&p.output)), Size: layout.Flex(1)},
		{Element: p.drafting.Element(), Size: layout.Measured(1, 0)},
	}})
	p.completion = kit.NewCompletion(kit.CompletionConfig{
		Behavior: base.CompletionConfig{
			Editor:  p.composer.Controller(),
			MaxRows: 5,
			CurrentToken: func() (base.Token, bool) {
				return p.composer.Controller().TokenAtCursor(base.Trigger{Prefix: "@"})
			},
			Source: func(_ context.Context, token base.Token, deliver func([]base.Candidate)) {
				deliver(p.referenceCandidates(token.Query))
			},
		},
		Scope:      p.theme.Scope(),
		Content:    body.Element(),
		Title:      "references",
		MinColumns: 38,
		Hints:      []keymap.Action{base.Accept},
	})
	page := scene.NewGroup(scene.GroupConfig{
		Axis: layout.Down,
		Element: scene.ElementConfig{
			Key: "composer",
			Preview: func(event scene.Event) scene.EventResult {
				paste, ok := event.Input().(input.Paste)
				return event.Result(ok && p.attach(paste.Text))
			},
		},
		Items: []scene.Item{
			{Element: p.completion.Element(), Size: layout.Flex(1)},
			{Element: scene.NewElement(scene.ElementConfig{Paint: p.drawHelp}), Size: layout.Fixed(1)},
		},
	})
	p.leaving = base.NewShortcuts(base.ShortcutsConfig{
		Content: page.Element(),
		Keys:    leavingKeys(),
		First:   true,
		Do: func(keymap.Action) bool {
			p.runtime.Quit()
			return true
		},
	})
}

func (p *prompt) drawHeader(frame scene.Frame) {
	width, _ := frame.Size()
	kit.Label{Text: "Composable prompt", Style: p.theme.Heading}.Draw(frame.View)
	kit.Label{Text: p.status, Style: p.theme.Subtle, Ellipsis: p.theme.Glyphs.Ellipsis}.
		Draw(frame.View.Sub(grid.Area(0, 1, width, 1)))
}

func (p *prompt) drawHelp(frame scene.Frame) {
	kit.Help{
		Theme: p.theme, Keys: kit.KeySources{p.leaving.Bindings(), p.drafting.Bindings()},
		Show: []keymap.Action{submitPrompt, previousPrompt, nextPrompt, quitPrompt},
	}.Draw(frame.View)
}

func (p *prompt) draft(action keymap.Action) bool {
	switch action {
	case submitPrompt:
		p.submit()
	case previousPrompt:
		p.recallBack()
	case nextPrompt:
		p.recallForward()
	default:
		return false
	}
	return true
}

func (p *prompt) Element() scene.Element { return p.leaving.Element() }
