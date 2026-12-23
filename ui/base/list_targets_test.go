package base_test

import (
	"context"
	"image"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

// targeted is a list whose rows end in two actions of their own, "pin" over the last
// two cells of "open", and what it was asked to do.
func targeted(row func(view base.RowView, row base.Row[string], pin, open base.RowTarget)) (*base.List[string], *[]string) {
	var done []string
	return base.NewList(base.ListConfig[string]{
		Items: []string{"one", "two", "three"}, FollowSelection: true,
		Row: func(view base.RowView, item base.Row[string]) {
			pin := view.Target(grid.Area(6, 0, 2, 1), "pin")
			row(view, item, pin, view.Target(grid.Area(4, 0, 4, 1), "open"))
		},
		Act: func(_ context.Context, item string, action keymap.Action) (scene.ActionState, error) {
			done = append(done, string(action)+" "+item)
			return scene.Applied, nil
		},
	}), &done
}

func TestTargetsFollowCommittedRowsAndCancelOnDragOrReplacement(t *testing.T) {
	list, done := targeted(func(base.RowView, base.Row[string], base.RowTarget, base.RowTarget) {})
	root := scenetest.For(t).Mount(list.Element())
	draw := func(rows int) { root.Draw(grid.NewSurface(8, rows).View()) }
	send := func(a input.MouseAction, x int) {
		root.Handle(input.Mouse{Button: input.ButtonLeft, Action: a, Pos: image.Pt(x, 0)})
	}
	draw(3)
	list.Select(2)
	draw(3)
	draw(1)
	for _, x := range []int{7, 5, 0} {
		send(input.MouseDown, x)
		draw(1)
		send(input.MouseUp, x)
	}
	want := []string{"pin three", "open three", "activate three"}
	if !slices.Equal(*done, want) {
		t.Fatalf("clicks on each part did %q, want %q", *done, want)
	}
	send(input.MouseDown, 7)
	send(input.MouseDrag, 5)
	send(input.MouseUp, 7)
	// Not every terminal reports the drag that took the pointer to another part.
	send(input.MouseDown, 7)
	send(input.MouseUp, 5)
	send(input.MouseDown, 7)
	list.SetItems([]string{"new"})
	draw(1)
	send(input.MouseUp, 7)
	if !slices.Equal(*done, want) {
		t.Fatalf("a press that ended elsewhere or on other rows did %q", (*done)[len(want):])
	}
}

func TestARowSeesThePointerOnItsPartsAndOnItself(t *testing.T) {
	type sight struct {
		hovered, pressed, pinHovered, pinPressed, openHovered, openPressed bool
	}
	seen := make(map[string]sight)
	list, _ := targeted(func(view base.RowView, row base.Row[string], pin, open base.RowTarget) {
		seen[row.Item] = sight{view.Hovered(), view.Pressed(), pin.Hovered(), pin.Pressed(), open.Hovered(), open.Pressed()}
	})
	root := scenetest.For(t).Mount(list.Element())
	move := func(x, y int) input.Mouse { return input.Mouse{Action: input.MouseMove, Pos: image.Pt(x, y)} }
	root.Draw(grid.NewSurface(10, 3).View())
	for _, test := range []struct {
		name  string
		event input.Mouse
		want  sight
	}{
		{"over the row", move(0, 1), sight{hovered: true}},
		{"over the outer part", move(4, 1), sight{hovered: true, openHovered: true}},
		{"over the part in front", move(7, 1), sight{hovered: true, pinHovered: true}},
		{"pressing it", regionPress(7, 1), sight{hovered: true, pressed: true, pinHovered: true, pinPressed: true}},
		{"dragging off it", regionDrag(5, 1), sight{hovered: true, openHovered: true}},
		{"released", regionRelease(5, 1), sight{hovered: true, openHovered: true}},
		{"gone to another row", move(7, 0), sight{}},
	} {
		root.Handle(test.event)
		root.Draw(grid.NewSurface(10, 3).View())
		if seen["two"] != test.want {
			t.Fatalf("%s: the row saw %+v, want %+v", test.name, seen["two"], test.want)
		}
	}
	if seen["one"] != (sight{hovered: true, pinHovered: true}) || seen["three"] != (sight{}) {
		t.Fatalf("the other rows saw %+v and %+v", seen["one"], seen["three"])
	}
}

// Rows that look the same wherever the pointer is have nothing to repaint as it moves.
func TestOnlyRowsThatAskAboutThePointerRepaintAsItMoves(t *testing.T) {
	for _, asks := range []bool{false, true} {
		list, _ := targeted(func(_ base.RowView, _ base.Row[string], pin, _ base.RowTarget) {
			if asks {
				pin.Hovered()
			}
		})
		root := scenetest.For(t).Mount(list.Element())
		root.Draw(grid.NewSurface(8, 3).View())
		changed, repaints := root.Changes(), false
		handled := root.Handle(input.Mouse{Action: input.MouseMove, Pos: image.Pt(7, 1)})
		select {
		case <-changed:
			repaints = true
		default:
		}
		if handled != asks || repaints != asks {
			t.Fatalf("rows that ask=%t: moving the pointer was handled=%t and repaints=%t", asks, handled, repaints)
		}
	}
}

func TestATargetIsOnlyWhatOfItIsOnTheRow(t *testing.T) {
	var done []keymap.Action
	list := base.NewList(base.ListConfig[string]{
		Items: []string{"one", "two"},
		Row: func(view base.RowView, _ base.Row[string]) {
			view.Target(image.Rect(-3, -1, 2, 5), "edge")
			view.Target(image.Rect(20, 0, 30, 1), "outside")
		},
		Act: func(_ context.Context, _ string, action keymap.Action) (scene.ActionState, error) {
			done = append(done, action)
			return scene.Applied, nil
		},
	})
	root := scenetest.For(t).Mount(list)
	root.Draw(grid.NewSurface(8, 2).View())
	for _, x := range []int{1, 2, 7} {
		root.Handle(regionPress(x, 1))
		root.Handle(regionRelease(x, 1))
	}
	if want := []keymap.Action{"edge", base.Activate, base.Activate}; !slices.Equal(done, want) {
		t.Fatalf("clicks did %q, want %q", done, want)
	}
	// A painter handed a view of no list still draws: nothing there can be pressed.
	var free base.RowView
	if target := free.Target(grid.Area(0, 0, 1, 1), "edge"); target.Hovered() || target.Pressed() || free.Hovered() || free.Pressed() {
		t.Fatal("a view outside a list claims the pointer")
	}
}
