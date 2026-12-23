// Command picker composes an editor and a list so application search policy stays
// outside reusable controls.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/kit"
)

func main() {
	chosen := ""
	app := program.ScreenConfig{Terminal: term.Features{Probe: true}, Build: func(runtime *program.Runtime) (scene.Element, error) {
		return newPicker(runtime, files(), &chosen).Element(), nil
	}}
	if err := app.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "picker:", err)
		os.Exit(1)
	}
	if chosen != "" {
		fmt.Println(chosen)
	}
}

type picker struct {
	runtime *program.Runtime
	theme   kit.Theme
	query   *kit.Editor
	list    *base.List[string]
	chosen  *string
	leaving *base.Shortcuts
}

const quitPicker keymap.Action = "quit"

// resultKeys leaves Home and End to the query, which the list would otherwise take.
func resultKeys() *keymap.Map {
	keys := &keymap.Map{}
	keys.Bind(base.Activate, input.Chord{Code: input.Enter})
	keys.Bind(base.SelectPrev, input.Chord{Code: input.Up})
	keys.Bind(base.SelectNext, input.Chord{Code: input.Down})
	keys.Bind(base.SelectPageUp, input.Chord{Code: input.PageUp})
	keys.Bind(base.SelectPageDown, input.Chord{Code: input.PageDown})
	return keys
}

func leavingKeys() *keymap.Map {
	keys := &keymap.Map{}
	keys.Bind(quitPicker, input.Chord{Code: input.Esc})
	return keys
}

func newPicker(runtime *program.Runtime, items []string, chosen *string) *picker {
	theme := kit.Suited(runtime.Environment().Ground(), runtime.Environment().Locale())
	p := &picker{runtime: runtime, theme: theme, chosen: chosen}
	p.query = kit.NewEditor(kit.EditorConfig{Behavior: base.EditorConfig{Placeholder: "type to narrow", SingleLine: true}, Scope: theme.Scope(), Prompt: kit.Glyphs.Prompt})
	p.list = base.NewList(base.ListConfig[string]{Items: items, Text: func(path string) string { return path }, Keys: resultKeys(), Act: p.act})
	p.list.Element().SetFocusable(nil)
	kit.Dress(p.list, theme.Scope())
	unsubscribe := p.query.Controller().Session().Subscribe(func(base.ChangeMap) {
		p.list.SetPattern(p.query.Controller().Text())
	})
	footer := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		kit.Label{Text: fmt.Sprintf("%d of %d", p.list.Shown(), p.list.Len()), Style: p.theme.Subtle, Align: layout.End}.Draw(frame.View)
	}})
	// The query keeps the keyboard, and the list is asked for each key before it.
	page := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Element: scene.ElementConfig{
		Key: "picker", Shortcut: p.list.Bindings().Answer, Detached: unsubscribe,
	}, Items: []scene.Item{
		{Size: layout.Fixed(1), Element: p.query.Element()},
		{Size: layout.Flex(1), Element: p.list.Element()},
		{Size: layout.Fixed(1), Element: footer},
	}})
	p.leaving = base.NewShortcuts(base.ShortcutsConfig{Content: page.Element(), Keys: leavingKeys(), Do: func(keymap.Action) bool {
		runtime.Quit()
		return true
	}})
	return p
}

func (p *picker) Element() scene.Element { return p.leaving.Element() }

// act picks a match, whether it was clicked or typed at.
func (p *picker) act(_ context.Context, path string, action keymap.Action) (scene.ActionState, error) {
	if action != base.Activate {
		return scene.Unchanged, scene.ErrUnavailable
	}
	*p.chosen = path
	p.runtime.Quit()
	return scene.Applied, nil
}

func files() []string {
	directories := []string{"ui/core/grid", "ui/core/text", "ui/core/term", "ui/base", "ui/kit"}
	names := []string{"doc.go", "main.go", "reader.go", "writer.go", "view.go"}
	out := make([]string, 0, len(directories)*len(names))
	for _, dir := range directories {
		for _, name := range names {
			out = append(out, strings.Join([]string{dir, name}, "/"))
		}
	}
	return out
}
