package base

import (
	"context"
	"image"
	"strconv"
	"strings"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// Slider asks for a whole number within bounds, by key or by a drag along its track. The
// number is kept in a [Value], which something else can set outside the bounds; the thumb
// then stays at the end. Create it with [NewSlider]. A Slider must not be copied after
// first use.
type Slider struct {
	dress
	owner    *Value[int]
	follower *follower
	// own is set if the slider made owner, so that new bounds may also change the number.
	own bool

	minimum, maximum int
	step             int
	label            string

	keys     *Bindings
	pointer  Pointer
	feedback requestFeedback
}

type SliderConfig struct {
	Key string
	// Initial is clamped to the bounds.
	Initial int
	// Owner holds a number that is shared with other code. It excludes Initial.
	Owner *Value[int]
	// Minimum and Maximum are both included and may be equal.
	Minimum, Maximum int
	// Step is the change for one key. Zero means one.
	Step  int
	Label string
	// Look may be nil, which uses the zero [Look].
	Look LookSource
	// Keys may be nil, which uses [DefaultSliderKeys].
	Keys *keymap.Map
}

// NewSlider panics for reversed bounds, for bounds whose difference overflows an int, for a
// negative Step, and for an Owner together with Initial.
func NewSlider(config SliderConfig) *Slider {
	s := &Slider{step: 1, label: strings.Clone(config.Label)}
	s.owner, s.own = ownedValue(config.Owner, config.Initial)
	s.source = config.Look
	s.element = scene.NewElement(scene.ElementConfig{
		Key:          config.Key,
		Focusable:    always,
		FocusChanged: s.focusChanged,
		Measure:      layout.MeasureRows(s.HeightForWidth),
		Paint:        s.Draw,
		Handle:       s.handleEvent,
		Semantics: func() scene.Semantic {
			return withFeedback(scene.Semantic{Role: scene.RoleSlider, Name: s.label, Value: strconv.Itoa(s.Value())}, s.Error())
		},
		Actions: []scene.ActionBinding{s.owner.action(s.admits)},
	})
	s.keys = newBindings(bindingsConfig{element: s.element, keys: config.Keys, defaults: sliderKeys, do: s.Do})
	s.follower = s.owner.followers.add(s.element, nil, s.element.Invalidate)
	s.SetBounds(config.Minimum, config.Maximum)
	if config.Step != 0 {
		s.SetStep(config.Step)
	}
	return s
}

func (s *Slider) Element() scene.Element { return s.element }

// Bindings uses [DefaultSliderKeys] until a map is set.
func (s *Slider) Bindings() *Bindings { return s.keys }

func (s *Slider) Owner() *Value[int] { return s.owner }

func (s *Slider) Value() int { return s.owner.Get() }

func (s *Slider) Revision() uint64 { return s.owner.Revision() }

// Error returns the error of the last request made by key or drag. It is shown below the
// slider until the next one.
func (s *Slider) Error() error { return s.feedback.err }

func (s *Slider) Bounds() (minimum, maximum int) {
	return s.minimum, s.maximum
}

// SetBounds also moves a number of the slider's own into the bounds. It panics for reversed
// bounds and for bounds whose difference overflows an int.
func (s *Slider) SetBounds(minimum, maximum int) {
	requireMutable(s.element)
	if s.own {
		s.owner.followers.requireMutable()
	}
	if maximum < minimum || maximum-minimum < 0 {
		panic("base: slider bounds have an invalid span")
	}
	changed := s.minimum != minimum || s.maximum != maximum
	s.minimum, s.maximum = minimum, maximum
	if s.own && s.owner.Set(s.clamp(s.Value())) {
		return
	}
	if changed {
		s.element.Invalidate()
	}
}

func (s *Slider) admits(value int) bool { return value >= s.minimum && value <= s.maximum }

func (s *Slider) clamp(value int) int { return min(max(value, s.minimum), s.maximum) }

func (s *Slider) Step() int { return s.step }

// SetStep panics for a step below one.
func (s *Slider) SetStep(step int) {
	if step <= 0 {
		panic("base: slider step must be positive")
	}
	setting.Assign(s.element, &s.step, step)
}

// Move asks for the number steps away, stopping at the bounds, and reports whether the
// request was accepted.
func (s *Slider) Move(steps int) bool { return s.ask(s.stepped(steps)) }

func (s *Slider) stepped(steps int) int {
	from := s.clamp(s.Value())
	switch {
	case steps > (s.maximum-from)/s.step:
		return s.maximum
	case steps < -((from - s.minimum) / s.step):
		return s.minimum
	default:
		return from + steps*s.step
	}
}

func (s *Slider) ask(value int) bool {
	return s.feedback.run(s.element, func() (scene.ActionState, error) {
		return s.owner.Request(context.Background(), value)
	})
}

func (s *Slider) Label() string {
	return s.label
}

func (s *Slider) SetLabel(label string) {
	setting.AssignText(s.element, &s.label, label)
}

// Position returns the cell of the thumb on a track with this many cells. A press on a cell
// moves the thumb to it, as long as there is a number for every cell.
func (s *Slider) Position(cells int) int {
	return layout.ScaleNearest(cells-1, s.clamp(s.Value())-s.minimum, s.maximum-s.minimum)
}

func (s *Slider) HeightForWidth(int) int { return 1 + feedbackRows(s.Error()) }

// Draw writes the number and uses the whole width as the track.
func (s *Slider) Draw(frame scene.Frame) {
	s.DrawTrack(frame, func(frame scene.Frame) image.Rectangle {
		text.Of(strconv.Itoa(s.Value()), s.Look().Text).Draw(frame.View, 0, 0)
		return frame.Bounds()
	})
}

// DrawTrack draws the slider with paint, which returns the area of the track. A press there
// asks for the number at its cell, and [Slider.Position] is the cell of the thumb. It
// panics unless the slider is mounted in the scene of frame.
func (s *Slider) DrawTrack(frame scene.Frame, paint func(frame scene.Frame) (track image.Rectangle)) {
	requireProjection(s.element, frame)
	frame = feedbackFrame(frame, s.Error(), s.Look())
	s.pointer.Stage(frame, paint(frame))
}

func (s *Slider) handleEvent(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok {
		return s.keys.Answer(event)
	}
	if !s.pointer.gesture(event, mouse) {
		return scene.EventResult{}
	}
	value, known := event.Read(&s.pointer.presentation, func(shown pointerFrame) int {
		return s.valueAt(mouse.Pos.X, shown.track)
	})
	if known {
		s.ask(value)
	}
	return event.Result(true)
}

// Do runs an action and keeps an error for [Slider.Error]. It returns false for an action
// that the slider does not have and for a request that was refused.
func (s *Slider) Do(action keymap.Action) bool {
	value, ok := s.reached(action)
	return ok && s.ask(value)
}

// Request runs an action and returns the outcome, for a caller that shows it elsewhere. An
// action that the slider does not have returns [scene.ErrUnavailable].
func (s *Slider) Request(ctx context.Context, action keymap.Action) (scene.ActionState, error) {
	value, ok := s.reached(action)
	if !ok {
		return scene.Unchanged, scene.ErrUnavailable
	}
	return s.owner.Request(ctx, value)
}

func (s *Slider) reached(action keymap.Action) (value int, ok bool) {
	switch action {
	case Decrease:
		return s.stepped(-1), true
	case Increase:
		return s.stepped(1), true
	case ToMinimum:
		return s.minimum, true
	case ToMaximum:
		return s.maximum, true
	default:
		return 0, false
	}
}

func (s *Slider) valueAt(x int, track image.Rectangle) int {
	return s.minimum + layout.ScaleNearest(s.maximum-s.minimum, layout.Relative(x, track.Min.X), track.Dx()-1)
}

func (s *Slider) focusChanged(has bool) {
	if !has {
		s.pointer.Left()
		s.keys.reset(nil)
	}
}
