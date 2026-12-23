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
	element scene.Element
}

const (
	pickResult keymap.Action = "pick"
	quitPicker keymap.Action = "quit"
)

func newPicker(runtime *program.Runtime, items []string, chosen *string) *picker {
	theme := kit.Suited(runtime.Environment().Ground(), runtime.Environment().Locale())
	keys := base.DefaultEditorKeys()
	keys.Bind(pickResult, input.Chord{Code: input.Enter})
	keys.Bind(quitPicker, input.Chord{Code: input.Esc})
	keys.Bind(base.SelectPrev, input.Chord{Code: input.Up})
	keys.Bind(base.SelectNext, input.Chord{Code: input.Down})
	keys.Bind(base.SelectPageUp, input.Chord{Code: input.PageUp})
	keys.Bind(base.SelectPageDown, input.Chord{Code: input.PageDown})

	p := &picker{runtime: runtime, theme: theme, chosen: chosen}
	p.query = kit.NewEditor(kit.EditorConfig{Behavior: base.EditorConfig{Placeholder: "type to narrow", SingleLine: true, Keys: keys}, Scope: theme.Scope(), Prompt: kit.Glyphs.Prompt})
	p.list = base.NewList(base.ListConfig[string]{Items: items, Text: func(path string) string { return path }, Act: p.act})
	p.list.Element().SetFocusable(nil)
	kit.Dress(p.list, theme.Scope())
	unsubscribe := p.query.Controller().Session().Subscribe(func(base.ChangeMap) {
		p.list.SetPattern(p.query.Controller().Text())
	})
	footer := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		kit.Label{Text: fmt.Sprintf("%d of %d", p.list.Shown(), p.list.Len()), Style: p.theme.Subtle, Align: layout.End}.Draw(frame.View)
	}})
	p.element = scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Element: scene.ElementConfig{
		Key: "picker", Preview: func(event scene.Event) scene.EventResult { return event.Result(p.Handle(event.Input())) }, Detached: unsubscribe,
	}, Items: []scene.Item{
		{Size: layout.Fixed(1), Element: p.query.Element()},
		{Size: layout.Flex(1), Element: p.list.Element()},
		{Size: layout.Fixed(1), Element: footer},
	}}).Element()
	return p
}

func (p *picker) Element() scene.Element { return p.element }

// Preview keeps navigation policy on the composition. The query's own scene
// element receives editing and paste; the list's element receives pointer input.
func (p *picker) Handle(event input.Event) bool {
	key, ok := event.(input.Key)
	if !ok {
		return false
	}
	action, _ := p.query.Controller().Bindings().Map().ActionFor(key)
	switch action {
	case pickResult:
		return p.list.Do(base.Activate)
	case quitPicker:
		p.runtime.Quit()
		return true
	case base.SelectPrev, base.SelectNext, base.SelectPageUp, base.SelectPageDown:
		return p.list.Do(action)
	default:
		return false
	}
}

// act picks a match, whether it was clicked or the pick key reached it.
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
