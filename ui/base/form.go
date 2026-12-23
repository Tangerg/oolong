package base

import (
	"context"
	"image"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// FormConfig keeps Submit's accepted effects independent of an accompanying error. Started
// keeps the attempt pending until Settle, even when a later admission step failed.
type FormConfig struct {
	Key, Title string
	Fields     []Field
	// Keys of nil uses [DefaultFormKeys].
	Keys   *keymap.Map
	Gap    int
	Check  func() error
	Submit func(SubmissionID) (scene.ActionState, error)
	// Cancel requests cancellation by attempt ID. The Cancel key only requests it for the
	// current pending attempt, which its owner still settles with Settle. Otherwise the key
	// is left to the enclosing handler. A replacement also requests cancellation for its
	// predecessor if Submit accepted work, including when acceptance is reported after the
	// replacement. The superseded attempt can no longer settle or report cancellation errors.
	Cancel func(SubmissionID) error
	// FieldLook supplies the current appearance for a ThemedField during paint.
	// Other fields always use their own element painter.
	FieldLook func() Look
}

// Form owns validation and attempt settlement. Scene owns its mounted fields,
// keyboard target and pointer route; a form stores no parallel focus ring.
// Form must not be copied after first use; its collaborators share one live identity.
type Form struct {
	_              identity.NoCopy
	title          string
	fields         []Field
	keys           *Bindings
	gap            int
	check          func() error
	submit         func(SubmissionID) (scene.ActionState, error)
	cancel         func(SubmissionID) error
	fieldLook      func() Look
	group          *scene.Group
	status         scene.Item
	problem        func() error
	cancelFeedback requestFeedback
	attempt        Submission
	submitted      []fieldVersion
}

// NewForm panics for negative Gap, nil or duplicate fields, or fields already
// owned by an incompatible scene relation.
func NewForm(config FormConfig) *Form {
	requireNonNegative("form Gap", config.Gap)
	f := &Form{title: strings.Clone(config.Title), gap: config.Gap, check: config.Check, submit: config.Submit, cancel: config.Cancel, fieldLook: config.FieldLook}
	f.status = f.newStatus()
	submit := scene.NewAction(scene.ActionConfig[struct{}, SubmissionID]{ID: scene.ActionSubmit, Label: "Submit", Run: func(context.Context, struct{}) (scene.ActionResult[SubmissionID], error) { return f.Submit() }})
	f.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{f.status},
		// A form without fields is still answered, by its submit and cancel keys, so
		// it takes the keyboard itself rather than leave them nowhere to go.
		Element: scene.ElementConfig{Key: config.Key, Measure: layout.MeasureRows(f.HeightForWidth), Handle: f.handleEvent, Focusable: func() bool { return len(f.fields) == 0 }, Semantics: func() scene.Semantic {
			state := scene.SemanticState(0)
			if f.attempt.State == SubmissionPending {
				state |= scene.StateBusy
			}
			if f.Error() != nil {
				state |= scene.StateInvalid
			}
			return scene.Semantic{Role: scene.RoleForm, Name: f.title, State: state}
		}, Actions: []scene.ActionBinding{submit.Binding(), f.submissionAction(), f.cancelAction()}},
		Layout: func(space image.Point, items []scene.Item) []image.Rectangle {
			flow, slots, extra := f.fieldLayout(items)
			rects := flow.Rects(image.Pt(space.X, layout.Remaining(space.Y, extra)), slots)
			return append(rects, grid.Area(0, layout.Remaining(space.Y, extra), space.X, extra))
		},
	})
	f.keys = newBindings(bindingsConfig{element: f.group.Element(), keys: config.Keys, defaults: formKeys, do: f.Do})
	f.Set(config.Fields...)
	return f
}

// newStatus is the row below the fields that reports the form's current problem.
func (f *Form) newStatus() scene.Item {
	problem := func() string {
		if err := f.Error(); err != nil {
			return err.Error()
		}
		return ""
	}
	return scene.Item{Element: scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) {
			width, _ := frame.Size()
			text.Of(problem(), grid.Style{}).Truncate(width, "").Draw(frame.View, 0, 0)
		},
		Semantics: func() scene.Semantic { return scene.Semantic{Role: scene.RoleStatus, Value: problem()} },
	})}
}

func (f *Form) Element() scene.Element { return f.group.Element() }

// Bindings reads [DefaultFormKeys] until a map is set.
func (f *Form) Bindings() *Bindings { return f.keys }

// Set preflights the entire field relation before replacing it. Input begun for
// the previous questions cannot submit their replacements. It panics for nil or
// duplicate fields, an invalid attachment relation, or mutation during presentation or observation.
func (f *Form) Set(fields ...Field) {
	requireMutable(f.group.Element())
	fields = slices.Clone(fields)
	items := make([]scene.Item, 0, len(fields)+1)
	f.group.Element().ReadOnly(func() {
		for _, field := range fields {
			if identity.IsNil(field) {
				panic("base: nil form field")
			}
			item := scene.Item{Element: field.Element(), Size: layout.Measured(1, 0)}
			if themed, ok := field.(ThemedField); ok && f.fieldLook != nil {
				item.Paint = func(frame scene.Frame) { themed.DrawWith(frame, f.fieldLook()) }
			}
			items = append(items, item)
		}
	})
	items = append(items, f.status)
	err := f.group.Replace(func(notify func()) {
		f.supersede(func() {
			f.keys.reset(func() {
				f.fields = fields
				f.attempt = Submission{}
				f.submitted = nil
				f.problem = nil
				f.cancelFeedback.clear()
				notify()
			})
		})
	}, scene.GroupItems{Group: f.group, Items: items})
	if err != nil {
		panic(err)
	}
}

// Once replacement revokes an attempt, publication and resolver cleanup cannot
// revoke the obligation to notify its work. Cancellation still sees the complete
// replacement and runs after the matcher has released the old input sequence.
func (f *Form) supersede(change func()) {
	superseded := f.attempt
	defer func() {
		if f.attempt.ID != superseded.ID && superseded.State == SubmissionPending {
			f.revoke(superseded.ID)
		}
	}()
	change()
}

// A superseded attempt has no feedback to report the cancellation error into.
func (f *Form) revoke(id SubmissionID) {
	if f.cancel != nil {
		_ = f.cancel(id)
	}
}

// Add appends fields using the same validation and ownership rules as Set.
func (f *Form) Add(fields ...Field) *Form {
	f.Set(slices.Concat(f.fields, fields)...)
	return f
}

// Fields returns a detached ordered slice of the current fields.
func (f *Form) Fields() []Field { return slices.Clone(f.fields) }

// Error is the current field, form or submission problem exposed by the form.
func (f *Form) Error() error {
	if f.attempt.Err != nil {
		return f.attempt.Err
	}
	if f.cancelFeedback.err != nil {
		return f.cancelFeedback.err
	}
	if f.problem == nil {
		return nil
	}
	return readProjection(f.group.Element(), f.problem)
}

func (f *Form) Focused() Field {
	for i, field := range f.fields {
		item, _ := f.group.At(i)
		if item.Element.FocusedWithin() {
			return field
		}
	}
	return nil
}

func (f *Form) HeightForWidth(width int) int {
	flow, slots, extra := f.fieldLayout(f.group.Items())
	return layout.Sum(flow.Wanted(width, slots), extra)
}

// The status is the final child and occupies its own row without an inter-field gap.
func (f *Form) fieldLayout(items []scene.Item) (layout.Flow, []layout.Slot, int) {
	fields := items[:len(items)-1]
	slots := make([]layout.Slot, len(fields))
	for i, field := range fields {
		slots[i] = layout.Slot{Size: field.Size, Of: field.Element}
	}
	extra := 0
	if f.Error() != nil {
		extra = 1
	}
	return layout.Flow{Axis: layout.Down, Gap: f.gap}, slots, extra
}

func (f *Form) handleEvent(event scene.Event) scene.EventResult { return f.keys.answer(event) }

// Do executes a named submit or cancel request through the same attempt owner.
func (f *Form) Do(action keymap.Action) bool {
	requireMutable(f.Element())
	switch action {
	case Submit:
		_, _ = f.Submit()
	case Cancel:
		if !f.canCancel() {
			return false
		}
		id := f.attempt.ID
		turn := f.cancelFeedback.begin()
		err := f.Cancel()
		if f.attempt.ID == id && f.attempt.State == SubmissionPending && f.cancelFeedback.finish(turn, err) {
			f.Element().Invalidate()
		}
	default:
		return false
	}
	return true
}

func (f *Form) Title() string { return f.title }

// SetTitle changes the semantic name and invalidates the same form identity.
// It panics if the scene is being presented or observed.
func (f *Form) SetTitle(title string) {
	setting.AssignText(f.Element(), &f.title, title)
}

func (f *Form) Gap() int { return f.gap }

// SetGap panics for a negative gap before changing layout or publishing a revision.
func (f *Form) SetGap(value int) {
	requireNonNegative("form Gap", value)
	setting.Assign(f.Element(), &f.gap, value)
}
