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

// ErrValidationSuperseded reports a check that became obsolete while it ran: a newer one
// started, or the rule or the answer changed.
var ErrValidationSuperseded = errors.New("base: validation superseded")

// Control is something with an answer that a [Field] can label and check, such as an
// [Editor], a [Select] or a control of the application. A [Themed] one gets the field's
// look, and a [Spoken] one can be answered in words.
type Control interface {
	Element() scene.Element
	// Revision changes whenever the answer does. It must be pure.
	Revision() uint64
}

type FieldConfig struct {
	// Label is shown above the control and is its accessible name. If it is empty, the control
	// keeps its own.
	Label   string
	Control Control
	// Check returns what is wrong with the answer. Nil accepts every answer.
	Check func() error
	// Look may be nil, which uses the look of the surrounding [Form] or else the zero [Look].
	Look LookSource
}

// Field shows a control with a label above it and the error of its answer below. Create it
// with [NewField]. A Field must not be copied after first use.
type Field struct {
	_ identity.NoCopy
	dress
	group   *scene.Group
	label   string
	control Control
	check   func() error
	// checked is the last check, finished or not.
	checked *fieldCheck
}

// fieldCheck is the check of one revision of the answer.
type fieldCheck struct {
	done     bool
	revision uint64
	err      error
}

// NewField panics for a nil control and for one that is mounted elsewhere.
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
					_ = f.Validate() // The field shows the problem itself.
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

func (f *Field) describe(semantic scene.Semantic) scene.Semantic {
	if f.label != "" {
		semantic.Name = f.label
	}
	return withFeedback(semantic, f.Error())
}

func (f *Field) Element() scene.Element { return f.element }

func (f *Field) Control() Control { return f.control }

// HeightForWidth includes a row for the label and one for an error. The control gets at
// least one row.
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

// paint gives the error precedence, because there may be room for only one row.
func (f *Field) paint(frame scene.Frame) {
	look := f.Look()
	drawMessage(feedbackFrame(frame, f.Error(), look).View, f.label, look.Label, look.Ellipsis)
}

func (f *Field) Label() string { return f.label }

func (f *Field) SetLabel(value string) { setting.AssignText(f.element, &f.label, value) }

// Validate checks the answer and keeps the error for [Field.Error]. It also runs when the
// focus leaves the control and when a [Form] is submitted. [ErrValidationSuperseded] is
// returned but not kept.
func (f *Field) Validate() error {
	requireMutable(f.element)
	check := &fieldCheck{revision: f.revision()}
	// The earlier result ends here, even if check never returns.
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

// Error returns what the last check found, as long as the answer is still the same.
func (f *Field) Error() error {
	if check := f.found(); check != nil {
		return check.err
	}
	return nil
}

// found returns the last check if it has finished and the answer is still the same.
func (f *Field) found() *fieldCheck {
	if f.checked == nil || !f.checked.done || f.checked.revision != f.revision() {
		return nil
	}
	return f.checked
}

func (f *Field) revision() uint64 { return readProjection(f.element, f.control.Revision) }

// SetCheck replaces the rule and forgets what the old one found. Nil accepts every answer.
// The new rule runs at the next [Field.Validate].
func (f *Field) SetCheck(check func() error) {
	requireMutable(f.element)
	f.check = check
	f.InvalidateValidation()
}

// InvalidateValidation forgets what the last check found, without running it again. Call it
// when something else that Check depends on changes.
func (f *Field) InvalidateValidation() {
	requireMutable(f.element)
	f.checked = nil
	f.element.Invalidate()
}

// Ask returns the question in words. ok is false if the control is not [Spoken].
func (f *Field) Ask() (question string, ok bool) {
	spoken, ok := f.control.(Spoken)
	if !ok {
		return f.label, false
	}
	return spoken.Ask(f.label), true
}

// Reply answers the control in words and checks the answer. An answer that fails the check
// stays. After [ErrReplyUnavailable] or [ErrValidationSuperseded], asking again cannot help.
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
