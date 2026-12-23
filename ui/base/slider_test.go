package base_test

import (
	"errors"
	"image"
	"math"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestASliderAsksOnlyForNumbersWithinItsBounds(t *testing.T) {
	slider := base.NewSlider(base.SliderConfig{Initial: 3, Minimum: -10, Maximum: 10, Step: 4})
	for _, step := range []struct{ steps, value int }{{-1, -1}, {-2, -9}, {-100, -10}, {4, 6}, {math.MaxInt, 10}, {math.MinInt, -10}} {
		if !slider.Move(step.steps) || slider.Value() != step.value {
			t.Fatalf("%d steps left %d, want %d", step.steps, slider.Value(), step.value)
		}
	}
}

func TestBoundsMoveOnlyANumberOfTheSlidersOwn(t *testing.T) {
	own := base.NewSlider(base.SliderConfig{Initial: 50, Maximum: 10})
	if own.Value() != 10 {
		t.Fatalf("started on %d, want the nearest number within the bounds", own.Value())
	}
	own.SetBounds(2, 5)
	if own.Value() != 5 {
		t.Fatalf("narrower bounds left %d", own.Value())
	}
	owner := base.NewValue(base.ValueConfig[int]{Initial: 50})
	shared := base.NewSlider(base.SliderConfig{Owner: owner, Maximum: 10})
	shared.SetBounds(0, 20)
	if owner.Get() != 50 || shared.Position(21) != 20 {
		t.Fatalf("a shared number became %d with the thumb on cell %d", owner.Get(), shared.Position(21))
	}
	// A step from beyond the bounds starts where the thumb is.
	if shared.Move(-1); owner.Get() != 19 {
		t.Fatalf("one step down left %d", owner.Get())
	}
	shared.SetBounds(1, 20)
	if owner.Set(math.MinInt); shared.Position(21) != 0 {
		t.Fatalf("a number far below the bounds put the thumb on cell %d", shared.Position(21))
	}
}

func TestSliderBoundsAreRefusedWholeWhileItsNumberIsShown(t *testing.T) {
	slider := base.NewSlider(base.SliderConfig{Initial: 8, Maximum: 10})
	mirror := base.NewSlider(base.SliderConfig{Owner: slider.Owner(), Maximum: 10})
	mirror.Element().ReadOnly(func() {
		if failure, _ := configurationFailure(func() { slider.SetBounds(0, 4) }).(error); !errors.Is(failure, scene.ErrBusy) {
			t.Errorf("bounds changed a number that was being read: %v", failure)
		}
	})
	if minimum, maximum := slider.Bounds(); minimum != 0 || maximum != 10 || slider.Value() != 8 {
		t.Fatalf("refused bounds left %d to %d around %d", minimum, maximum, slider.Value())
	}
}

func TestSliderAnswersActionsAndDefaultKeys(t *testing.T) {
	slider := base.NewSlider(base.SliderConfig{Maximum: 10})
	slider.SetStep(2)
	for _, key := range []input.Key{
		{Code: input.Right},
		{Code: input.Up},
	} {
		if !slider.Bindings().Handle(key) {
			t.Fatalf("slider declined %v", key)
		}
	}
	if got := slider.Value(); got != 4 {
		t.Fatalf("two increases left %d, want 4", got)
	}
	if !slider.Do(base.ToMaximum) || slider.Value() != 10 {
		t.Fatalf("ToMaximum left %d", slider.Value())
	}
	if !slider.Bindings().Handle(input.Key{Code: input.Home}) || slider.Value() != 0 {
		t.Fatalf("Home left %d", slider.Value())
	}
	if slider.Bindings().Handle(input.Key{Code: input.Enter}) {
		t.Fatal("slider consumed an unrelated key")
	}
}

type sliderTrack struct {
	control *base.Slider
	rect    image.Rectangle
}

func (s *sliderTrack) Element() scene.Element {
	element := s.control.Element()
	if !element.Alive() {
		element.SetPaint(s.Draw)
	}
	return element
}

func (s *sliderTrack) Draw(frame scene.Frame) {
	s.control.DrawTrack(frame, func(scene.Frame) image.Rectangle { return s.rect })
}

func TestSliderDragsAgainstCommittedTrackGeometry(t *testing.T) {
	scenes := scenetest.For(t)

	slider := base.NewSlider(base.SliderConfig{Maximum: 100})
	root := scenes.Mount(&sliderTrack{control: slider, rect: grid.Area(2, 0, 5, 1)})
	root.Draw(grid.NewSurface(10, 1).View())

	if root.Handle(input.Mouse{Pos: image.Pt(0, 0), Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("slider accepted a press outside its committed track")
	}
	if !root.Handle(input.Mouse{Pos: image.Pt(4, 0), Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("slider declined a press on its track")
	}
	if got := slider.Value(); got != 50 {
		t.Fatalf("middle press chose %d, want 50", got)
	}
	if !root.Handle(input.Mouse{Pos: image.Pt(50, 0), Action: input.MouseDrag, Button: input.ButtonLeft}) || slider.Value() != 100 {
		t.Fatalf("drag past end left %d, want 100", slider.Value())
	}
	if !root.Handle(input.Mouse{Pos: image.Pt(-5, 0), Action: input.MouseUp, Button: input.ButtonLeft}) || slider.Value() != 0 {
		t.Fatalf("release past start left %d, want 0", slider.Value())
	}
	if root.Handle(input.Mouse{Pos: image.Pt(5, 0), Action: input.MouseDrag, Button: input.ButtonLeft}) {
		t.Fatal("slider kept a drag after release")
	}
}

// TestPressingACellPutsTheThumbOnIt: the value a press chooses must map back to
// the pressed cell, or the thumb lands beside the pointer.
func TestPressingACellPutsTheThumbOnIt(t *testing.T) {
	for _, maximum := range []int{3, 7, 10, 100} {
		for _, cells := range []int{2, 4, 5, 11} {
			if maximum < cells-1 {
				continue
			}
			scenes := scenetest.For(t)
			slider := base.NewSlider(base.SliderConfig{Maximum: maximum})
			root := scenes.Mount(&sliderTrack{control: slider, rect: grid.Area(0, 0, cells, 1)})
			root.Draw(grid.NewSurface(cells, 1).View())
			for cell := range cells {
				root.Handle(input.Mouse{Pos: image.Pt(cell, 0), Action: input.MouseDown, Button: input.ButtonLeft})
				root.Handle(input.Mouse{Pos: image.Pt(cell, 0), Action: input.MouseUp, Button: input.ButtonLeft})
				if got := slider.Position(cells); got != cell {
					t.Fatalf("maximum %d over %d cells: pressing cell %d chose %d, drawn at %d", maximum, cells, cell, slider.Value(), got)
				}
			}
		}
	}
}

func TestSliderSemanticsCarryItsMeaning(t *testing.T) {
	scenes := scenetest.For(t)

	slider := base.NewSlider(base.SliderConfig{Initial: 4, Maximum: 10, Label: "speed"})
	scenes.Focus(slider, true)
	observed, err := scenes.Mount(slider).Observe(scene.Query{})
	testcheck.NoError(t, err)
	if len(observed.Nodes) != 1 {
		t.Fatalf("semantic count=%d", len(observed.Nodes))
	}
	node := observed.Nodes[0]
	if node.Role != scene.RoleSlider || node.Name != "speed" || node.Value != "4" || node.State&scene.StateFocused == 0 {
		t.Fatalf("semantic=%+v", node)
	}
}

func TestASliderRefusesASpanItCannotMeasure(t *testing.T) {
	if configurationFailure(func() { base.NewSlider(base.SliderConfig{Minimum: math.MinInt, Maximum: math.MaxInt}) }) == nil {
		t.Fatal("bounds whose span overflows were accepted")
	}
}

func TestAutomationSetsANumberWithinTheBounds(t *testing.T) {
	slider := base.NewSlider(base.SliderConfig{Maximum: 10})
	root := semanticOwner(t, slider.Element())
	result, err := root.Invoke(t.Context(), slider.Element().Target(), scene.ActionSetValue, 7)
	if err != nil || result.State != scene.Applied || result.Value != 7 || slider.Value() != 7 {
		t.Fatalf("set value = %+v, %v; number %d", result, err, slider.Value())
	}
	if _, err = root.Invoke(t.Context(), slider.Element().Target(), scene.ActionSetValue, 11); !errors.Is(err, scene.ErrUnavailable) || slider.Value() != 7 {
		t.Fatalf("a number beyond the bounds = %v; number %d", err, slider.Value())
	}
}

func TestASliderShowsWhyARequestFailedBelowItsTrack(t *testing.T) {
	scenes := scenetest.For(t)
	problem := errors.New("not saved")
	slider := base.NewSlider(base.SliderConfig{Owner: deciding(scene.Unchanged, problem), Maximum: 10})
	root := scenes.Mount(slider)
	root.Draw(grid.NewSurface(11, 1).View())
	root.Handle(regionPress(5, 0))
	root.Handle(regionRelease(5, 0))
	if slider.Value() != 0 || !errors.Is(slider.Error(), problem) {
		t.Fatalf("a refused press left %d and showed %v", slider.Value(), slider.Error())
	}
	gridtest.RequireRows(t, scenes.Paint(11, slider.HeightForWidth(11), slider), []string{"0..........", "not saved.."})
	if root.Handle(regionPress(5, 1)) {
		t.Fatal("the error's row answers as part of the track")
	}
}

// A row of settings can stand for a slider shown elsewhere. The reader acts on that row
// and looks there for what became of it.
func TestARequestToASliderIsAnsweredToWhoMadeIt(t *testing.T) {
	problem := errors.New("not saved")
	slider := base.NewSlider(base.SliderConfig{Owner: deciding(scene.Applied, problem), Maximum: 10, Step: 3})
	state, err := slider.Request(t.Context(), base.Increase)
	if state != scene.Applied || !errors.Is(err, problem) || slider.Value() != 3 || slider.Error() != nil {
		t.Fatalf("request returned %v, %v and left %d with %v below the slider", state, err, slider.Value(), slider.Error())
	}
	if state, err = slider.Request(t.Context(), base.Activate); state != scene.Unchanged || !errors.Is(err, scene.ErrUnavailable) {
		t.Fatalf("an action a slider does not have returned %v, %v", state, err)
	}
}

func TestClippedSliderUsesTheWholeTrackForValues(t *testing.T) {
	scenes := scenetest.For(t)

	slider := base.NewSlider(base.SliderConfig{Maximum: 100})
	root := scenes.Mount(&sliderTrack{control: slider, rect: grid.Area(0, 0, 11, 1)})
	root.Draw(grid.NewSurface(6, 1).View())
	if !root.Handle(input.Mouse{Pos: image.Pt(5, 0), Action: input.MouseDown, Button: input.ButtonLeft}) || slider.Value() != 50 {
		t.Fatalf("value=%d", slider.Value())
	}
	if root.Handle(input.Mouse{Pos: image.Pt(8, 0), Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("clipped part accepted a press")
	}
}

func TestSliderConfigurationWakesObserversWhenItChanges(t *testing.T) {
	for _, change := range []string{"label", "bounds", "step"} {
		t.Run(change, func(t *testing.T) {
			s := base.NewSlider(base.SliderConfig{Minimum: 0, Maximum: 10, Initial: 5})
			root, err := scene.NewRoot(scene.RootConfig{Element: s.Element()})
			testcheck.NoError(t, err)
			defer root.Close()
			set := func() {
				switch change {
				case "label":
					s.SetLabel("gain")
				case "bounds":
					s.SetBounds(0, 20)
				case "step":
					s.SetStep(2)
				}
			}
			wake := root.Changes()
			set()
			select {
			case <-wake:
			default:
				t.Fatal("committed slider configuration did not wake its scene")
			}
			if s.Value() != 5 {
				t.Fatalf("configuration changed the value to %d", s.Value())
			}
			wake = root.Changes()
			set()
			select {
			case <-wake:
				t.Fatal("identical configuration woke the scene")
			default:
			}
		})
	}
}

func TestSliderDragClampsAnExtremeCapturedCoordinate(t *testing.T) {
	scenes := scenetest.For(t)

	slider := base.NewSlider(base.SliderConfig{Maximum: 10})
	scenes.Mount(&sliderTrack{control: slider, rect: image.Rect(2, 0, 8, 1)}).Draw(grid.NewSurface(8, 1).View())
	scenes.Mount(slider).Handle(input.Mouse{Pos: image.Pt(4, 0), Action: input.MouseDown, Button: input.ButtonLeft})
	scenes.Mount(slider).Handle(input.Mouse{Pos: image.Pt(math.MinInt, 0), Action: input.MouseDrag, Button: input.ButtonLeft})
	if slider.Value() != 0 {
		t.Fatalf("drag beyond minimum jumped to %d", slider.Value())
	}
}
