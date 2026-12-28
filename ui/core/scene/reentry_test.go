package scene_test

import (
	"errors"
	"image"
	"runtime"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestReleaseDuringPressDoesNotRestoreCapture(t *testing.T) {
	a := control()
	r := root(t, a.element)
	draw(t, r, 10, 1, 0)
	a.onEvent = func(event scene.Event) {
		if mouse, ok := event.Input().(input.Mouse); ok && mouse.Action == input.MouseDown {
			a.onEvent = nil
			r.Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonLeft})
		}
	}
	r.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft})
	r.Handle(input.Mouse{Action: input.MouseDrag, Button: input.ButtonLeft, Pos: image.Pt(0, 9)})
	if got := mouseActions(a.events); !slices.Equal(got, []input.MouseAction{input.MouseDown}) {
		t.Fatalf("older handler revived a released gesture: %v", got)
	}
}

func TestCancellationMayStartANewerCapture(t *testing.T) {
	a, b := control(), control()
	g := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{item("a", a.element), item("b", b.element)}})
	r := root(t, g.Element())
	draw(t, r, 10, 2, 0)
	r.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft})
	a.onEvent = func(event scene.Event) {
		if mouse, ok := event.Input().(input.Mouse); ok && mouse.Action == input.MouseCancel {
			a.onEvent = nil
			r.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonRight, Pos: image.Pt(0, 1)})
		}
	}
	r.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft})
	r.Handle(input.Mouse{Action: input.MouseDrag, Button: input.ButtonRight, Pos: image.Pt(0, 8)})
	if got := mouseActions(b.events); !slices.Equal(got, []input.MouseAction{input.MouseDown, input.MouseDrag}) {
		t.Fatalf("old cancellation cleared newer capture: %v", got)
	}
}

func TestARedrawDuringCancellationCannotRetargetThePress(t *testing.T) {
	a, b := control(), control()
	g := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{item("a", a.element), item("b", b.element)}})
	r := root(t, g.Element())
	draw(t, r, 10, 2, 0)
	r.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft})
	a.onEvent = func(event scene.Event) {
		if mouse, ok := event.Input().(input.Mouse); ok && mouse.Action == input.MouseCancel {
			a.onEvent = nil
			testcheck.NoError(t, g.Move(0, 1))
			draw(t, r, 10, 2, 0)
		}
	}
	r.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: image.Pt(0, 1)})
	if got := mouseActions(b.events); !slices.Equal(got, []input.MouseAction{input.MouseDown}) {
		t.Fatalf("the press left what was under it when it arrived: %v", got)
	}
}

func TestAbnormalCallbackDoesNotClearNewerCapture(t *testing.T) {
	a, b := control(), control()
	g := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{item("a", a.element), item("b", b.element)}})
	r := root(t, g.Element())
	draw(t, r, 10, 2, 0)
	a.onEvent = func(event scene.Event) {
		if mouse, ok := event.Input().(input.Mouse); ok && mouse.Action == input.MouseDown {
			a.onEvent = nil
			r.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonRight, Pos: image.Pt(0, 1)})
			panic("interrupted callback")
		}
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("callback failure was suppressed")
			}
		}()
		r.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft})
	}()
	r.Handle(input.Mouse{Action: input.MouseDrag, Button: input.ButtonRight, Pos: image.Pt(0, 8)})
	if got := mouseActions(b.events); !slices.Equal(got, []input.MouseAction{input.MouseDown, input.MouseDrag}) {
		t.Fatalf("unwind cleared newer capture: %v", got)
	}
}

func TestPurePhasesRejectOwnerMutationBeforeItChangesState(t *testing.T) {
	value := 1
	var e scene.Element
	mutate := func() error {
		if err := e.CheckMutation(); err != nil {
			return err
		}
		value++
		e.Invalidate()
		return nil
	}
	e = scene.NewElement(scene.ElementConfig{
		Paint: func(scene.Frame) {
			if err := mutate(); !errors.Is(err, scene.ErrBusy) {
				t.Fatalf("paint mutation: %v", err)
			}
		},
		Semantics: func() scene.Semantic {
			if err := mutate(); !errors.Is(err, scene.ErrBusy) {
				t.Fatalf("observe mutation: %v", err)
			}
			return scene.Semantic{Role: scene.RoleStatus}
		},
	})
	r := root(t, e)
	p, err := r.Prepare(grid.NewSurface(1, 1).View())
	testcheck.NoError(t, err)
	if err := mutate(); !errors.Is(err, scene.ErrBusy) {
		t.Fatalf("pending frame mutation: %v", err)
	}
	p.Commit(0)
	if _, err := r.Observe(scene.Query{}); err != nil {
		t.Fatalf("r.Observe: %v", err)
	}
	if value != 1 {
		t.Fatal("failed phase check corrupted model state")
	}
}

func TestFocusTransferAndRoundTripEndOldKeyPropagation(t *testing.T) {
	for _, test := range []struct {
		name      string
		roundTrip bool
	}{
		{"transfer", false},
		{"round trip", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, b := control(), control()
			a.takes = false
			parentKeys := 0
			g := scene.NewGroup(scene.GroupConfig{Element: scene.ElementConfig{Handle: func(scene.Event) scene.EventResult { parentKeys++; return scene.EventResult{Consumed: true} }}, Items: []scene.Item{item("a", a.element), item("b", b.element)}})
			r := root(t, g.Element())
			a.onEvent = func(scene.Event) {
				testcheck.NoError(t, b.element.RequestFocus())
				if test.roundTrip {
					testcheck.NoError(t, a.element.RequestFocus())
				}
			}
			if !r.Handle(input.Key{Code: input.Tab}) || parentKeys != 0 {
				t.Fatal("old key escaped a changed focus scope")
			}
			if a.element.Focused() != test.roundTrip {
				t.Fatal("old propagation overwrote the requested focus")
			}
		})
	}
}

func TestContentRevocationCannotClearACaptureStartedByItsCancelCallback(t *testing.T) {
	var r *scene.Root
	var revision uint64
	var released bool
	first := scene.NewElement(scene.ElementConfig{Content: func() scene.ContentVersion { return scene.ContentVersion{Revision: revision} }, Handle: func(event scene.Event) scene.EventResult {
		mouse, ok := event.Input().(input.Mouse)
		if !ok {
			return scene.EventResult{}
		}
		if mouse.Action == input.MouseCancel {
			r.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: image.Pt(2, 1)})
		}
		return scene.EventResult{Consumed: true, Capture: mouse.Action == input.MouseDown}
	}})
	second := scene.NewElement(scene.ElementConfig{Handle: func(event scene.Event) scene.EventResult {
		mouse, ok := event.Input().(input.Mouse)
		if !ok {
			return scene.EventResult{}
		}
		if mouse.Action == input.MouseUp {
			released = true
		}
		return scene.EventResult{Consumed: true, Capture: mouse.Action == input.MouseDown}
	}})
	group := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{{Element: first, Size: layout.Fixed(1)}, {Element: second, Size: layout.Fixed(1)}}})
	r = root(t, group.Element())
	draw(t, r, 10, 2, 1)
	r.Wrote(1)
	r.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: image.Pt(2, 0)})
	revision++
	r.Changed()
	r.Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonLeft, Pos: image.Pt(2, 0)})
	r.Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonLeft, Pos: image.Pt(2, 1)})
	if !released {
		t.Fatal("the obsolete release cleared the replacement capture")
	}
}

func TestOldDeliveryCannotMoveCurrentFocus(t *testing.T) {
	a, b := control(), control()
	r := root(t, scene.NewGroup(scene.GroupConfig{Items: []scene.Item{item("a", a.element), item("b", b.element)}}).Element())
	var saved scene.Event
	a.onEvent = func(event scene.Event) {
		saved = event
		testcheck.NoError(t, b.element.RequestFocus())
		if err := event.RequestFocus(); !errors.Is(err, scene.ErrStale) {
			t.Errorf("obsolete key reclaimed focus: %v", err)
		}
	}
	r.Handle(input.Key{Code: input.Tab})
	if saved.FocusNext() || !b.element.Focused() {
		t.Fatal("an expired key traversed focus")
	}
}

func TestPressCannotBeClaimedAfterItsDeliveryReturns(t *testing.T) {
	a := control()
	r := root(t, a.element)
	draw(t, r, 10, 1, 0)
	var press scene.Event
	a.takes = false
	a.onEvent = func(event scene.Event) { press = event }
	r.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft})
	if err := press.Capture(); !errors.Is(err, scene.ErrStale) {
		t.Fatalf("retained press claimed capture: %v", err)
	}
}

func TestEventAuthorityEndsWithItsCallback(t *testing.T) {
	for _, exit := range []string{"return", "panic", "goexit"} {
		t.Run(exit, func(t *testing.T) {
			var saved scene.Event
			element := scene.NewElement(scene.ElementConfig{
				Focusable: func() bool { return true },
				Handle: func(event scene.Event) scene.EventResult {
					saved = event
					if err := event.RequestFocus(); err != nil {
						t.Errorf("active callback lost authority: %v", err)
					}
					switch exit {
					case "panic":
						panic("interrupted delivery")
					case "goexit":
						runtime.Goexit()
					}
					return scene.EventResult{Consumed: true}
				},
			})
			r := root(t, element)
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer func() {
					failure := recover()
					if exit == "panic" && failure != "interrupted delivery" || exit != "panic" && failure != nil {
						t.Errorf("delivery exit = %v", failure)
					}
				}()
				r.Handle(input.Key{Code: input.Tab})
			}()
			<-done
			if saved.Target() != element.Target() {
				t.Fatal("callback did not receive its target")
			}
			if err := saved.RequestFocus(); !errors.Is(err, scene.ErrStale) || saved.FocusNext() {
				t.Fatalf("completed callback retained event authority: %v", err)
			}
		})
	}
}
