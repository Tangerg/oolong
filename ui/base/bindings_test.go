package base_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

// rowControl is a control whose keys act on the item under a cursor.
type rowControl interface {
	Element() scene.Element
	Bindings() *base.Bindings
	Selected() int
	Select(at int)
}

// rowControls returns one control of each kind over the same rows, reading keys. Act
// receives the row an action reached.
func rowControls(keys *keymap.Map, act func(at int)) map[string]rowControl {
	rows := []string{"a", "b", "c", "d", "e", "f"}
	list := base.NewList(base.ListConfig[string]{Items: rows, Keys: keys, Activate: func(at int, _ string) { act(at) }})
	table := base.NewTable(base.ListConfig[string]{Items: rows, Keys: keys, Activate: func(at int, _ string) { act(at) }})
	filter := base.NewFilter(base.FilterConfig[string]{Keys: keys, Activate: func(at int, _ string) { act(at) }})
	filter.SetItems(rows, func(row string) string { return row })
	settings := base.NewSettings(base.SettingsConfig[string]{Keys: keys, Change: func(_ context.Context, at int, _ string, _ keymap.Action) (scene.ActionResult[bool], error) {
		act(at)
		return scene.ActionResult[bool]{State: scene.Applied, Value: true}, nil
	}})
	settings.SetItems(rows)
	return map[string]rowControl{"list": list, "table": table, "filter": filter, "settings": settings}
}

func TestAnAmbiguousKeyIsNotLostToTheMoveItSettles(t *testing.T) {
	var resolve func()
	keys := &keymap.Map{}
	keys.SetResolver(func(_ time.Duration, settle func()) func() {
		resolve = settle
		return func() {}
	})
	keys.Bind(base.SelectNext, input.Chord{Rune: 'j'})
	keys.Bind(base.SelectLast, input.Chord{Rune: 'j'}, input.Chord{Rune: 'k'})
	for name, control := range rowControls(keys, func(int) {}) {
		t.Run(name, func(t *testing.T) {
			for range 3 {
				control.Bindings().Handle(input.Key{Rune: 'j'})
			}
			resolve()
			if got := control.Selected(); got != 3 {
				t.Fatalf("three presses moved the cursor to %d, want 3", got)
			}
		})
	}
}

func TestADelayedActionOnlyReachesTheRowItWasTypedAt(t *testing.T) {
	keys, resolve := deferredKeys(base.Activate, base.SelectLast)
	for _, tc := range []struct {
		name string
		move func(root *scenetest.Scene, control rowControl)
		want []int
	}{
		{name: "nothing moved", move: func(*scenetest.Scene, rowControl) {}, want: []int{0}},
		{name: "press", move: func(root *scenetest.Scene, _ rowControl) { root.Handle(regionPress(0, 1)) }},
		{name: "select", move: func(_ *scenetest.Scene, control rowControl) { control.Select(1) }},
		{name: "select and return", move: func(_ *scenetest.Scene, control rowControl) {
			control.Select(1)
			control.Select(0)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reached []int
			for name, control := range rowControls(keys, func(at int) { reached = append(reached, at) }) {
				reached = nil
				root := scenetest.For(t).Mount(control)
				root.Draw(grid.NewSurface(8, 4).View())
				if !root.Handle(input.Key{Rune: 'x'}) || len(reached) != 0 {
					t.Fatalf("%s did not wait for a longer sequence: %v", name, reached)
				}
				tc.move(root, control)
				(*resolve)()
				if !slices.Equal(reached, tc.want) {
					t.Fatalf("%s acted on rows %v, want %v", name, reached, tc.want)
				}
			}
		})
	}
}

func TestKeysReadTheFrameOnScreenWhileTheNextOneIsPending(t *testing.T) {
	t.Run("page", func(t *testing.T) {
		list := newList(50)
		root := scenetest.For(t).Mount(list)
		root.Draw(grid.NewSurface(12, 5).View())
		root.InvalidateGeometry()
		root.Handle(input.Key{Code: input.PageDown})
		if got := list.Selected(); got != 4 {
			t.Fatalf("a page of a five-row window moved the cursor to %d, want 4", got)
		}
	})
	t.Run("wrapped row", func(t *testing.T) {
		editor := base.NewEditor(base.EditorConfig{Initial: "abcdefgh"})
		editor.SetCursor(text.Position{})
		root := scenetest.For(t).Mount(editor)
		root.Draw(grid.NewSurface(4, 2).View())
		root.InvalidateGeometry()
		root.Handle(input.Key{Code: input.Down})
		if got := editor.Cursor().Byte; got != 4 {
			t.Fatalf("down from the first wrapped row put the cursor at %d, want 4", got)
		}
	})
}

func TestEveryControlsMapCanMoveTheFocus(t *testing.T) {
	keys := &keymap.Map{}
	keys.Bind(base.FocusNext, input.Chord{Rune: 'n'})
	controls := map[string]interface {
		Element() scene.Element
	}{
		"button": base.NewButton(base.ButtonConfig{Label: "go", Keys: keys, Activate: func(context.Context) (scene.ActionResult[struct{}], error) {
			return scene.ActionResult[struct{}]{}, nil
		}}),
		"confirm": base.NewConfirm(base.ConfirmConfig{Keys: keys}),
		"editor":  base.NewEditor(base.EditorConfig{Keys: keys}),
		"slider":  base.NewSlider(base.SliderConfig{Maximum: 5, Keys: keys}),
		"tree":    base.NewTree(base.TreeConfig[string]{Nodes: []base.Node[string]{{Item: "root"}}, Keys: keys}),
	}
	for name, control := range rowControls(keys, func(int) {}) {
		controls[name] = control
	}
	for name, control := range controls {
		t.Run(name, func(t *testing.T) {
			other := scene.NewElement(scene.ElementConfig{Focusable: func() bool { return true }})
			root := scenetest.For(t).Mount(scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{Element: control.Element()}, {Element: other}}}).Element())
			focusElement(t, control.Element())
			if !root.Handle(input.Key{Rune: 'n'}) || !other.Focused() {
				t.Fatal("the focus did not move on")
			}
		})
	}
}
