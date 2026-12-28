package base_test

import (
	"context"
	"image"
	"slices"
	"strings"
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
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// clickMoments are when a change can come between what the user sees and the end of the
// click. The last one is also drawn before the release.
var clickMoments = []string{"before the press", "before the release", "drawn before the release"}

// clickAt clicks a cell, with a change at moment.
func clickAt(root *scenetest.Scene, cell image.Point, moment string, change, draw func()) {
	draw()
	if moment == clickMoments[0] {
		change()
	}
	root.Handle(regionPress(cell.X, cell.Y))
	if moment != clickMoments[0] {
		change()
	}
	if moment == clickMoments[2] {
		draw()
	}
	root.Handle(regionRelease(cell.X, cell.Y))
}

func TestAClickReachesTheItemItWasAimedAt(t *testing.T) {
	for _, test := range []struct {
		name   string
		key    func(string) string
		change func(*base.List[string])
		want   []string
	}{
		{"a row above", itself, func(list *base.List[string]) { list.SetItems([]string{"new", "one", "two", "three"}) }, []string{"two"}},
		{"nothing for a moment", itself, func(list *base.List[string]) {
			list.SetItems(nil)
			list.SetItems([]string{"two", "three"})
		}, []string{"two"}},
		{"another order", nil, func(list *base.List[string]) { list.SortBy(0) }, []string{"two"}},
		{"another pattern", nil, func(list *base.List[string]) { list.SetPattern("t") }, []string{"two"}},
		{"another item there", itself, func(list *base.List[string]) { list.SetItems([]string{"one", "new", "three"}) }, nil},
		{"a pattern without it", nil, func(list *base.List[string]) { list.SetPattern("one") }, nil},
		{"new items without keys", nil, func(list *base.List[string]) { list.SetItems([]string{"one", "two", "three"}) }, nil},
	} {
		for _, moment := range clickMoments {
			t.Run(test.name+" "+moment, func(t *testing.T) {
				var done []string
				list := base.NewList(base.ListConfig[string]{
					Items: []string{"one", "two", "three"}, Key: test.key, Text: itself,
					SortColumns: []func(a, b string) int{strings.Compare},
					Act: func(_ context.Context, item string, _ keymap.Action) (scene.ActionState, error) {
						done = append(done, item)
						return scene.Applied, nil
					},
				})
				root := scenetest.For(t).Mount(list)
				clickAt(root, image.Pt(1, 1), moment, func() { test.change(list) }, func() { root.Draw(grid.NewSurface(8, 4).View()) })
				if !slices.Equal(done, test.want) {
					t.Fatalf("the click acted on %q, want %q", done, test.want)
				}
				if got, _ := list.Current(); len(done) != 0 && got != "two" {
					t.Fatalf("the click left the cursor on %q", got)
				}
			})
		}
	}
}

func TestAClickMayWanderOnlyWithinItsRow(t *testing.T) {
	for _, test := range []struct {
		name string
		path []image.Point
		want []deed
	}{
		{"along the row", []image.Point{{X: 5, Y: 1}}, []deed{{"two", base.Activate}}},
		{"to another row and back", []image.Point{{X: 1, Y: 2}, {X: 1, Y: 1}}, nil},
	} {
		list, done := recording("one", "two", "three")
		root := scenetest.For(t).Mount(list)
		root.Draw(grid.NewSurface(8, 4).View())
		root.Handle(regionPress(1, 1))
		var last image.Point
		for _, last = range test.path {
			root.Handle(regionDrag(last.X, last.Y))
		}
		root.Handle(regionRelease(last.X, last.Y))
		if !slices.Equal(*done, test.want) {
			t.Errorf("a click that wandered %s did %v, want %v", test.name, *done, test.want)
		}
	}
}

func TestAClickOutlivesAMovementThatNobodyCanPlace(t *testing.T) {
	list, done := recording("one", "two", "three")
	root := scenetest.For(t).Mount(list)
	draw := func() { root.Draw(grid.NewSurface(8, 2).View()) }
	draw()
	root.Handle(regionPress(1, 1))
	pressed := root.Progress().WrittenSequence
	list.Scroll().By(1)
	draw()
	root.HandleInput(root.CaptureInput(regionDrag(2, 1), func(time.Time) (uint64, uint64, bool) { return pressed, pressed + 1, true }))
	root.Handle(regionRelease(2, 0))
	if want := []deed{{"two", base.Activate}}; !slices.Equal(*done, want) {
		t.Fatalf("the click did %v, want %v", *done, want)
	}
}

func TestAClickTakesTheOptionItWasAimedAt(t *testing.T) {
	for _, moment := range clickMoments {
		one := base.NewSelect(base.SelectConfig[string]{Items: base.Options("a", "b", "c")})
		many := base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("a", "b", "c")})
		for name, field := range map[string]struct {
			element  scene.Element
			setItems func([]base.Option[string])
			answer   func() []string
		}{
			"select":      {one.Element(), one.SetItems, func() []string { return []string{one.Value()} }},
			"multiselect": {many.Element(), many.SetItems, many.Taken},
		} {
			root := scenetest.For(t).Mount(field.element)
			clickAt(root, image.Pt(1, 1), moment, func() { field.setItems(base.Options("new", "a", "b", "c")) }, func() {
				root.Draw(grid.NewSurface(8, 4).View())
			})
			if got := field.answer(); !slices.Equal(got, []string{"b"}) {
				t.Errorf("%s with options replaced %s answered %q, want b", name, moment, got)
			}
		}
	}
}

func TestARowKeepsThePressedLookOfItsItem(t *testing.T) {
	type look struct{ hovered, pressed bool }
	seen := make(map[string]look)
	list := base.NewList(base.ListConfig[string]{
		Items: []string{"one", "two"}, Key: itself,
		Row: func(view base.RowView, row base.Row[string]) {
			seen[row.Item] = look{view.Hovered(), view.Pressed()}
		},
	})
	root := scenetest.For(t).Mount(list)
	draw := func() { root.Draw(grid.NewSurface(8, 4).View()) }
	draw()
	root.Handle(regionPress(1, 0))
	draw()
	if seen["one"] != (look{hovered: true, pressed: true}) || seen["two"] != (look{}) {
		t.Fatalf("a press on the first row shows %+v", seen)
	}
	list.SetItems([]string{"new", "one", "two"})
	draw()
	if seen["new"] != (look{hovered: true}) || seen["one"] != (look{pressed: true}) || seen["two"] != (look{}) {
		t.Fatalf("after a refresh the rows show %+v", seen)
	}
	root.Handle(regionRelease(1, 0))
	draw()
	if seen["new"] != (look{hovered: true}) || seen["one"] != (look{}) {
		t.Fatalf("after the release the rows show %+v", seen)
	}
}

func TestTheWheelReachesContentThatHasJustChanged(t *testing.T) {
	for name, build := range map[string]func() (element scene.Element, change func()){
		"list": func() (scene.Element, func()) {
			list := base.NewList(base.ListConfig[string]{Items: items(20)})
			return list.Element(), func() { list.SetItems(items(21)) }
		},
		"transcript": func() (scene.Element, func()) {
			transcript := transcriptModel(t, base.TranscriptConfig{})
			transcriptAdd(t, transcript, transcriptBody(strings.Repeat("line\n", 20)))
			transcript.Scroll().ToTop()
			return transcript.Element(), func() { transcriptAdd(t, transcript, transcriptBody("more")) }
		},
		"editor": func() (scene.Element, func()) {
			editor := base.NewEditor(base.EditorConfig{Initial: strings.Repeat("line\n", 20)})
			return editor.Element(), func() { editor.Insert("more") }
		},
	} {
		element, change := build()
		root := scenetest.For(t).Mount(element)
		root.Draw(grid.NewSurface(8, 4).View())
		change()
		if !root.Handle(wheel(input.WheelUp)) {
			t.Errorf("a changed %s lost the wheel", name)
		}
	}
}

// The place is not known in text that has changed since. The press is still on the editor.
func TestAPressOnChangedTextFocusesTheEditorAndLeavesTheCursor(t *testing.T) {
	for _, test := range []struct {
		name       string
		singleLine bool
		change     func(*base.Editor)
		at         int
	}{
		{"text", false, func(editor *base.Editor) { editor.SetText("one two three") }, 2},
		{"one line", true, func(editor *base.Editor) { editor.SetText("one two three") }, 2},
		{"mask", true, func(editor *base.Editor) { editor.SetMask("**") }, 1},
	} {
		for _, moment := range []string{"after the change", "while it is written"} {
			t.Run(test.name+" "+moment, func(t *testing.T) {
				list := base.NewList(base.ListConfig[string]{Items: items(1)})
				editor := base.NewEditor(base.EditorConfig{Initial: "one two", SingleLine: test.singleLine})
				root := scenetest.For(t).Mount(scene.NewGroup(scene.GroupConfig{Items: []scene.Item{
					{Element: list.Element(), Size: layout.Fixed(1)}, {Element: editor.Element(), Size: layout.Fixed(1)},
				}}))
				draw := func() { root.Draw(grid.NewSurface(20, 2).View()) }
				draw()
				testcheck.NoError(t, root.RequestFocus(list.Element().Target()))
				shown := root.Progress().WrittenSequence
				begun := shown
				test.change(editor)
				if moment != "after the change" {
					draw()
					begun++
				}
				cursor := editor.Cursor()
				root.HandleInput(root.CaptureInput(regionPress(2, 1), func(time.Time) (uint64, uint64, bool) { return shown, begun, true }))
				draw()
				root.Handle(regionDrag(5, 1))
				root.Handle(regionRelease(5, 1))
				if !editor.Element().Focused() || editor.Cursor() != cursor || editor.Selected() != "" {
					t.Fatalf("the press left the focus %t, the cursor at %v and %q selected", editor.Element().Focused(), editor.Cursor(), editor.Selected())
				}
				root.Handle(regionPress(2, 1))
				if got := editor.Cursor(); got != (text.Position{Byte: test.at}) {
					t.Fatalf("a press on what is shown now put the cursor at %v", got)
				}
			})
		}
	}
}
