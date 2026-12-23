// Command hello uses one scene owner for input and painting so even the smallest
// program has an explicit terminal lifecycle.
package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

func main() {
	app := program.ScreenConfig{Build: func(runtime *program.Runtime) (scene.Element, error) {
		return newHello(runtime).Element(), nil
	}}
	if err := app.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "hello:", err)
		os.Exit(1)
	}
}

type hello struct {
	counter   scene.Element
	shortcuts *base.Shortcuts
	pressed   int
}

const quitHello keymap.Action = "quit"

func newHello(runtime *program.Runtime) *hello {
	h := &hello{}
	h.counter = scene.NewElement(scene.ElementConfig{
		Key:       "hello",
		Focusable: func() bool { return true },
		Paint:     func(frame scene.Frame) { h.draw(frame.View) },
		Handle:    func(event scene.Event) scene.EventResult { return event.Result(h.count(event.Input())) },
	})
	keys := &keymap.Map{}
	keys.Bind(quitHello, input.Chord{Rune: 'q'})
	keys.Bind(quitHello, input.Ctrl.Rune('c'))
	// The counter takes every key it is given, so quitting has to be asked first.
	h.shortcuts = base.NewShortcuts(base.ShortcutsConfig{Content: h.counter, Keys: keys, First: true, Do: func(keymap.Action) bool {
		runtime.Quit()
		return true
	}})
	return h
}

func (h *hello) draw(view grid.View) {
	view.Text(0, 0, "Oolong", grid.Style{Attr: grid.Bold})
	x := view.Text(0, 1, strconv.Itoa(h.pressed)+" keys | ", grid.Style{})
	width, _ := view.Size()
	kit.Help{Keys: h.shortcuts.Bindings(), Show: []keymap.Action{quitHello}}.Draw(view.Sub(grid.Area(x, 1, width-x, 1)))
}

func (h *hello) count(event input.Event) bool {
	if key, ok := event.(input.Key); !ok || !key.Down() {
		return false
	}
	h.pressed++
	h.counter.Invalidate()
	return true
}

func (h *hello) Element() scene.Element { return h.shortcuts.Element() }
