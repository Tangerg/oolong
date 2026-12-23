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
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// FormConfig describes a form. If Submit returns [scene.Started], the attempt stays pending
// until [Form.Settle], even with an error.
type FormConfig struct {
	Key, Title string
	Fields     []*Field
	// Keys may be nil, which uses [DefaultFormKeys].
	Keys   *keymap.Map
	Gap    int
	Check  func() error
	Submit func(SubmissionID) (scene.ActionState, error)
	// Cancel asks to cancel an attempt, which still has to be settled. The Cancel key calls
	// it only for a pending attempt and is otherwise left to the surrounding control. It also
	// runs for a pending attempt that was replaced; its error is ignored then.
	Cancel func(SubmissionID) error
	// Look may be nil, which uses the zero [Look]. Fields without a look use that of the form.
	Look LookSource
}

// Form shows fields below one another, checks them together and tracks one attempt to submit
// them. It must not be copied after first use.
type Form struct {
	_ identity.NoCopy
	dress
	title          string
	fields         []*Field
	keys           *Bindings
	gap            int
	check          func() error
	submit         func(SubmissionID) (scene.ActionState, error)
	cancel         func(SubmissionID) error
	group          *scene.Group
	status         scene.Item
	problem        func() error
	cancelFeedback requestFeedback
	attempt        Submission
	submitted      []checkedField
}

// NewForm panics for a negative Gap, for nil or duplicate fields and for fields that are
// mounted elsewhere.
func NewForm(config FormConfig) *Form {
	requireNonNegative("form Gap", config.Gap)
	f := &Form{title: strings.Clone(config.Title), gap: config.Gap, check: config.Check, submit: config.Submit, cancel: config.Cancel}
	f.source = config.Look
	f.status = f.newStatus()
	submit := scene.NewAction(scene.ActionConfig[struct{}, SubmissionID]{ID: scene.ActionSubmit, Label: "Submit", Run: func(context.Context, struct{}) (scene.ActionResult[SubmissionID], error) { return f.Submit() }})
	f.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{f.status},
		// A form without fields takes the focus itself, so that its submit and cancel keys work.
		Element: scene.ElementConfig{Key: config.Key, Measure: layout.MeasureRows(f.HeightForWidth), Shortcut: f.resume, Handle: f.handleEvent, Focusable: func() bool { return len(f.fields) == 0 }, Semantics: func() scene.Semantic {
			state := scene.SemanticState(0)
			if f.attempt.State == SubmissionPending {
				state |= scene.StateBusy
			}
			if f.Error() != nil {
				state |= scene.StateInvalid
			}
			return scene.Semantic{Role: scene.RoleForm, Name: f.title, State: state}
		}, Actions: []scene.ActionBinding{submit.Binding(), f.submissionAction(), f.cancelAction()}},
		Layout: func(space scene.Space, items []scene.Item) []image.Rectangle {
			flow, slots, extra := f.fieldLayout(items)
			rects := flow.Rects(image.Pt(space.X, layout.Remaining(space.Y, extra)), slots)
			return append(rects, grid.Area(0, layout.Remaining(space.Y, extra), space.X, extra))
		},
	})
	f.element = f.group.Element()
	f.keys = newBindings(bindingsConfig{element: f.element, keys: config.Keys, defaults: formKeys, do: f.Do})
	f.Set(config.Fields...)
	return f
}

func (f *Form) newStatus() scene.Item {
	return scene.Item{Element: scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(func(int) int { return feedbackRows(f.Error()) }),
		Paint:   func(frame scene.Frame) { feedbackFrame(frame, f.Error(), f.Look()) },
		Semantics: func() scene.Semantic {
			return scene.Semantic{Role: scene.RoleStatus, Value: errorText(f.Error())}
		},
	})}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (f *Form) Element() scene.Element { return f.element }

// Bindings uses [DefaultFormKeys] until a map is set.
func (f *Form) Bindings() *Bindings { return f.keys }

// Set replaces the fields and gives up the current attempt. For nil or duplicate fields, or
// fields mounted elsewhere, it panics and changes nothing.
func (f *Form) Set(fields ...*Field) {
	requireMutable(f.element)
	fields = slices.Clone(fields)
	items := make([]scene.Item, 0, len(fields)+1)
	for _, field := range fields {
		if field == nil {
			panic("base: nil form field")
		}
		items = append(items, scene.Item{Element: field.Element(), Size: layout.Measured(1, 0)})
	}
	items = append(items, f.status)
	err := f.group.Replace(func(notify func()) {
		f.supersede(func() {
			f.keys.reset(func() {
				f.dressFields(fields)
				f.fields = fields
				f.attempt = Submission{}
				f.submitted = nil
				f.problem = nil
				f.cancelFeedback.settle(nil)
				notify()
			})
		})
	}, scene.GroupItems{Group: f.group, Items: items})
	if err != nil {
		panic(err)
	}
}

// dressFields gives the form's look to fields without one, for as long as they are in it.
func (f *Form) dressFields(next []*Field) {
	for _, field := range f.fields {
		if field.source == f {
			field.source = nil
		}
	}
	for _, field := range next {
		if field.source == nil {
			field.source = f
		}
	}
}

// supersede cancels the replaced attempt once change is complete, even if change panics.
func (f *Form) supersede(change func()) {
	superseded := f.attempt
	defer func() {
		if f.attempt.ID != superseded.ID && superseded.State == SubmissionPending {
			f.revoke(superseded.ID)
		}
	}()
	change()
}

// revoke ignores the error, because the form no longer shows that attempt.
func (f *Form) revoke(id SubmissionID) {
	if f.cancel != nil {
		_ = f.cancel(id)
	}
}

// Add appends fields under the rules of [Form.Set].
func (f *Form) Add(fields ...*Field) *Form {
	f.Set(slices.Concat(f.fields, fields)...)
	return f
}

func (f *Form) Fields() []*Field { return slices.Clone(f.fields) }

// Error returns the problem that the form shows at the moment.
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
	return f.problem()
}

// Focused returns the field that has the focus, or nil.
func (f *Form) Focused() *Field {
	for _, field := range f.fields {
		if field.Element().FocusedWithin() {
			return field
		}
	}
	return nil
}

func (f *Form) HeightForWidth(width int) int {
	flow, slots, extra := f.fieldLayout(f.group.Items())
	return layout.Sum(flow.Wanted(width, slots), extra)
}

// fieldLayout leaves out the last item, the status row, which has no gap before it.
func (f *Form) fieldLayout(items []scene.Item) (layout.Flow, []layout.Slot, int) {
	fields := items[:len(items)-1]
	slots := make([]layout.Slot, len(fields))
	for i, field := range fields {
		slots[i] = layout.Slot{Size: field.Size, Of: field.Element}
	}
	return layout.Flow{Axis: layout.Down, Gap: f.gap}, slots, feedbackRows(f.Error())
}

func (f *Form) resume(event scene.Event) scene.EventResult { return f.keys.resume(event) }

func (f *Form) handleEvent(event scene.Event) scene.EventResult { return f.keys.Answer(event) }

// Do runs [Submit] or [Cancel]. The form shows an error.
func (f *Form) Do(action keymap.Action) bool {
	requireMutable(f.element)
	switch action {
	case Submit:
		_, _ = f.Submit()
		return true
	case Cancel:
		return f.canCancel() && f.cancelFeedback.run(f.element, func() (scene.ActionState, error) {
			return scene.Unchanged, f.Cancel()
		})
	default:
		return false
	}
}

func (f *Form) Title() string { return f.title }

func (f *Form) SetTitle(title string) {
	setting.AssignText(f.element, &f.title, title)
}

func (f *Form) Gap() int { return f.gap }

// SetGap panics for a negative gap.
func (f *Form) SetGap(value int) {
	requireNonNegative("form Gap", value)
	setting.Assign(f.element, &f.gap, value)
}
