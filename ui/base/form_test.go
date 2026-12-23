package base_test

import (
	"errors"
	"image"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// bare is a look with the marks a choice needs and no colour, which is what a test can
// read off a surface.
func bare() base.Look { return base.Look{Taken: "x", Free: "-"} }

func typeInto(control interface{ Bindings() *base.Bindings }, s string) {
	for _, r := range s {
		control.Bindings().Handle(input.Key{Code: input.Character, Rune: r})
	}
}

func TestReplacingFormFieldsTransfersKeyboardOwnership(t *testing.T) {
	scenes := scenetest.For(t)

	old, next := newObservedControl(), newObservedControl()
	before, after := fieldOf(old), fieldOf(next)
	fields := []*base.Field{before}
	form := base.NewForm(base.FormConfig{Fields: fields})
	root := scenes.Mount(form)
	fields[0] = after

	if got := form.Fields()[0]; got != before {
		t.Fatal("form retained the caller's field slice")
	}
	form.Set(after)
	root.FlushNotifications()
	if old.focused || !next.focused {
		t.Fatalf("focus after Set: old=%v next=%v", old.focused, next.focused)
	}
	root.Handle(input.FocusIn{})
	if old.handled != 0 || next.handled != 1 {
		t.Fatalf("event deliveries after Set: old=%d next=%d", old.handled, next.handled)
	}

	snapshot := form.Fields()
	snapshot[0] = before
	if got := form.Fields()[0]; got != after {
		t.Fatal("Fields exposed the form's owned collection")
	}
}

// A form that asks only whether to go ahead has no fields; its submit and cancel
// keys must still reach it.
func TestAFormWithoutFieldsTakesItsOwnKeys(t *testing.T) {
	scenes := scenetest.For(t)

	submitted := 0
	form := base.NewForm(base.FormConfig{Title: "Retry the request?", Keys: base.DefaultFormKeys(), Submit: func(base.SubmissionID) (scene.ActionState, error) {
		submitted++
		return scene.Applied, nil
	}})
	dialog := base.NewDialog(base.DialogConfig{Initial: true, Content: form.Element()})
	root := scenes.Mount(dialog.Element())
	root.Draw(grid.NewSurface(12, 3).View())
	if !form.Element().Focused() {
		t.Fatal("a form without fields left its keys nowhere to go")
	}
	root.Handle(input.Key{Code: input.Enter})
	if submitted != 1 {
		t.Fatalf("submit key reached the form %d times", submitted)
	}
	form.Set(questionField())
	root.FlushNotifications()
	if form.Element().Focused() {
		t.Fatal("a form with a field kept focus from it")
	}
}

func TestAFormWalksItsFieldsAndSubmitsWhenEverythingChecksOut(t *testing.T) {
	scenes := scenetest.For(t)

	missing := errors.New("required")
	nameField, name := lineField("Name", "", required(missing))
	model := base.NewSelect(base.SelectConfig[string]{Items: base.Options("fast", "good")})
	modelField := base.NewField(base.FieldConfig{Label: "Model", Control: model})
	done := 0
	form := base.NewForm(base.FormConfig{Fields: []*base.Field{nameField, modelField}, Submit: func(base.SubmissionID) (scene.ActionState, error) {
		done++
		return scene.Applied, nil
	}})
	scenes.Mount(form).Draw(grid.NewSurface(20, 8).View())

	if scenes.Mount(form).Handle(input.Key{Code: input.Enter}); done != 0 {
		t.Fatal("an empty form was submitted")
	}
	if !errors.Is(nameField.Error(), missing) {
		t.Fatalf("the field that is not filled in says %v", nameField.Error())
	}

	typeInto(name, "ada")
	scenes.Mount(form).Handle(input.Key{Code: input.Enter})
	if done != 1 {
		t.Fatalf("submitted %d times, want one", done)
	}
	if name.Text() != "ada" || model.Value() != "fast" {
		t.Fatalf("collected %q and %q", name.Text(), model.Value())
	}

	scenes.Mount(form).Handle(input.Key{Code: input.Tab})
	if form.Focused() != modelField {
		t.Fatal("tab did not move to the next field")
	}
}

func TestAFormChecksEveryAnswerAndNotJustTheFirstOneThatFails(t *testing.T) {
	first, second := errors.New("first is required"), errors.New("second is required")
	one, _ := lineField("One", "", required(first))
	two, _ := lineField("Two", "", required(second))
	form := base.NewForm(base.FormConfig{Fields: []*base.Field{one, two}})
	if _, err := form.Submit(); !errors.Is(err, first) {
		t.Fatalf("an empty form was submitted with %v", err)
	}
	if !errors.Is(one.Error(), first) || !errors.Is(two.Error(), second) {
		t.Fatal("only some of the fields were checked")
	}
}

func TestAFormChecksTheAnswersTogetherOnlyOnceEachIsGood(t *testing.T) {
	missing, clash := errors.New("required"), errors.New("those two cannot both be so")
	field, editor := lineField("One", "", required(missing))
	together := 0
	form := base.NewForm(base.FormConfig{Fields: []*base.Field{field}, Check: func() error { together++; return clash }})
	if _, err := form.Submit(); !errors.Is(err, missing) || together != 0 {
		t.Fatalf("an answer that is wrong by itself was checked with the others: %v", err)
	}
	editor.SetText("ada")
	if _, err := form.Submit(); !errors.Is(err, clash) || !errors.Is(form.Error(), clash) {
		t.Fatalf("submitted with %v while the form says %v", err, form.Error())
	}
	if editor.SetText("bob"); form.Error() != nil {
		t.Fatalf("other answers still have the problem of the ones before: %v", form.Error())
	}
}

func TestAChoiceInAFormIsPressedWhereItIsDrawn(t *testing.T) {
	scenes := scenetest.For(t)

	// A list could be walked with the arrow keys and not pointed at. The label is a row
	// of the field and not part of what it holds, so a press under it means a row lower
	// than the position says — the same translation a container does for its children.
	model := base.NewSelect(base.SelectConfig[string]{Items: base.Options("fast", "good", "cheap")})
	form := base.NewForm(base.FormConfig{Look: bare(), Fields: []*base.Field{
		base.NewField(base.FieldConfig{Label: "Model", Control: model}),
	}})
	root := scenes.Mount(form)
	root.Draw(grid.NewSurface(12, 4).View())
	root.Handle(regionPress(2, 3))
	if model.Value() != "cheap" {
		t.Fatalf("pressing the third row chose %q", model.Value())
	}
	root.Handle(regionDrag(2, 1))
	if model.Value() != "fast" {
		t.Fatalf("dragging back up chose %q", model.Value())
	}
	root.Handle(regionRelease(2, 1))
	model.Do(base.SelectNext)
	// The label's own row belongs to the label. A field that read it as the first
	// option would answer a press nobody made.
	if root.Handle(regionPress(2, 0)); model.Value() != "good" {
		t.Fatalf("a press on the label chose %q", model.Value())
	}
}

func TestAControlNobodyHasDrawnAnswersNoPress(t *testing.T) {
	field, _ := lineField("Name", "", nil)
	if scenetest.For(t).Mount(field).Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("a field that has never been drawn answered a press")
	}
}

func TestAReleaseOutsideAFieldStillEndsTheSelectionItStarted(t *testing.T) {
	scenes := scenetest.For(t)

	field, _ := lineField("Name", "abcdef", nil)
	root := scenes.Mount(field)
	root.Draw(grid.NewSurface(20, 2).View())
	if !root.Handle(input.Mouse{Pos: image.Pt(2, 1), Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("the press inside the field was not answered")
	}
	if !root.Handle(input.Mouse{Pos: image.Pt(2, 9), Action: input.MouseUp, Button: input.ButtonLeft}) {
		t.Fatal("the release outside the field was not answered")
	}
	if root.Handle(input.Mouse{Pos: image.Pt(5, 1), Action: input.MouseDrag, Button: input.ButtonLeft}) {
		t.Fatal("a drag from elsewhere went on extending the field's selection")
	}
}

func TestFormMeasuresTheSameFieldSlotsItLaysOut(t *testing.T) {
	a, b := newObservedControl(), newObservedControl()
	a.element = scene.NewElement(scene.ElementConfig{Measure: func(layout.Axis, int) int { return 3 }})
	b.element = scene.NewElement(scene.ElementConfig{})
	form := base.NewForm(base.FormConfig{Gap: 2, Fields: []*base.Field{
		fieldOf(a), base.NewField(base.FieldConfig{Label: "b", Control: b}),
	}})
	if got := form.HeightForWidth(4); got != 7 {
		t.Fatalf("form measured %d rows, want three for its first field, two for the gap, and one each for a label and the control that measures nothing", got)
	}
}

func TestZeroFormCanPresentItsStatus(t *testing.T) {
	scenes := scenetest.For(t)

	f := base.NewForm(base.FormConfig{})
	if f.HeightForWidth(10) != 0 {
		t.Fatal("an unmounted empty form requested space")
	}
	scenes.Mount(f).Draw(grid.NewSurface(10, 1).View())
	if f.HeightForWidth(10) != 0 {
		t.Fatal("the empty status should reserve no space")
	}
}

func TestARefusedFieldLeavesTheFormAndItsAttemptAlone(t *testing.T) {
	kept, _ := lineField("", "retained answer", nil)
	next, _ := lineField("", "", nil)
	cancellations := 0
	form := base.NewForm(base.FormConfig{
		Fields: []*base.Field{kept},
		Submit: func(base.SubmissionID) (scene.ActionState, error) { return scene.Started, nil },
		Cancel: func(base.SubmissionID) error { cancellations++; return nil },
	})
	_, err := form.Submit()
	testcheck.NoError(t, err)
	before := form.Submission()
	for name, fields := range map[string][]*base.Field{"nil": {next, nil}, "twice": {next, next}} {
		if configurationFailure(func() { form.Set(fields...) }) == nil {
			t.Fatalf("a field given %s was accepted", name)
		}
		if !slices.Equal(form.Fields(), []*base.Field{kept}) || form.Submission() != before || cancellations != 0 || next.LookSource() != nil {
			t.Fatalf("a field given %s changed the fields or the pending submission", name)
		}
	}
	if configurationFailure(func() { base.NewForm(base.FormConfig{Fields: []*base.Field{nil}}) }) == nil {
		t.Fatal("a new form accepted a nil field")
	}
}

func TestAFailedSubmitFocusesTheFirstFieldWithAProblem(t *testing.T) {
	problem := errors.New("invalid answer")
	first := newObservedControl()
	field, editor := lineField("", "", required(problem))
	form := base.NewForm(base.FormConfig{Fields: []*base.Field{fieldOf(first), field}})
	scenetest.For(t).Mount(form)
	focusElement(t, first.Element())
	if _, err := form.Submit(); !errors.Is(err, problem) {
		t.Fatalf("validation returned %v", err)
	}
	if !editor.Element().Focused() || form.Focused() != field {
		t.Fatal("validation did not focus the control whose answer it refused")
	}
}

// Nothing a form needs is found by looking its fields up, so replacing them costs what
// mounting them does.
func BenchmarkFormReplaceFields(b *testing.B) {
	fields := make([]*base.Field, 128)
	for i := range fields {
		fields[i] = fieldOf(newObservedControl())
	}
	form := base.NewForm(base.FormConfig{Fields: fields})
	scenetest.For(b).Mount(form)
	b.ReportAllocs()
	for b.Loop() {
		form.Set(fields...)
	}
}
