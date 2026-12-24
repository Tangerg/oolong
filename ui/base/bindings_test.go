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
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

type rowControl interface {
	Element() scene.Element
	Bindings() *base.Bindings
	Selected() int
	Select(at int)
	SetItems(items []string)
}

func rowControls(keys *keymap.Map, act func(item string)) map[string]rowControl {
	config := base.RowsConfig[string]{
		Items: []string{"a", "b", "c", "d", "e", "f"}, Key: itself, Keys: keys,
		Act: func(_ context.Context, item string, _ keymap.Action) (scene.ActionState, error) {
			act(item)
			return scene.Applied, nil
		},
	}
	return map[string]rowControl{
		"list": base.NewList(base.ListConfig[string]{RowsConfig: config}),
		"tree": base.NewTree(base.TreeConfig[string]{RowsConfig: config}),
	}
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
	for name, control := range rowControls(keys, func(string) {}) {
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

func TestADelayedActionOnlyReachesTheItemItWasTypedAt(t *testing.T) {
	keys, resolve := deferredKeys(base.Activate, base.SelectLast)
	for _, tc := range []struct {
		name string
		move func(root *scenetest.Scene, control rowControl)
		want []string
	}{
		{name: "nothing moved", move: func(*scenetest.Scene, rowControl) {}, want: []string{"a"}},
		{name: "press", move: func(root *scenetest.Scene, _ rowControl) { root.Handle(regionPress(0, 1)) }},
		{name: "select", move: func(_ *scenetest.Scene, control rowControl) { control.Select(1) }},
		{name: "select and return", move: func(_ *scenetest.Scene, control rowControl) {
			control.Select(1)
			control.Select(0)
		}},
		{name: "refresh", move: func(_ *scenetest.Scene, control rowControl) {
			control.SetItems([]string{"new", "a", "b"})
		}, want: []string{"a"}},
		{name: "refresh without it", move: func(_ *scenetest.Scene, control rowControl) {
			control.SetItems([]string{"b", "c"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reached []string
			for name, control := range rowControls(keys, func(item string) { reached = append(reached, item) }) {
				reached = nil
				root := scenetest.For(t).Mount(control)
				root.Draw(grid.NewSurface(8, 4).View())
				if !root.Handle(input.Key{Rune: 'x'}) || len(reached) != 0 {
					t.Fatalf("%s did not wait for a longer sequence: %v", name, reached)
				}
				tc.move(root, control)
				(*resolve)()
				if !slices.Equal(reached, tc.want) {
					t.Fatalf("%s acted on %q, want %q", name, reached, tc.want)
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
		"across": base.NewSelect(base.SelectConfig[bool]{Axis: layout.Across, Items: base.YesNo("yes", "no"), Keys: keys}),
		"editor": base.NewEditor(base.EditorConfig{Keys: keys}),
		"slider": base.NewSlider(base.SliderConfig{Maximum: 5, Keys: keys}),
	}
	for name, control := range rowControls(keys, func(string) {}) {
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
