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

// Slider asks for a whole number within bounds, by key or by dragging along a track.
// The number belongs to a [Value]. The bounds limit what the slider asks for, and a
// number of its own when they change. They do not limit [Value.Set], so the thumb can
// rest at an end while the number is beyond it.
//
// Construct it with [NewSlider]. A Slider must not be copied after first use.
type Slider struct {
	dress
	owner    *Value[int]
	follower *follower
	// own says that the slider made its owner, so new bounds also move the number.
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
	// Initial is the number to start from, clamped to the bounds.
	Initial int
	// Owner is where the number lives when it does not belong to this control alone. It
	// excludes Initial.
	Owner *Value[int]
	// Minimum and Maximum are inclusive and may be equal, as they are when unset.
	Minimum, Maximum int
	// Step is the keyboard increment. Zero means one.
	Step  int
	Label string
	// Look is what the slider is drawn with. Nil draws it with the zero [Look].
	Look LookSource
	// Keys maps slider actions. Nil uses [DefaultSliderKeys].
	Keys *keymap.Map
}

// NewSlider panics for reversed bounds or ones whose span int cannot represent, a
// negative Step, or an Owner next to an Initial.
func NewSlider(config SliderConfig) *Slider {
	s := &Slider{step: 1, label: strings.Clone(config.Label)}
	s.owner, s.own = ownedValue(config.Owner, config.Initial)
	s.source = config.Look
	s.element = scene.NewElement(scene.ElementConfig{
		Key: config.Key, Focusable: always, FocusChanged: s.focusChanged,
		Measure: layout.MeasureRows(s.HeightForWidth), Paint: s.Draw, Handle: s.handleEvent,
		Semantics: func() scene.Semantic {
			return withFeedback(scene.Semantic{Role: scene.RoleSlider, Name: s.label, Value: strconv.Itoa(s.Value())}, s.Error())
		}, Actions: []scene.ActionBinding{s.owner.action(s.admits)},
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

// Bindings reads [DefaultSliderKeys] until a map is set.
func (s *Slider) Bindings() *Bindings { return s.keys }

// Owner is where the number lives. Set it there to change it without asking.
func (s *Slider) Owner() *Value[int] { return s.owner }

// Value is the number in force.
func (s *Slider) Value() int { return s.owner.Get() }

// Revision identifies the number in force.
func (s *Slider) Revision() uint64 { return s.owner.Revision() }

// Error is what went wrong with the latest request a key or a drag made. It is shown
// below the slider until the next one.
func (s *Slider) Error() error { return s.feedback.err }

// Bounds returns the inclusive minimum and maximum.
func (s *Slider) Bounds() (minimum, maximum int) {
	return s.minimum, s.maximum
}

// SetBounds changes the inclusive range, and with it a number of the slider's own that
// lies outside.
//
// A reversed range or one whose span cannot be represented by int is a programmer
// error and panics. The latter cannot be mapped onto a finite terminal extent without
// giving the same position two incompatible integer meanings.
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

// Step returns how much one increase or decrease changes the value.
func (s *Slider) Step() int { return s.step }

// SetStep changes the keyboard increment. A non-positive step is a programmer error
// and panics: zero would make an arrow key do nothing and a negative one would make
// it move the value the way the other arrow does, neither of which a slider can
// report to the user as anything but being broken.
func (s *Slider) SetStep(step int) {
	if step <= 0 {
		panic("base: slider step must be positive")
	}
	setting.Assign(s.element, &s.step, step)
}

// Move asks for the number a signed count of steps away, or for the bound on the way
// there. It reports whether the owner took the request.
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

// ask requests a number for a reader, who is shown what went wrong.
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

// Position maps the number in force onto the nearest of cells positions, zero
// through cells-1. A press asks for the number nearest its cell, so the two mappings
// agree: pressing a cell puts the thumb on it whenever the range has a number
// for every cell.
func (s *Slider) Position(cells int) int {
	return layout.ScaleNearest(cells-1, s.clamp(s.Value())-s.minimum, s.maximum-s.minimum)
}

func (s *Slider) HeightForWidth(int) int { return 1 + feedbackRows(s.Error()) }

// Draw writes the number. The whole width is its track.
func (s *Slider) Draw(frame scene.Frame) {
	s.DrawTrack(frame, func(frame scene.Frame) image.Rectangle {
		text.Of(strconv.Itoa(s.Value()), s.Look().Text).Draw(frame.View, 0, 0)
		return frame.Bounds()
	})
}

// DrawTrack paints the slider with a painter of this frame's own, which returns where
// it drew the track. Once the frame commits, a pointer there reaches the number at its
// cell. [Slider.Position] is the cell of the thumb. An error keeps its row below.
// It panics unless the slider is mounted in the frame's scene outside read-only
// projection.
func (s *Slider) DrawTrack(frame scene.Frame, paint func(frame scene.Frame) (track image.Rectangle)) {
	requireProjection(s.element, frame)
	frame = feedbackFrame(frame, s.Error(), s.Look())
	s.pointer.Stage(frame, paint(frame))
}

// handleEvent applies bound keys and a left-button drag to the number.
func (s *Slider) handleEvent(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok {
		return s.keys.Answer(event)
	}
	if !s.pointer.gesture(event, mouse) {
		return scene.EventResult{}
	}
	shown, _ := event.Read(&s.pointer.presentation)
	s.ask(s.valueAt(mouse.Pos.X, shown.track))
	return event.Result(true)
}

// Do runs an action for a reader, who finds what went wrong in [Slider.Error]. It
// reports whether the action was one of the slider's and its owner took the request.
func (s *Slider) Do(action keymap.Action) bool {
	value, ok := s.reached(action)
	return ok && s.ask(value)
}

// Request runs an action and returns its outcome to the caller, for one that acts on
// the slider from somewhere else and shows the outcome there. It returns
// [scene.ErrUnavailable] for an action the slider does not have.
func (s *Slider) Request(ctx context.Context, action keymap.Action) (scene.ActionState, error) {
	value, ok := s.reached(action)
	if !ok {
		return scene.Unchanged, scene.ErrUnavailable
	}
	return s.owner.Request(ctx, value)
}

// reached is the number an action asks for.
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
