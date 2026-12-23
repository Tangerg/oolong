package base

import (
	"errors"
	"image"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

// ErrValidationSuperseded reports a Validate or Reply whose callback started a
// newer validation, changed its rule, or replaced the answer being checked.
// The interrupted call cannot publish or report success.
var ErrValidationSuperseded = errors.New("base: validation superseded")

// ErrInvalidValue reports an answer outside the field's available values.
var ErrInvalidValue = errors.New("base: invalid field value")

// Field supplies its answer and the scene element that presents it to a [Form].
// Implement [ThemedField] to draw with the containing form's look.
type Field interface {
	// Form reads the element before installing the field; the method must not
	// mutate its containing form. Focus and validation
	// use that attachment until the next field replacement.
	Element() scene.Element

	Label() string
	// Validate checks what has been entered, remembers what was wrong with it, and
	// reports that. It is called when the field loses the keyboard and again when the
	// form is submitted. Built-in fields return ErrValidationSuperseded if a callback
	// starts a newer Validate or Reply, invalidates the rule, or replaces the checked
	// answer. An obsolete check cannot publish Error.
	Validate() error
	// Validation returns a read-only receipt for the last completed answer check, or
	// nil when none is current. The receipt reports false when another Validate or
	// Reply has begun, its rule was invalidated, or the checked answer is no longer
	// current. Reading it must be pure; it cannot validate again or advance the
	// answer. Form retains it across later callbacks.
	Validation() func() bool
	Error() error
	// Revision identifies the complete answer snapshot. Owners may advance it
	// conservatively when replacing opaque values whose equality cannot be proved.
	Revision() uint64
}

// ThemedField optionally receives a Form look for one frame. Built-in and external
// fields use the same capability; the look must not replace stored configuration.
type ThemedField interface {
	DrawWith(frame scene.Frame, look Look)
}

// field is what every field in this package has in common: whether it has the
// keyboard, what was wrong with the answer, and the committed geometry used by
// pointer input. Appearance is deliberately absent; a Form passes it as a projection
// argument while drawing.
type field struct {
	element scene.Element
	checked fieldCheck
	// focused is scene's last focus notification and focusTurn its identity; nil
	// means none has arrived. They are recorded before answer or resolver callbacks,
	// which can neither refuse the notification nor revoke its lifetime.
	focused   bool
	focusTurn *byte
	// presentation is the label offset and visible answer area from the complete root
	// frame. Field drawing stages it; pointer handling never observes a partial tree.
	presentation scene.Snapshot[fieldPresentation]
}

// Error describes the current answer, not a replacement for the one that failed validation.
func (f *field) Error() error {
	c := f.checked
	if c.err == nil || !c.current() {
		return nil
	}
	return c.err
}

// Validation returns a receipt whose validity belongs to this field's checked answer.
func (f *field) Validation() func() bool {
	checked := f.checked
	if !checked.validated || !checked.current() {
		return nil
	}
	turn := checked.turn
	return func() bool { return f.checked.turn == turn && f.checked.current() }
}

type fieldCheck struct {
	validated bool
	err       error
	current   func() bool
	turn      *byte
}

func (f *field) invalidateValidation() {
	f.checked = fieldCheck{}
}

// InvalidateValidation revokes results when a check's domain dependencies change
// without replacing the callback or answer. The dependency owner must call it
// before publishing that change; it does not run a check or advance Revision.
func (f *field) InvalidateValidation() {
	requireMutable(f.element)
	f.invalidateValidation()
	f.element.Invalidate()
}

func (f *field) feedbackError(operation error) error { return errors.Join(f.Error(), operation) }

func (f *field) rows(label string, operation error) int {
	extra := 0
	if label != "" {
		extra++
	}
	return extra + feedbackRows(f.feedbackError(operation))
}

func (f *field) frame(v scene.Frame, label string, look Look, operation error) scene.Frame {
	requireProjection(f.element, v)
	w, h := v.Size()
	if w <= 0 || h <= 0 {
		f.presentation.Stage(v, fieldPresentation{})
		return v.Sub(grid.Area(0, 0, 0, 0))
	}
	top := 0
	if label != "" {
		text.Of(label, look.Label).Truncate(w, look.Ellipsis).Draw(v.View, 0, 0)
		top = 1
	}
	inner := feedbackFrame(v.Sub(grid.Area(0, top, w, max(h-top, 0))), f.feedbackError(operation), look)
	f.presentation.Stage(v, fieldPresentation{top: top, visible: inner.Visible()})
	return inner
}

// local translates the event's pointer report into the answer's coordinates: the label
// occupies a row of its own above the answer.
func (f *field) local(event scene.Event, mouse input.Mouse) input.Mouse {
	shown, _ := event.Read(&f.presentation)
	mouse.Pos.Y -= shown.top
	return mouse
}

type fieldPresentation struct {
	top     int
	visible image.Rectangle
}

func (f *field) validate(prepare func() error, revision func() uint64, check func() error) error {
	requireMutable(f.element)
	turn := new(byte)
	f.checked = fieldCheck{turn: turn}
	// Revocation is observable even when a callback aborts or another request
	// makes the rest of this validation obsolete.
	f.element.Invalidate()
	var err error
	if prepare != nil {
		err = prepare()
	}
	if turn != f.checked.turn || errors.Is(err, ErrValidationSuperseded) {
		return ErrValidationSuperseded
	}
	if errors.Is(err, ErrReplyUnavailable) {
		return err
	}
	version := revision()
	checked := fieldCheck{
		err: err, validated: err == nil, turn: turn,
		current: func() bool { return revision() == version },
	}
	if checked.validated {
		checked.err = check()
	}
	if turn != f.checked.turn || errors.Is(checked.err, ErrValidationSuperseded) || !checked.current() {
		return ErrValidationSuperseded
	}
	f.checked = checked
	f.element.Invalidate()
	return checked.err
}

// focus validates the answer when the field loses the keyboard. A nested
// notification from a callback supersedes that validation. An implicit standalone
// initial focus is not a notification, so it never requires blur validation.
func (f *field) focus(has bool, forward func(bool), validate func() error) {
	leaving := false
	if f.focusTurn == nil || f.focused != has {
		leaving = f.focusTurn != nil && f.focused && !has
		f.focused, f.focusTurn = has, new(byte)
	}
	turn := f.focusTurn
	if forward != nil {
		forward(has)
	}
	if leaving && turn == f.focusTurn {
		_ = validate()
	}
}
