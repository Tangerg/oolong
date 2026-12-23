package base_test

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"testing"
	"weak"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// deciding is a value whose owner gives every request the same answer.
func deciding(state scene.ActionState, err error) *base.Value[int] {
	return base.NewValue(base.ValueConfig[int]{Change: func(context.Context, int) (scene.ActionState, error) { return state, err }})
}

func TestARequestTakesTheEffectItsOwnerReports(t *testing.T) {
	problem := errors.New("not saved")
	var settling *base.Value[int]
	settling = base.NewValue(base.ValueConfig[int]{Change: func(context.Context, int) (scene.ActionState, error) {
		settling.Set(7)
		return scene.Applied, nil
	}})
	for _, test := range []struct {
		name  string
		owner *base.Value[int]
		state scene.ActionState
		err   error
		value int
	}{
		{"nobody to ask", base.NewValue(base.ValueConfig[int]{}), scene.Applied, nil, 2},
		{"accepted", deciding(scene.Applied, nil), scene.Applied, nil, 2},
		{"accepted with a problem", deciding(scene.Applied, problem), scene.Applied, problem, 2},
		{"started", deciding(scene.Started, nil), scene.Started, nil, 0},
		{"started with a problem", deciding(scene.Started, problem), scene.Started, problem, 0},
		{"declined", deciding(scene.Unchanged, nil), scene.Unchanged, nil, 0},
		{"refused", deciding(scene.Unchanged, problem), scene.Unchanged, problem, 0},
		{"settled on another value", settling, scene.Applied, nil, 7},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, err := test.owner.Request(t.Context(), 2)
			if state != test.state || !errors.Is(err, test.err) || test.owner.Get() != test.value {
				t.Fatalf("request = %v, %v and left %d in force, want %v, %v and %d", state, err, test.owner.Get(), test.state, test.err, test.value)
			}
		})
	}
}

func TestAStartedRequestCanBeWithdrawnUntilItIsAnswered(t *testing.T) {
	var asked []int
	owner := base.NewValue(base.ValueConfig[int]{Change: func(_ context.Context, value int) (scene.ActionState, error) {
		asked = append(asked, value)
		return scene.Started, nil
	}})
	request := func(values ...int) {
		for _, value := range values {
			_, err := owner.Request(t.Context(), value)
			testcheck.NoError(t, err)
		}
	}
	request(0, 1, 0)
	owner.Set(0)
	request(0)
	if !slices.Equal(asked, []int{1, 0}) || owner.Revision() != 0 {
		t.Fatalf("owner was asked for %v at revision %d, want the request and its withdrawal", asked, owner.Revision())
	}
}

// numberShown are two different controls over one number, with what each made of it.
type numberShown struct {
	slider *base.Slider
	choice *base.Select[int]
}

func showNumber(owner *base.Value[int]) numberShown {
	return numberShown{
		slider: base.NewSlider(base.SliderConfig{Owner: owner, Maximum: 3}),
		choice: base.NewSelect(base.SelectConfig[int]{Owner: owner, Items: numbered("none", "one", "two", "three")}),
	}
}

func (s numberShown) shows(number int) bool {
	chosen, offered := s.choice.Chosen()
	return s.slider.Value() == number && s.slider.Position(4) == number && s.choice.Selected() == number && offered && chosen.Value == number
}

func TestAValueReachesEveryControlBeforeAnyObserver(t *testing.T) {
	owner := base.NewValue(base.ValueConfig[int]{})
	shown := showNumber(owner)
	heard := 0
	observe := func() {
		heard++
		if !shown.shows(owner.Get()) {
			t.Errorf("an observer of %d found the slider at %d and the cursor on row %d", owner.Get(), shown.slider.Value(), shown.choice.Selected())
		}
	}
	shown.choice.Subscribe(observe)
	settled := false
	owner.Subscribe(func() {
		observe()
		// An observer may decide otherwise while the others are still being told.
		if !settled {
			settled = true
			owner.Set(1)
		}
	})
	watch := func(element scene.Element) <-chan struct{} {
		element.SetFocusable(func() bool { observe(); return true })
		return semanticOwner(t, element).Changes()
	}
	slider, choice := watch(shown.slider.Element()), watch(shown.choice.Element())
	heard = 0
	if !owner.Set(3) || !shown.shows(1) || owner.Revision() != 2 {
		t.Fatalf("value %d at revision %d, want the observer's answer", owner.Get(), owner.Revision())
	}
	for _, changed := range []<-chan struct{}{slider, choice} {
		select {
		case <-changed:
		default:
			t.Fatal("a control that shows the value did not wake its scene")
		}
	}
	if heard == 0 {
		t.Fatal("nobody observed the change")
	}
}

func TestAnInterruptedObserverKeepsAChangeFromNobodyElse(t *testing.T) {
	owner := base.NewValue(base.ValueConfig[int]{})
	controls := []*base.Select[int]{showNumber(owner).choice, showNumber(owner).choice}
	heard := 0
	observe := func() { heard++; panic("interrupted observer") }
	for _, control := range controls {
		control.Subscribe(observe)
	}
	owner.Subscribe(observe)
	if got := configurationFailure(func() { owner.Set(1) }); got != "interrupted observer" {
		t.Fatalf("the change ended with %v", got)
	}
	if want := len(controls) + 1; heard != want {
		t.Fatalf("%d observers heard of the change, want %d", heard, want)
	}
}

func TestAValueTellsASubscriberOnlyOfChanges(t *testing.T) {
	owner := base.NewValue(base.ValueConfig[int]{Initial: 1})
	heard := 0
	stop := owner.Subscribe(func() { heard++ })
	if owner.Set(1) || heard != 0 || owner.Revision() != 0 {
		t.Fatal("confirming the value in force was published as a change")
	}
	owner.Set(2)
	stop()
	stop()
	owner.Set(3)
	if heard != 1 {
		t.Fatalf("subscriber heard %d changes, want the one made while it listened", heard)
	}
	if configurationFailure(func() { owner.Subscribe(nil) }) == nil {
		t.Fatal("a nil subscriber was accepted")
	}
}

// A control that is not on screen must not get around one that is being drawn.
func TestAValueCannotChangeWhileAnyOfItsControlsIsDrawn(t *testing.T) {
	asked := 0
	owner := base.NewValue(base.ValueConfig[int]{Change: func(context.Context, int) (scene.ActionState, error) {
		asked++
		return scene.Applied, nil
	}})
	shown := showNumber(owner)
	changes := map[string]func(){
		"set":             func() { owner.Set(1) },
		"request":         func() { _, _ = owner.Request(context.Background(), 1) },
		"another control": func() { shown.slider.Do(base.Increase) },
	}
	drawn := 0
	shown.choice.Element().SetPaint(func(scene.Frame) {
		for name, change := range changes {
			drawn++
			if failure, _ := configurationFailure(change).(error); !errors.Is(failure, scene.ErrBusy) {
				t.Errorf("%s during a frame ended with %v", name, failure)
			}
		}
	})
	scenetest.For(t).Mount(shown.choice).Draw(grid.NewSurface(8, 4).View())
	if drawn != len(changes) || asked != 0 || owner.Get() != 0 || shown.slider.Error() != nil {
		t.Fatalf("a refused change asked the owner %d times and left %d in force", asked, owner.Get())
	}
}

func TestAValueKeepsNoneOfItsControls(t *testing.T) {
	owner := base.NewValue(base.ValueConfig[bool]{})
	control := weak.Make(base.NewSelect(base.SelectConfig[bool]{Owner: owner, Items: base.YesNo("yes", "no")}))
	runtime.GC()
	if control.Value() != nil {
		t.Fatal("a value kept a control nobody else refers to")
	}
	if !owner.Set(true) {
		t.Fatal("a value stopped changing with its last control")
	}
}

func TestAProgramsRequestLeavesWhatAReaderWasTold(t *testing.T) {
	refused := errors.New("refused")
	state, problem := scene.Unchanged, refused
	owner := base.NewValue(base.ValueConfig[int]{Change: func(context.Context, int) (scene.ActionState, error) { return state, problem }})
	field := showNumber(owner).choice
	root := semanticOwner(t, field.Element())
	field.Choose(1)
	state, problem = scene.Applied, errors.New("applied with a problem")
	if _, err := owner.Request(t.Context(), 1); !errors.Is(err, problem) || !errors.Is(field.Error(), refused) {
		t.Fatalf("request returned %v and the control shows %v", err, field.Error())
	}
	result, err := root.Invoke(t.Context(), field.Element().Target(), scene.ActionSetValue, 2)
	if result.State != scene.Applied || result.Value != 2 || !errors.Is(err, problem) || !errors.Is(field.Error(), refused) {
		t.Fatalf("automation got %+v, %v and the control shows %v", result, err, field.Error())
	}
}

func TestAControlHasOneSourceForItsValue(t *testing.T) {
	owner := base.NewValue(base.ValueConfig[int]{})
	for name, construct := range map[string]func(){
		"select": func() { base.NewSelect(base.SelectConfig[int]{Owner: owner, Initial: 1}) },
		"slider": func() { base.NewSlider(base.SliderConfig{Owner: owner, Initial: 1}) },
	} {
		if configurationFailure(construct) == nil {
			t.Errorf("a %s took both an owner and an initial value", name)
		}
	}
}
