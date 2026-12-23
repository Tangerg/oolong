package base_test

import (
	"image"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestListDragRequiresAnAcceptedPrimaryGesture(t *testing.T) {
	scenes := scenetest.For(t)

	for _, ending := range []string{"orphan", "right", "release", "cancel", "new press", "blank press", "replacement", "absence", "blur"} {
		t.Run(ending, func(t *testing.T) {
			list := base.NewList(base.ListConfig[int]{})
			list.SetItems([]int{0, 1, 2})
			root := scenes.Mount(list)
			view := grid.NewSurface(4, 4).View()
			root.Draw(view)
			mouse := func(action input.MouseAction, button input.Button, y int) bool {
				return root.Handle(input.Mouse{Action: action, Button: button, Pos: image.Pt(1, y)})
			}
			if ending != "orphan" && ending != "right" && ending != "blank press" {
				if !mouse(input.MouseDown, input.ButtonLeft, 0) {
					t.Fatal("primary press refused")
				}
			}
			switch ending {
			case "right", "new press":
				mouse(input.MouseDown, input.ButtonRight, 0)
			case "release":
				mouse(input.MouseUp, input.ButtonLeft, 0)
			case "cancel":
				mouse(input.MouseCancel, input.ButtonNone, -1)
			case "blank press":
				if mouse(input.MouseDown, input.ButtonLeft, 3) {
					t.Fatal("blank press accepted")
				}
			case "replacement":
				list.SetItems([]int{3, 4, 5})
				root.Draw(view)
			case "absence":
				root.Draw(grid.NewSurface(0, 0).View())
				root.Draw(view)
			case "blur":
				scenes.Focus(list, false)
			}
			for _, button := range []input.Button{input.ButtonRight, input.ButtonLeft, input.ButtonNone} {
				mouse(input.MouseDrag, button, 2)
				if list.Selected() != 0 {
					t.Fatalf("%v drag selected %d without an accepted primary press", button, list.Selected())
				}
			}
		})
	}
}

func TestSelectDeclinedPressCannotWriteThroughDrag(t *testing.T) {
	scenes := scenetest.For(t)

	value := "a"
	selectField := base.NewSelect(base.SelectConfig[string]{Initial: value, Options: base.Options("a", "b", "c")})
	selectField.SetOptions(base.Options("a", "b", "c"))
	scenes.Mount(selectField).Draw(grid.NewSurface(8, 3).View())
	scenes.Mount(selectField).Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonRight})
	scenes.Mount(selectField).Handle(input.Mouse{Action: input.MouseDrag, Button: input.ButtonRight, Pos: image.Pt(0, 2)})
	if chosenValue(selectField) != "a" {
		t.Fatalf("declined gesture wrote %q", chosenValue(selectField))
	}
}

func TestListPrimaryDragSurvivesAnUnrelatedRelease(t *testing.T) {
	scenes := scenetest.For(t)

	list := base.NewList(base.ListConfig[int]{})
	list.SetItems([]int{0, 1, 2})
	scenes.Mount(list).Draw(grid.NewSurface(4, 3).View())
	scenes.Mount(list).Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft})
	scenes.Mount(list).Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonRight})
	if !scenes.Mount(list).Handle(input.Mouse{Action: input.MouseDrag, Button: input.ButtonNone, Pos: image.Pt(1, 2)}) || list.Selected() != 2 {
		t.Fatal("an unrelated release canceled the accepted primary drag")
	}
	scenes.Mount(list).Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonNone})
	if scenes.Mount(list).Handle(input.Mouse{Action: input.MouseDrag, Button: input.ButtonLeft}) || list.Selected() != 2 {
		t.Fatal("the unspecified release did not end the primary drag")
	}
}

func assertRowHit(t *testing.T, hit func(image.Point) (int, bool), point image.Point, want int) {
	t.Helper()
	got, ok := hit(point)
	if ok != (want >= 0) || ok && got != want {
		t.Fatalf("Hit(%v) = (%d, %v), want index %d", point, got, ok, want)
	}
}

type hitFrameProbe struct {
	child interface {
		Element() scene.Element
		Draw(frame scene.Frame)
	}
	inspect func()
}

func (p *hitFrameProbe) Element() scene.Element {
	element := p.child.Element()
	if !element.Alive() {
		element.SetPaint(p.Draw)
	}
	return element
}

func (p *hitFrameProbe) Draw(frame scene.Frame) {
	p.child.Draw(frame)
	if p.inspect != nil {
		p.inspect()
	}
}

func TestListHitUsesBothVisibleAxesAndRejectsBlankRows(t *testing.T) {
	scenes := scenetest.For(t)

	list := base.NewList(base.ListConfig[int]{})
	assertRowHit(t, list.Hit, image.Pt(0, 0), -1)
	list.SetItems([]int{0, 1, 2})
	assertRowHit(t, list.Hit, image.Pt(0, 0), -1)
	scenes.Mount(list).Draw(grid.NewSurface(4, 4).View())
	for _, test := range []struct {
		point image.Point
		want  int
	}{
		{point: image.Pt(0, 0), want: 0},
		{point: image.Pt(3, 2), want: 2},
		{point: image.Pt(-1, 1), want: -1},
		{point: image.Pt(4, 1), want: -1},
		{point: image.Pt(1, -1), want: -1},
		{point: image.Pt(1, 4), want: -1},
		{point: image.Pt(1, 3), want: -1},
	} {
		assertRowHit(t, list.Hit, test.point, test.want)
	}
	if list.Selected() != 0 || list.Scroll().Offset() != 0 || list.Scroll().FollowingEnd() {
		t.Fatal("hit queries changed list selection or scrolling")
	}
	list.SetItems(nil)
	scenes.Mount(list).Draw(grid.NewSurface(4, 4).View())
	assertRowHit(t, list.Hit, image.Pt(0, 0), -1)
}

func TestListHitKeepsTheLogicalRowOriginWhenClipped(t *testing.T) {
	scenes := scenetest.For(t)

	list := base.NewList(base.ListConfig[int]{})
	list.SetItems([]int{0, 1, 2, 3, 4})
	view := grid.NewSurface(4, 2).View().Sub(image.Rect(-2, -1, 6, 4))
	scenes.Mount(list).Draw(view)
	for _, test := range []struct {
		point image.Point
		want  int
	}{
		{point: image.Pt(2, 1), want: 1},
		{point: image.Pt(5, 2), want: 2},
		{point: image.Pt(1, 2), want: -1},
		{point: image.Pt(6, 2), want: -1},
		{point: image.Pt(3, 0), want: -1},
		{point: image.Pt(3, 3), want: -1},
	} {
		assertRowHit(t, list.Hit, test.point, test.want)
	}
}

func TestListHitWaitsForTheWholeFrameToCommit(t *testing.T) {
	scenes := scenetest.For(t)

	list := base.NewList(base.ListConfig[int]{})
	list.SetItems([]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9})
	probe := &hitFrameProbe{child: list}
	root := scenes.Mount(probe)
	root.Draw(grid.NewSurface(4, 3).View())
	list.Scroll().By(4)
	assertRowHit(t, list.Hit, image.Pt(3, 2), 2)
	if list.Selected() != 0 || list.Scroll().Offset() != 4 {
		t.Fatal("hit query changed selection or pending scroll position")
	}
	probe.inspect = func() {
		assertRowHit(t, list.Hit, image.Pt(3, 2), 2)
		assertRowHit(t, list.Hit, image.Pt(1, 1), 1)
	}
	root.Draw(grid.NewSurface(2, 2).View())
	assertRowHit(t, list.Hit, image.Pt(3, 2), -1)
	assertRowHit(t, list.Hit, image.Pt(1, 1), 5)
	list.Select(9)
	assertRowHit(t, list.Hit, image.Pt(1, 1), 5)
	if list.Selected() != 9 || list.Scroll().Offset() != 8 {
		t.Fatal("hit query changed pending selection navigation")
	}
	probe.inspect = nil
	root.Draw(grid.NewSurface(2, 2).View())
	assertRowHit(t, list.Hit, image.Pt(1, 1), 9)
}

func TestListHitRejectsAReplacementUntilItsFrameCommits(t *testing.T) {
	scenes := scenetest.For(t)

	list := base.NewList(base.ListConfig[string]{})
	list.SetItems([]string{"old zero", "old one"})
	probe := &hitFrameProbe{child: list}
	root := scenes.Mount(probe)
	view := grid.NewSurface(4, 3).View()
	root.Draw(view)
	list.Select(1)
	list.SetItems([]string{"new zero", "new one"})
	assertRowHit(t, list.Hit, image.Pt(1, 1), -1)
	probe.inspect = func() {
		assertRowHit(t, list.Hit, image.Pt(1, 1), -1)
	}
	root.Draw(view)
	assertRowHit(t, list.Hit, image.Pt(1, 1), 1)
	if list.Selected() != 1 {
		t.Fatal("hit query changed the selection retained by index")
	}
	if item, _ := list.At(1); item != "new one" {
		t.Fatalf("hit index identifies %q instead of the replacement", item)
	}
	list.SetItems([]string{"only"})
	assertRowHit(t, list.Hit, image.Pt(1, 0), -1)
	probe.inspect = nil
	root.Draw(view)
	assertRowHit(t, list.Hit, image.Pt(1, 0), 0)
	assertRowHit(t, list.Hit, image.Pt(1, 1), -1)
}

func TestListHitPreservesTheCommittedFrameWhenDrawingFails(t *testing.T) {
	scenes := scenetest.For(t)

	for _, invalidFrame := range []bool{false, true} {
		list := base.NewList(base.ListConfig[int]{})
		list.SetItems([]int{0, 1, 2, 3, 4, 5, 6, 7})
		probe := &hitFrameProbe{child: list}
		root := scenes.Mount(probe)
		root.Draw(grid.NewSurface(4, 3).View())
		list.Scroll().By(4)
		probe.inspect = func() { panic("aborted hit frame") }
		func() {
			defer func() {
				var want any = "aborted hit frame"
				if invalidFrame {
					want = scene.ErrInvalid
				}
				if got := recover(); got != want {
					t.Fatalf("draw panic = %v, want %v", got, want)
				}
			}()
			if invalidFrame {
				list.Draw(scene.Frame{})
				return
			}
			root.Draw(grid.NewSurface(2, 2).View())
		}()
		assertRowHit(t, list.Hit, image.Pt(3, 2), 2)
		if list.Scroll().Offset() != 4 {
			t.Fatal("hit query changed scrolling after an aborted draw")
		}
		probe.inspect = nil
		root.Draw(grid.NewSurface(2, 2).View())
		assertRowHit(t, list.Hit, image.Pt(3, 2), -1)
		assertRowHit(t, list.Hit, image.Pt(1, 1), 5)
	}
}

func TestListHitClearsItsRegionWithAnEmptyCommittedFrame(t *testing.T) {
	scenes := scenetest.For(t)

	for _, empty := range []grid.View{
		{},
		grid.NewSurface(0, 3).View(),
		grid.NewSurface(4, 0).View(),
		grid.NewSurface(4, 3).View().Sub(image.Rect(4, 3, 8, 6)),
	} {
		list := base.NewList(base.ListConfig[int]{})
		list.SetItems([]int{0, 1, 2})
		root := scenes.Mount(list)
		view := grid.NewSurface(4, 3).View()
		root.Draw(view)
		assertRowHit(t, list.Hit, image.Pt(1, 1), 1)
		root.Draw(empty)
		assertRowHit(t, list.Hit, image.Pt(1, 1), -1)
		root.Draw(view)
		assertRowHit(t, list.Hit, image.Pt(1, 1), 1)
	}
}

func TestListPointerSelectionRejectsInvisiblePoints(t *testing.T) {
	scenes := scenetest.For(t)

	for _, action := range []input.MouseAction{input.MouseDown, input.MouseDrag} {
		for _, test := range []struct {
			name  string
			point image.Point
		}{
			{name: "left", point: image.Pt(1, 2)},
			{name: "right", point: image.Pt(6, 2)},
			{name: "above", point: image.Pt(3, 0)},
			{name: "below", point: image.Pt(3, 3)},
		} {
			t.Run(test.name, func(t *testing.T) {
				list := base.NewList(base.ListConfig[int]{})
				list.SetItems([]int{0, 1, 2, 3, 4})
				view := grid.NewSurface(4, 2).View().Sub(image.Rect(-2, -1, 6, 4))
				scenes.Mount(list).Draw(view)
				if scenes.Mount(list).Handle(input.Mouse{Action: action, Button: input.ButtonLeft, Pos: test.point}) {
					t.Fatalf("pointer action %v selected an invisible point %v", action, test.point)
				}
				if list.Selected() != 0 {
					t.Fatalf("an invisible pointer action moved selection to %d", list.Selected())
				}
			})
		}
	}
}

func TestListCallsRowRendererOnlyForUnclippedRows(t *testing.T) {
	scenes := scenetest.For(t)

	list := base.NewList(base.ListConfig[int]{})
	list.SetItems(make([]int, 100))
	var painted []int
	list.SetRow(func(_ base.RowView, row base.Row[int]) { painted = append(painted, row.At) })
	scenes.Mount(list).Draw(grid.NewSurface(4, 2).View().Sub(image.Rect(0, -50, 4, 50)))
	if len(painted) != 2 || painted[0] != 50 || painted[1] != 51 {
		t.Fatalf("painted %v, want just rows 50 and 51", painted)
	}
}

func TestKeypadArrowMovesListSelection(t *testing.T) {
	list := base.NewList(base.ListConfig[string]{})
	list.SetItems([]string{"first", "second"})
	root := scenetest.For(t).Mount(list)
	var parser input.Parser
	events := parser.Feed([]byte("\x1b[57420u"))
	if len(events) != 1 || !root.Handle(events[0]) || list.Selected() != 1 {
		t.Fatalf("keypad down: events=%v selected=%d", events, list.Selected())
	}
}

func TestTheWheelScrollsAListOrMovesItsCursorWhereThatIsFollowed(t *testing.T) {
	for _, follow := range []bool{false, true} {
		list := base.NewList(base.ListConfig[int]{Items: make([]int, 20), FollowSelection: follow})
		root := scenetest.For(t).Mount(list)
		draw := func() { root.Draw(grid.NewSurface(4, 3).View()) }
		draw()
		list.Select(2)
		draw()
		// Where the cursor is followed the window scrolls only as far as still shows it.
		for _, step := range []struct {
			name                 string
			scroll               func()
			selected, offset     int
			following, followsTo int
		}{
			{"down", func() { root.Handle(wheel(input.WheelDown)) }, 2, 1, 3, 1},
			{"up", func() { root.Handle(wheel(input.WheelUp)) }, 2, 0, 2, 1},
			{"by five rows", func() { list.Scroll().By(5) }, 2, 5, 2, 2},
		} {
			step.scroll()
			draw()
			want := [2]int{step.selected, step.offset}
			if follow {
				want = [2]int{step.following, step.followsTo}
			}
			if got := [2]int{list.Selected(), list.Scroll().Offset()}; got != want {
				t.Fatalf("follow=%t: scrolling %s left the cursor and the window at %v, want %v", follow, step.name, got, want)
			}
		}
	}
}

func TestAListShowsTheRowsItsScrollIsAskedFor(t *testing.T) {
	list := base.NewList(base.ListConfig[int]{Items: make([]int, 20)})
	root := scenetest.For(t).Mount(list)
	root.Draw(grid.NewSurface(4, 3).View())
	list.Scroll().Reveal(7, 8)
	root.Draw(grid.NewSurface(4, 3).View())
	if list.Selected() != 0 || list.Scroll().Offset() != 6 {
		t.Fatalf("revealing rows 7 and 8 left the cursor on %d and the window at %d", list.Selected(), list.Scroll().Offset())
	}
}
