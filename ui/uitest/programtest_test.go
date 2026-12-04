package uitest_test

import (
	"context"
	"io"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/uitest"
)

type component struct {
	runtime *program.Runtime
	text    string
}

type styledComponent struct{ split bool }

func (c styledComponent) Draw(view grid.View) {
	red := grid.Style{FG: grid.RGBColor(255, 0, 0)}
	green := grid.Style{FG: grid.RGBColor(0, 255, 0)}
	view.Text(0, 0, "hello ", red)
	if c.split {
		view.Text(0, 1, "world", green)
		return
	}
	view.Text(6, 0, "world", green)
}

func (styledComponent) Handle(input.Event) bool { return false }

// editable answers the keys Type cannot spell as well as the ones it can, so a test
// can drive both halves of a keyboard through one component.
type editable struct {
	runtime *program.Runtime
	text    string
}

func (e *editable) Draw(view grid.View) { view.Text(0, 0, e.text, grid.Style{}) }

func (e *editable) Handle(event input.Event) bool {
	key, ok := event.(input.Key)
	if !ok || !key.Down() {
		return false
	}
	switch {
	case key.Code == input.Backspace:
		e.text = e.text[:max(len(e.text)-1, 0)]
	case key.Rune == 'q':
		e.runtime.Quit()
	default:
		e.text += string(key.Rune)
	}
	return true
}

func (c *component) Draw(view grid.View) { view.Text(0, 0, c.text, grid.Style{}) }

func (c *component) Handle(event input.Event) bool {
	key, ok := event.(input.Key)
	if !ok || !key.Down() {
		return false
	}
	if key.Rune == 'q' {
		c.runtime.Quit()
		return true
	}
	c.text += string(key.Rune)
	return true
}

func TestHostDrivesAProgramWithoutATerminal(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 30, Height: 4})
	app := program.ScreenConfig{
		Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
			return fixtureElement(&component{runtime: runtime, text: "ready"}), nil
		},
	}
	session := uitest.Start(t, app.Run)

	host.Shows(t, "ready")
	host.Type("!")
	host.Shows(t, "ready!")
	host.Type("q")
	session.Wait()
}

func TestOnlyTheTestDriverCanSendEventsOrCloseTheHost(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 20, Height: 3})
	source := host.Input()
	if _, ok := source.(io.Closer); ok {
		t.Error("reading input grants the ability to close the host")
	}
	if _, ok := source.(interface{ Send(event input.Event) bool }); ok {
		t.Error("reading input grants the ability to inject events")
	}
	testcheck.NoError(t, host.Close())
	if _, open := <-source.Events(); open || source.Err() != nil {
		t.Fatal("closing the host did not finish its input")
	}
}

func TestHostDoesNotInventOptionalCapabilities(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 20, Height: 3})
	if _, ok := any(host).(program.GroundHost); ok {
		t.Fatal("test host implements GroundHost; capability absence cannot be tested")
	}
	if _, ok := any(host).(program.CopyHost); ok {
		t.Fatal("test host implements CopyHost; capability absence cannot be tested")
	}
	if _, ok := any(host).(program.NotifyHost); ok {
		t.Fatal("test host implements NotifyHost; capability absence cannot be tested")
	}
}

func TestTextAssertionsIgnoreAppearanceButNotGeometryBoundaries(t *testing.T) {
	for _, test := range []struct {
		name  string
		split bool
	}{
		{name: "appearance is transparent"},
		{name: "geometry remains a boundary", split: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := uitest.New(t, uitest.Config{Width: 20, Height: 3})
			app := program.ScreenConfig{
				Host: host, Build: func(*program.Runtime) (scene.Element, error) {
					return fixtureElement(styledComponent{split: test.split}), nil
				},
			}
			uitest.Start(t, app.Run)
			host.Shows(t, "hello")
			if test.split {
				host.Hides(t, "hello world")
				return
			}
			host.Shows(t, "hello world")
		})
	}
}

func TestEventsCanBeQueuedBeforeTheProgramStarts(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 20, Height: 3})
	for range 1_000 {
		if !host.Send(input.Key{Code: input.Down}) {
			t.Fatal("open host refused an event")
		}
	}
}

func TestResizeUsesTheProgramSurfaceBound(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 20, Height: 3})
	for _, size := range []struct{ width, height int }{
		{0, 3}, {-1, 3}, {grid.MaxTerminalCells, 2},
	} {
		if host.Resize(size.width, size.height) {
			t.Errorf("Resize(%d, %d) accepted invalid geometry", size.width, size.height)
		}
	}
	if !host.Resize(40, 6) {
		t.Fatal("Resize rejected valid geometry")
	}
}

// TestPressDeliversKeysTypeCannotSpell. Type is for text, and there is no character
// that means Backspace or Down; a test that could only send runes could exercise a
// widget's typing and none of its navigation.
func TestPressDeliversKeysTypeCannotSpell(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 20, Height: 3})
	app := program.ScreenConfig{
		Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
			return fixtureElement(&editable{runtime: runtime, text: "ready"}), nil
		},
	}
	session := uitest.Start(t, app.Run)

	host.Shows(t, "ready")
	if !host.Press(input.Backspace) {
		t.Fatal("open host refused a key press")
	}
	// Hides rather than Shows("read"): every prefix of the old text is still in the
	// old text, so only the disappearance of the last character says the key landed.
	host.Hides(t, "ready")
	host.Type("q")
	session.Wait()
}

// TestFramesKeepEveryWriteWhileFrameKeepsTheLast separates the two output questions.
// Frame answers "what does the screen hold now", which is one diff; Frames answers
// "what did the program send, in order", which is the only way to assert that
// something appeared and then went away rather than never having been drawn.
func TestFramesKeepEveryWriteWhileFrameKeepsTheLast(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 20, Height: 3})
	app := program.ScreenConfig{
		Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
			return fixtureElement(&editable{runtime: runtime, text: "alpha"}), nil
		},
	}
	uitest.Start(t, app.Run)

	host.Shows(t, "alpha")
	for range len("alpha") {
		host.Press(input.Backspace)
	}
	host.Type("beta")
	host.Shows(t, "beta")

	if frames := host.Frames(); !strings.Contains(frames, "alpha") {
		t.Errorf("Frames lost an earlier write: %q", frames)
	}
	if frame := host.Frame(); strings.Contains(frame, "alpha") {
		t.Errorf("Frame kept a superseded write: %q", frame)
	}
}

func TestPrequeuedRepaintReportsTheCanvasThatReallyDrewIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		host := uitest.New(t, uitest.Config{Width: 8, Height: 2})
		result := make(chan uitest.FrameSnapshot, 1)
		go func() {
			snapshot, err := host.Repaint(t.Context())
			if err != nil {
				t.Error(err)
			}
			result <- snapshot
		}()
		synctest.Wait()
		// The repaint was requested at 8×2, but before the program opened the
		// terminal it grew. Its first and subsequent frames use the opening size.
		host.Resize(20, 3)
		run := make(chan error, 1)
		go func() {
			run <- (program.ScreenConfig{Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
				return fixtureElement(&component{runtime: runtime, text: "complete frame"}), nil
			}}).Run(t.Context())
		}()
		snapshot := <-result
		host.Type("q")
		testcheck.NoError(t, <-run)
		if snapshot.Width != 20 || snapshot.Height != 3 || !strings.Contains(snapshot.Frame, "complete frame") {
			t.Fatalf("acknowledged the wrong canvas: %+v", snapshot)
		}
	})
}

func TestAwaitRetainsTheLastReplyAfterProgramExit(t *testing.T) {
	reply := make(chan int, 1)
	run := uitest.Start(t, func(context.Context) error {
		reply <- 7
		return nil
	})
	<-run.Done()
	if got := uitest.Await(run, "the final reply", reply); got != 7 {
		t.Fatalf("reply = %d, want 7", got)
	}
}
