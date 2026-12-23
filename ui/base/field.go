package base

import (
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// ErrValidationSuperseded reports a check whose callback started a newer one, changed
// the rule, or replaced the answer being checked. The interrupted check can neither
// publish what it found nor report success.
var ErrValidationSuperseded = errors.New("base: validation superseded")

// Control is anything with an answer that a [Field] can put a label on and check: an
// [Editor], a [Slider], a [Select], a [MultiSelect], a [List] or [Tree] whose answer is
// the item under its cursor, or a control of the application's own. One that is
// [Themed] is drawn with the field's look, and one that is [Spoken] can be answered in
// words.
type Control interface {
	// Element presents the control. A field mounts it once and keeps it.
	Element() scene.Element
	// Revision identifies the whole answer. It changes with every change of the answer,
	// and may change where the control cannot tell. Reading it must be pure.
	Revision() uint64
}

// FieldConfig puts one control under a label and a rule.
type FieldConfig struct {
	// Label is what the field asks for. It has its own row above the control, and is
	// the control's name to assistive clients. Empty leaves both to the control.
	Label   string
	Control Control
	// Check reads the answer from its control and returns what is wrong with it. Nil
	// accepts every answer.
	Check func() error
	// Look is what the field is drawn with. Nil draws it with that of the [Form] it is
	// in, or else with the zero [Look].
	Look LookSource
}

// Field puts a label above a control and what is wrong with its answer below it. The
// answer stays the control's, and so does everything a reader does to it.
//
// Construct it with [NewField]. A Field must not be copied after first use.
type Field struct {
	_ identity.NoCopy
	dress
	group   *scene.Group
	label   string
	control Control
	check   func() error
	// checked is the latest check, whether or not it has finished.
	checked *fieldCheck
}

// fieldCheck is one check of an answer. What it found counts for as long as it is its
// field's latest and the answer is the one it was about.
type fieldCheck struct {
	done     bool
	revision uint64
	err      error
}

// NewField panics for a nil control, or one that another composition holds.
func NewField(config FieldConfig) *Field {
	if identity.IsNil(config.Control) {
		panic("base: a field requires a control")
	}
	f := &Field{label: strings.Clone(config.Label), control: config.Control, check: config.Check}
	f.source = config.Look
	f.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: config.Control.Element(), Describe: f.describe}},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			label := f.labelRows()
			return []image.Rectangle{grid.Area(0, label, space.X, layout.Remaining(space.Y, label, feedbackRows(f.Error())))}
		},
		Element: scene.ElementConfig{
			Measure: layout.MeasureRows(f.HeightForWidth), Paint: f.paint,
			FocusChanged: func(within bool) {
				if !within {
					_ = f.Validate()
				}
			},
		},
	})
	f.element = f.group.Element()
	if themed, ok := config.Control.(Themed); ok && themed.LookSource() == nil {
		themed.SetLook(f)
	}
	return f
}

// describe names the control by the label beside it and reports what the check found.
func (f *Field) describe(semantic scene.Semantic) scene.Semantic {
	if f.label != "" {
		semantic.Name = f.label
	}
	return withFeedback(semantic, f.Error())
}

func (f *Field) Element() scene.Element { return f.element }

// Control is the control whose answer the field checks.
func (f *Field) Control() Control { return f.control }

// HeightForWidth is the control's own height and a row each for a label and an error.
// A control that measures nothing still gets a row.
func (f *Field) HeightForWidth(width int) int {
	control, _ := f.group.At(0)
	return layout.Sum(f.labelRows(), max(control.Element.Measure(layout.Down, width), 1), feedbackRows(f.Error()))
}

func (f *Field) labelRows() int {
	if f.label == "" {
		return 0
	}
	return 1
}

// paint writes the rows around the control, which draws itself. What is wrong comes
// before the label where there is room for only one of them.
func (f *Field) paint(frame scene.Frame) {
	look := f.Look()
	drawMessage(feedbackFrame(frame, f.Error(), look).View, f.label, look.Label, look.Ellipsis)
}

func (f *Field) Label() string { return f.label }

func (f *Field) SetLabel(value string) { setting.AssignText(f.element, &f.label, value) }

// Validate checks the answer, remembers what was wrong with it and returns that. It
// runs when focus leaves the control and again when a [Form] is submitted. It returns
// [ErrValidationSuperseded], and remembers nothing, when the check makes itself
// obsolete.
func (f *Field) Validate() error {
	requireMutable(f.element)
	check := &fieldCheck{revision: f.revision()}
	// What an earlier check found ends here, even if this one never returns.
	f.checked = check
	f.element.Invalidate()
	var err error
	if f.check != nil {
		err = f.check()
	}
	if f.checked != check || f.revision() != check.revision || errors.Is(err, ErrValidationSuperseded) {
		return ErrValidationSuperseded
	}
	check.done, check.err = true, err
	f.element.Invalidate()
	return err
}

// Error is what the last check found wrong with the answer the control still has.
func (f *Field) Error() error {
	if check := f.found(); check != nil {
		return check.err
	}
	return nil
}

// found is the latest check once it has finished, and nil after the answer changes.
func (f *Field) found() *fieldCheck {
	if f.checked == nil || !f.checked.done || f.checked.revision != f.revision() {
		return nil
	}
	return f.checked
}

func (f *Field) revision() uint64 { return readProjection(f.element, f.control.Revision) }

// SetCheck replaces the rule, and with it whatever an earlier one found, even when it
// is the same callback again. Nil removes it. Nothing is checked before the next
// Validate.
func (f *Field) SetCheck(check func() error) {
	requireMutable(f.element)
	f.check = check
	f.InvalidateValidation()
}

// InvalidateValidation revokes what the last check found when something else it depends
// on changes. Whoever owns that calls it before publishing the change. It does not run
// the check.
func (f *Field) InvalidateValidation() {
	requireMutable(f.element)
	f.checked = nil
	f.element.Invalidate()
}

// Ask puts the field in words, with what may be answered, and reports whether its
// control is [Spoken].
func (f *Field) Ask() (question string, ok bool) {
	spoken, ok := f.control.(Spoken)
	if !ok {
		return f.label, false
	}
	return spoken.Ask(f.label), true
}

// Reply gives the control an answer in words and checks it. An error alone does not
// mean that nothing changed: an answer that fails its check stays, for the reader to
// correct. [ErrReplyUnavailable] and [ErrValidationSuperseded] say that asking again
// cannot help.
func (f *Field) Reply(said string) error {
	spoken, ok := f.control.(Spoken)
	if !ok {
		return fmt.Errorf("%w: %q cannot be answered in words", ErrReplyUnavailable, f.label)
	}
	if err := spoken.Reply(said); err != nil {
		return err
	}
	return f.Validate()
}
