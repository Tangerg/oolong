package base_test

import (
	"image"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestListTargetsFollowCommittedRowsAndCancelOnDragOrReplacement(t *testing.T) {
	var state base.RowState
	var actions []string
	list := base.NewList(base.ListConfig[string]{
		Items: []string{"one", "two", "three"}, FollowSelection: true,
		InteractiveRow: func(_ grid.View, _ int, _ string, s base.RowState) []base.RowTarget {
			state = s
			return []base.RowTarget{{Area: grid.Area(4, 0, 4, 1), Action: "open"}, {Area: grid.Area(6, 0, 2, 1), Action: "pin"}}
		},
		Action: func(_ int, v string, action keymap.Action) { actions = append(actions, v+string(action)) },
	})
	root := scenetest.For(t).Mount(list.Element())
	draw := func(rows int) { root.Draw(grid.NewSurface(8, rows).View()) }
	send := func(a input.MouseAction, x int) {
		root.Handle(input.Mouse{Button: input.ButtonLeft, Action: a, Pos: image.Pt(x, 0)})
	}
	draw(3)
	list.Select(2)
	draw(3)
	draw(1)
	send(input.MouseMove, 7)
	send(input.MouseDown, 7)
	draw(1)
	if !state.Selected || !state.Pressed || state.HoverAction != "pin" || state.PressAction != "pin" {
		t.Fatalf("state=%+v", state)
	}
	send(input.MouseUp, 7)
	send(input.MouseDown, 7)
	send(input.MouseDrag, 5)
	send(input.MouseUp, 7)
	send(input.MouseDown, 7)
	list.SetItems([]string{"new"})
	draw(1)
	send(input.MouseUp, 7)
	if len(actions) != 1 || actions[0] != "threepin" {
		t.Fatalf("actions=%v", actions)
	}
}
