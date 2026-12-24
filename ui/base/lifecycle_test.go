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
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestListDeclinesCoordinatesFromAReplacedCollection(t *testing.T) {
	scenes := scenetest.For(t)

	list := base.NewList(base.ListConfig[string]{})
	list.SetItems([]string{"old zero", "old one"})
	root := scenes.Mount(list)
	surface := grid.NewSurface(12, 2)
	root.Draw(surface.View())
	list.SetItems([]string{"new zero", "new one"})
	if root.Handle(regionPress(0, 1)) || list.Selected() != 0 {
		t.Fatal("old row geometry selected a new item")
	}
	root.Draw(surface.View())
	if !root.Handle(regionPress(0, 1)) || list.Selected() != 1 {
		t.Fatal("committed replacement did not receive its own press")
	}
}

func TestEditorNavigationIsConsumedAndManualScrollingWins(t *testing.T) {
	scenes := scenetest.For(t)

	editor := base.NewEditor(base.EditorConfig{})
	editor.SetText(strings.Repeat("line\n", 30))
	editor.SetCursor(text.Position{})
	root := scenes.Mount(editor)
	surface := grid.NewSurface(12, 5)
	root.Draw(surface.View())
	editor.Scroll().By(3)
	root.Draw(surface.View())
	root.Draw(grid.NewSurface(10, 4).View())
	if editor.Scroll().Offset() != 3 {
		t.Fatal("draw or resize replayed cursor navigation")
	}
	editor.SetCursor(text.Position{Line: 20})
	root.Draw(surface.View())
	if editor.Scroll().Offset() != 16 {
		t.Fatalf("cursor navigation was not revealed: %d", editor.Scroll().Offset())
	}
	editor.SetCursor(text.Position{Line: 25})
	editor.Scroll().ToTop()
	root.Draw(surface.View())
	if editor.Scroll().Offset() != 0 {
		t.Fatal("pending cursor navigation overrode later manual scrolling")
	}
	editor.Insert("x")
	root.Draw(surface.View())
	if editor.Scroll().Offset() != 21 {
		t.Fatal("editing did not return to the cursor")
	}
}

func TestATallEditorScrollsUnderTheWheel(t *testing.T) {
	scenes := scenetest.For(t)

	editor := base.NewEditor(base.EditorConfig{})
	editor.SetText(strings.Repeat("line\n", 30))
	root := scenes.Mount(editor)
	surface := grid.NewSurface(12, 5)
	root.Draw(surface.View())
	if editor.Scroll().Offset() != 26 {
		t.Fatalf("the cursor at the end was not revealed: offset %d", editor.Scroll().Offset())
	}
	if !root.Handle(input.Mouse{Pos: image.Pt(2, 2), Action: input.WheelUp}) {
		t.Fatal("the wheel over a tall field was not consumed")
	}
	root.Draw(surface.View())
	if editor.Scroll().Offset() != 25 || editor.Cursor().Line != 30 {
		t.Fatalf("the wheel left offset %d and moved the cursor to line %d, want offset 25 and the cursor kept", editor.Scroll().Offset(), editor.Cursor().Line)
	}
	if root.Handle(input.Mouse{Pos: image.Pt(2, 7), Action: input.WheelUp}) {
		t.Fatal("the wheel below the field was consumed")
	}

	single := base.NewEditor(base.EditorConfig{Initial: "one line", SingleLine: true})
	scenes.Mount(single).Draw(grid.NewSurface(12, 1).View())
	if scenes.Mount(single).Handle(input.Mouse{Pos: image.Pt(2, 0), Action: input.WheelDown}) {
		t.Fatal("a single line consumed the wheel it has no rows to scroll with")
	}
}

func TestEditorNavigationResolvesAgainstTheNextWrap(t *testing.T) {
	scenes := scenetest.For(t)

	editor := base.NewEditor(base.EditorConfig{})
	editor.SetText(strings.Repeat("a", 100))
	editor.SetCursor(text.Position{})
	root := scenes.Mount(editor)
	root.Draw(grid.NewSurface(20, 3).View())
	editor.SetCursor(text.Position{Byte: 90})
	root.Draw(grid.NewSurface(10, 3).View())
	if editor.Scroll().Offset() != 7 {
		t.Fatalf("navigation used the old wrap: offset %d, want 7", editor.Scroll().Offset())
	}
}

func TestEditorReleaseEndsDragWithoutClearingSelection(t *testing.T) {
	scenes := scenetest.For(t)

	editor := base.NewEditor(base.EditorConfig{})
	editor.SetText("abcdef")
	scenes.Paint(12, 1, editor)
	scenes.Mount(editor).Handle(regionPress(1, 0))
	scenes.Mount(editor).Handle(regionDrag(4, 0))
	if !scenes.Mount(editor).Handle(regionRelease(-1, 0)) || editor.Selected() != "bcd" {
		t.Fatal("outside release did not settle the gesture and preserve selection")
	}
	if scenes.Mount(editor).Handle(regionDrag(5, 0)) || editor.Selected() != "bcd" {
		t.Fatal("selection state kept a released drag alive")
	}
}

func TestPointerFollowsItsControlAndEndsAtAPresentationGap(t *testing.T) {
	pointer := newPointerControl(t, image.Rect(0, 0, 4, 1))
	pointer.Handle(regionPress(1, 0))
	pointer.Show(image.Rect(2, 0, 6, 1))
	pointer.Handle(regionRelease(5, 0))
	if !pointer.Clicked(input.ButtonLeft) {
		t.Fatal("moving the control lost its click")
	}
	pointer.Handle(regionPress(3, 0))
	pointer.Show(image.Rect(2, 1, 6, 2))
	pointer.Handle(regionRelease(3, 0))
	if !pointer.Clicked(input.ButtonLeft) {
		t.Fatal("a control that left a resting pointer lost its click")
	}
	pointer.Handle(regionPress(3, 1))
	pointer.Show(image.Rectangle{})
	pointer.Show(image.Rect(2, 1, 6, 2))
	pointer.Handle(regionRelease(3, 1))
	if pointer.Clicked(input.ButtonLeft) {
		t.Fatal("returning control revived an ended press")
	}
	late := pointer.root.CapturePresentedInput(regionPress(3, 1), pointer.root.Progress().WrittenSequence)
	pointer.Show(image.Rectangle{})
	pointer.Show(image.Rect(2, 1, 6, 2))
	pointer.root.HandleInput(late)
	pointer.Handle(regionRelease(3, 1))
	if pointer.Clicked(input.ButtonLeft) {
		t.Fatal("returning control took a press from before it was gone")
	}
}

func TestANewPatternReturnsToTheFirstResult(t *testing.T) {
	scenes := scenetest.For(t)

	list := base.NewList(base.ListConfig[string]{Items: slices.Repeat([]string{"matching"}, 30), Text: itself})
	scenes.Paint(12, 3, list)
	list.Scroll().By(5)
	scenes.Paint(12, 3, list)
	list.SetPattern("match")
	scenes.Paint(12, 3, list)
	if list.Scroll().Offset() != 0 {
		t.Fatal("new query kept an old result window")
	}
}

func TestFirstFrameResolvesTheLogicalCursorAtItsOwnWidth(t *testing.T) {
	scenes := scenetest.For(t)
	editor := base.NewEditor(base.EditorConfig{})
	editor.SetText("abcdefghij\nend\nnext")
	editor.HeightForWidth(2)
	editor.SetCursor(text.Position{Line: 1, Byte: 1})
	rows := scenes.Paint(4, 2, editor)
	if editor.Scroll().Offset() != 2 || !strings.Contains(rows[1], "end") {
		t.Fatalf("first frame offset = %d, rows = %q", editor.Scroll().Offset(), rows)
	}
}

func TestEditorNavigationUsesTheLeastScrollAfterWidening(t *testing.T) {
	scenes := scenetest.For(t)

	editor := base.NewEditor(base.EditorConfig{})
	editor.SetText(strings.Repeat("a", 600))
	editor.SetCursor(text.Position{})
	root := scenes.Mount(editor)
	root.Draw(grid.NewSurface(10, 3).View())
	editor.SetCursor(text.Position{Byte: 200})
	root.Draw(grid.NewSurface(20, 3).View())
	if editor.Scroll().Offset() != 8 {
		t.Fatalf("old wrap over-scrolled new layout: %d, want 8", editor.Scroll().Offset())
	}
}

func TestSliderSettlesInvalidatedGestures(t *testing.T) {
	scenes := scenetest.For(t)

	for _, cause := range []string{"outside press", "hidden track", "focus loss"} {
		t.Run(cause, func(t *testing.T) {
			slider := base.NewSlider(base.SliderConfig{Maximum: 100})
			track := &sliderTrack{control: slider, rect: image.Rect(0, 0, 11, 1)}
			root := scenes.Mount(track)
			surface := grid.NewSurface(12, 2)
			root.Draw(surface.View())
			root.Handle(regionPress(5, 0))
			switch cause {
			case "outside press":
				root.Handle(regionPress(0, 1))
			case "hidden track":
				track.rect = image.Rectangle{}
				root.Draw(surface.View())
				track.rect = image.Rect(0, 0, 11, 1)
				root.Draw(surface.View())
			case "focus loss":
				scenes.Focus(slider, false)
			}
			root.Handle(regionDrag(9, 0))
			root.Handle(regionRelease(9, 0))
			if slider.Value() != 50 {
				t.Fatal("invalidated gesture changed the slider")
			}
		})
	}
}

func TestADeferredActionCannotReachAnotherItem(t *testing.T) {
	for _, change := range []string{"replace", "select", "select and return"} {
		var resolve func()
		keys := &keymap.Map{}
		keys.SetResolver(func(_ time.Duration, fn func()) func() {
			resolve = fn
			return func() {}
		})
		g := input.Chord{Code: input.Character, Rune: 'g'}
		keys.Bind(base.Increase, g)
		keys.Bind(base.Decrease, g, g)
		changes := 0
		list := base.NewList(base.ListConfig[string]{
			Items: []string{"one", "two"}, Keys: keys,
			Act: func(context.Context, string, keymap.Action) (scene.ActionState, error) {
				changes++
				return scene.Applied, nil
			},
		})
		list.Bindings().Handle(input.Key{Code: input.Character, Rune: 'g'})
		switch change {
		case "replace":
			list.SetItems([]string{"new", "items"})
		case "select":
			list.Select(1)
		case "select and return":
			list.Select(1)
			list.Select(0)
		}
		resolve()
		if changes != 0 {
			t.Fatalf("a deferred action edited a stale selection after %s", change)
		}
		list.Bindings().Handle(input.Key{Code: input.Character, Rune: 'g'})
		if changes != 0 {
			t.Fatal("new row inherited a partial sequence")
		}
	}
}

func TestListBoundaryNavigationRevealsAnUnmovedCursor(t *testing.T) {
	scenes := scenetest.For(t)

	list := base.NewList(base.ListConfig[int]{})
	list.SetItems(make([]int, 30))
	scenes.Paint(12, 3, list)
	list.Scroll().By(5)
	scenes.Paint(12, 3, list)
	list.Do(base.SelectFirst)
	scenes.Paint(12, 3, list)
	if list.Selected() != 0 || list.Scroll().Offset() != 0 {
		t.Fatal("explicit navigation left its unchanged cursor off screen")
	}
}

func TestNewCompletionOfferCancelsPendingAcceptance(t *testing.T) {
	var resolve func()
	keys := &keymap.Map{}
	keys.SetResolver(func(_ time.Duration, fn func()) func() {
		resolve = fn
		return func() {}
	})
	g := input.Chord{Code: input.Character, Rune: 'g'}
	keys.Bind(base.Accept, g)
	keys.Bind(base.SelectNext, g, g)
	accepted := false
	completion := base.NewCompletion(base.CompletionConfig{Keys: keys, Accept: func(base.Candidate, base.Token) { accepted = true }})
	completion.Offer(base.Token{Query: "old"}, []base.Candidate{{Text: "old candidate"}})
	completion.Bindings().Handle(input.Key{Code: input.Character, Rune: 'g'})
	completion.Offer(base.Token{Query: "new"}, []base.Candidate{{Text: "new candidate"}})
	resolve()
	if accepted || !completion.Open() {
		t.Fatal("a new query inherited pending acceptance")
	}
}
