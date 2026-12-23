// Command picker narrows a list of paths by what is typed and prints the one chosen.
// The picker owns the search; the application says what an item reads as, what picking
// one does, and which key leaves.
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
		return newPicker(runtime, files(), &chosen), nil
	}}
	if err := app.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "picker:", err)
		os.Exit(1)
	}
	if chosen != "" {
		fmt.Println(chosen)
	}
}

const quitPicker keymap.Action = "quit"

func leavingKeys() *keymap.Map {
	keys := &keymap.Map{}
	keys.Bind(quitPicker, input.Chord{Code: input.Esc})
	return keys
}

// newPicker narrows items by what is typed. Picking one stores it in chosen and ends
// the program, and escape ends it without one.
func newPicker(runtime *program.Runtime, items []string, chosen *string) scene.Element {
	theme := kit.Suited(runtime.Environment().Ground(), runtime.Environment().Locale())
	var picker *base.Picker[string]
	picker = kit.NewPicker(kit.PickerConfig[string]{
		Scope: theme.Scope(), Placeholder: "type to narrow",
		List: base.ListConfig[string]{
			Items: items, Text: func(path string) string { return path },
			Act: func(_ context.Context, path string, _ keymap.Action) (scene.ActionState, error) {
				*chosen = path
				runtime.Quit()
				return scene.Applied, nil
			},
		},
		Footer: scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
			matches := picker.List()
			kit.Label{Text: fmt.Sprintf("%d of %d", matches.Shown(), matches.Len()), Style: theme.Subtle, Align: layout.End}.Draw(frame.View)
		}}),
	})
	return base.NewShortcuts(base.ShortcutsConfig{Content: picker.Element(), Keys: leavingKeys(), Do: func(keymap.Action) bool {
		runtime.Quit()
		return true
	}}).Element()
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
