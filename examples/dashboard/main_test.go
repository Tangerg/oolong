package main

import (
	"image"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestCompletedDashboardStopsPainting(t *testing.T) {
	for _, motion := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			host := uitest.New(t, uitest.Config{Width: 70, Height: 14})
			var paints atomic.Int64
			app := program.ScreenConfig{Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
				d, err := newDashboard(runtime)
				if err != nil {
					return scene.Element{}, err
				}
				d.motion = motion
				d.work.rows().SetItems([]task{{name: "last task", total: 1}})
				d.Element().SetPaint(func(scene.Frame) { paints.Add(1) })
				return d.Element(), nil
			}}
			uitest.Start(t, app.Run)
			host.Shows(t, "waiting")
			host.Shows(t, "done")
			time.Sleep(dashboardTickInterval)
			before := paints.Load()
			time.Sleep(4 * dashboardTickInterval)
			if after := paints.Load(); after != before {
				t.Fatalf("motion=%v: completed dashboard painted %d extra frames", motion, after-before)
			}
		})
	}
}

func TestThePanesAndTheOrderAreBothTheReadersToChoose(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 70, Height: 14})
	app := program.ScreenConfig{Host: host, Build: buildDashboard}
	session := uitest.Start(t, app.Run)

	host.Shows(t, "tasks")
	host.Shows(t, "activity")
	host.Shows(t, "settings")
	host.Shows(t, "build")

	// A press on a heading sorts by it. The geometry is the table's, so the column
	// under the pointer is the column that gets the order.
	//
	// What is asserted is what reached the screen, and not the table's own state:
	// one goroutine owns the interface, and a test that reached into it from outside
	// would be breaking the rule the whole library is built on.
	host.Pointer(input.Mouse{
		Pos:    image.Pt(2, 2), // the strip is two rows, then the header
		Action: input.MouseDown,
		Button: input.ButtonLeft,
	})
	snapshot, err := host.Repaint(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	lint, test := strings.Index(snapshot.Frame, "lint"), strings.Index(snapshot.Frame, "test")
	if lint < 0 || test < 0 || lint >= test {
		t.Fatalf("rows are not in the selected order: %q", snapshot.Frame)
	}

	// A numeric shortcut writes the caller-owned selection and asks the controller
	// to settle focus. The same strip then projects that one source of truth.
	host.Type("2")
	host.Shows(t, "all of it")
	host.Shows(t, "1 tasks/tick")
	host.Send(input.Key{Code: input.Right})
	host.Shows(t, "2 tasks/tick")

	// The settings list changes the same bounded value, rather than holding a second
	// preference that only looks like it. Moving back proves both panes observe one
	// source of truth.
	host.Type("3")
	host.Shows(t, "motion")
	host.Shows(t, "2 tasks/tick")
	host.Send(input.Key{Code: input.Right})
	host.Shows(t, "3 tasks/tick")
	host.Type("2")
	host.Shows(t, "3 tasks/tick")

	host.Type("q")
	session.Wait()
}

func TestTheSliderAnswersThePressThatLandedOnIt(t *testing.T) {
	// A pointer region is staged in the coordinates of the frame the press will
	// arrive in. Asking the child frame for its own bounds gives a rectangle that
	// begins at zero, so the slider claimed whichever row happened to be first: a
	// press on the slider did nothing and a press on the row above it moved the rate.
	host := uitest.New(t, uitest.Config{Width: 70, Height: 14})
	app := program.ScreenConfig{Host: host, Build: buildDashboard}
	session := uitest.Start(t, app.Run)
	host.Type("2")
	host.Shows(t, "1 tasks/tick")

	// The activity pane begins below the two-row strip: the overall progress, then
	// the rate slider. Its track spans columns 5 through 56, and the column two
	// thirds along it is nearest the rate of 3.
	const progressRow, sliderRow, column = 2, 3, 39
	press := func(y int) {
		host.Pointer(input.Mouse{
			Pos:    image.Pt(column, y),
			Action: input.MouseDown,
			Button: input.ButtonLeft,
		})
	}

	press(progressRow)
	host.Shows(t, "1 tasks/tick")
	press(sliderRow)
	host.Shows(t, "3 tasks/tick")

	host.Type("q")
	session.Wait()
}

func TestTaskStatusIsDerivedFromCompletedWork(t *testing.T) {
	work := newQueue(kit.Theme{})
	states := func() []taskState {
		var states []taskState
		for _, item := range work.rows().Items() {
			states = append(states, item.state())
		}
		return states
	}
	if got := states(); !slices.Equal(got, []taskState{taskRunning, taskRunning, taskWaiting, taskWaiting}) {
		t.Fatalf("at first = %v", got)
	}
	work.advance(100)
	if got := states(); !slices.Equal(got, []taskState{taskDone, taskDone, taskDone, taskDone}) {
		t.Fatalf("finished = %v", got)
	}
}

func TestNumberedPaneShortcutsAndHelpFollowTheTabOwner(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 80, Height: 14})
	ready := make(chan *dashboard, 1)
	app := program.ScreenConfig{Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
		d, err := newDashboard(runtime)
		ready <- d
		return d.Element(), err
	}}
	session := uitest.Start(t, app.Run)
	d := uitest.Await(session, "dashboard construction", ready)
	change := func(apply func()) {
		t.Helper()
		if err := d.runtime.Dispatcher().Invoke(t.Context(), func() error { apply(); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	host.Shows(t, "1-3 pane")
	fourth := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { frame.Text(0, 0, "fourth pane", grid.Style{}) }})
	change(func() { d.tabs.Set(append(d.tabs.Items(), base.Tab{Title: "more", Content: fourth})...) })
	host.Shows(t, "1-4 pane")
	host.Type("4")
	host.Shows(t, "fourth pane")
	host.Send(input.Key{Rune: '2', Mods: input.Ctrl})
	change(func() {
		if d.tabs.Selected() != 3 {
			t.Error("a modified digit opened a pane")
		}
		d.tabs.Set(d.tabs.Items()[:1]...)
	})
	host.Shows(t, "1 pane")
	host.Type("4")
	change(func() {
		if d.tabs.Selected() != 0 {
			t.Error("a removed pane kept its shortcut")
		}
		keys := new(keymap.Map)
		keys.Bind(base.NextTab, input.Alt.Rune('n'))
		d.tabs.Bindings().SetMap(keys)
		d.shortcuts.Bindings().Map().Rebind(quitDashboard, input.Keys{{Rune: 'x'}})
	})
	host.Shows(t, "alt+n next tab  x quit")
	host.Type("x")
	session.Wait()
}
