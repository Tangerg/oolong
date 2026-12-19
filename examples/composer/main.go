// Command composer keeps paste payloads with application-owned elements so undo and
// history can preserve their exact bytes.
package main

import (
	"context"
	"fmt"
	"image"
	"os"

	"github.com/Tangerg/oolong/examples/internal/suggestions"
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
	glyphs  kit.Glyphs

	composer   *kit.Editor
	completion *base.Completion
	history    *base.History[draft]
	output     kit.Paragraph
	status     string
	references []reference

	element scene.Element
}

func newPrompt(runtime *program.Runtime) *prompt {
	theme := kit.Suited(runtime.Environment().Ground())
	glyphs := kit.GlyphsFor(runtime.Environment().Locale())
	keys := base.DefaultEditorKeys()
	keys.Bind(submitPrompt, input.Chord{Code: input.Enter})
	keys.Bind(previousPrompt, input.Chord{Code: input.Up})
	keys.Bind(nextPrompt, input.Chord{Code: input.Down})
	keys.Bind(quitPrompt, input.Ctrl.Rune('c'))

	p := &prompt{
		runtime: runtime, theme: theme, glyphs: glyphs,
		status: fmt.Sprintf("paste %d or more lines to make one atomic chip", largePasteLines),
		history: base.NewHistory(base.HistoryConfig[draft]{
			Equal: draft.equal,
		}),
		references: []reference{
			{name: "README.md", detail: "project introduction"},
			{name: "docs/core/architecture.md", detail: "ownership and layering"},
			{name: "ui/core/program", detail: "runtime and ingress"},
			{name: "ui/base", detail: "behavior without appearance"},
		},
	}
	p.composer = kit.NewEditor(kit.EditorConfig{
		Behavior: base.EditorConfig{
			Placeholder: "Type @ to reference something",
			SingleLine:  true,
			MaxRows:     1,
			Keys:        keys,
			Clipboard:   runtime.Clipboard(),
		},
		Scope:  theme.Scope(),
		Glyphs: glyphs,
		Prompt: glyphs.Marker + " ",
		Hints:  []keymap.Action{submitPrompt, previousPrompt, nextPrompt, quitPrompt},
	})
	var popup scene.Element
	p.completion, popup = suggestions.New(suggestions.Config{
		Editor: p.composer, Theme: theme, Title: "references", MinColumns: 38, MaxRows: 5,
		Candidates: p.referenceCandidates,
		CurrentToken: func() (base.Token, bool) {
			return p.composer.Controller().TokenAtCursor(base.Trigger{Prefix: "@"})
		},
	})
	p.output.SetText([]text.Line{
		text.Of("A prompt can carry text and application-owned elements without becoming a new widget kind.", theme.Text),
	})
	body := scene.NewGroup(scene.GroupConfig{
		Element: scene.ElementConfig{Paint: p.Draw}, Items: []scene.Item{{Element: p.composer.Element()}},
		Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
			height := min(p.composer.HeightForWidth(space.X), space.Y)
			return []image.Rectangle{grid.Area(0, space.Y-height, space.X, height)}
		},
	})
	p.element = scene.NewGroup(scene.GroupConfig{Overlay: true, Element: scene.ElementConfig{
		Key: "composer", Preview: func(event scene.Event) scene.EventResult { return event.Result(p.Handle(event.Input())) },
	}, Items: []scene.Item{{Element: body.Element()}, {Element: popup}}}).Element()
	return p
}

func (p *prompt) Draw(frame scene.Frame) {
	width, height := frame.Size()
	composerRows := min(p.composer.HeightForWidth(width), height)
	rects := (layout.Flow{Axis: layout.Down}).Rects(frame.Bounds().Size(), []layout.Slot{
		{Size: layout.Fixed(2)},
		{Size: layout.Flex(1)},
		{Size: layout.Fixed(composerRows)},
	})
	rows := frame.Subs(rects)
	kit.Label{Text: "Composable prompt", Style: p.theme.Heading}.Draw(rows[0].View)
	kit.Label{Text: p.status, Style: p.theme.Subtle, Ellipsis: p.glyphs.Ellipsis}.
		Draw(rows[0].View.Sub(grid.Area(0, 1, width, 1)))
	p.output.Draw(rows[1].View)
}

func (p *prompt) Handle(event input.Event) bool {
	var action keymap.Action
	if key, ok := event.(input.Key); ok {
		action, _ = p.composer.Controller().Keys().ActionFor(key)
	}
	if action == quitPrompt {
		p.runtime.Quit()
		return true
	}
	if _, isMouse := event.(input.Mouse); !isMouse && p.completion.Handle(event) {
		return true
	}
	if paste, ok := event.(input.Paste); ok && pasteText(paste.Text).lineCount() >= largePasteLines {
		p.insertPaste(paste.Text)
		return true
	}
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

func (p *prompt) Element() scene.Element { return p.element }
