package base_test

import (
	"errors"
	"image"
	"slices"
	"strings"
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

func selectWith[T any](options []base.Option[T]) *base.Select[T] {
	field := base.NewSelect(base.SelectConfig[T]{})
	field.SetOptions(options)
	return field
}

func multiWith[T any](options []base.Option[T]) *base.MultiSelect[T] {
	field := base.NewMultiSelect(base.MultiSelectConfig[T]{})
	field.SetOptions(options)
	return field
}

func typeInto(control interface{ Bindings() *base.Bindings }, s string) {
	for _, r := range s {
		control.Bindings().Handle(input.Key{Code: input.Character, Rune: r})
	}
}

type observedField struct {
	element scene.Element
	focused bool
	handled int
}

func (*observedField) Draw(scene.Frame) {}

func (f *observedField) Focus(has bool) { f.focused = has }

func (f *observedField) Element() scene.Element {
	if f.element.IsZero() {
		f.element = scene.NewElement(scene.ElementConfig{Paint: f.Draw, Measure: func(layout.Axis, int) int { return 1 }, Focusable: func() bool { return true }, FocusChanged: f.Focus, Handle: func(event scene.Event) scene.EventResult { return scene.EventResult{Consumed: f.Handle(event.Input())} }})
	}
	return f.element
}
func (*observedField) Revision() uint64          { return 0 }
func (*observedField) HeightForWidth(int) int    { return 1 }
func (*observedField) Label() string             { return "" }
func (*observedField) Validate() error           { return nil }
func (*observedField) Validation() func() bool   { return func() bool { return true } }
func (*observedField) Error() error              { return nil }
func (f *observedField) Handle(input.Event) bool { f.handled++; return true }

func TestReplacingFormFieldsTransfersKeyboardOwnership(t *testing.T) {
	scenes := scenetest.For(t)

	old, next := new(observedField), new(observedField)
	fields := []base.Field{old}
	form := base.NewForm(base.FormConfig{Fields: fields})
	root := scenes.Mount(form)
	fields[0] = next

	if got := form.Fields()[0]; got != old {
		t.Fatal("form retained the caller's field slice")
	}
	form.Set(next)
	root.FlushNotifications()
	if old.focused || !next.focused {
		t.Fatalf("focus after Set: old=%v next=%v", old.focused, next.focused)
	}
	root.Handle(input.FocusIn{})
	if old.handled != 0 || next.handled != 1 {
		t.Fatalf("event deliveries after Set: old=%d next=%d", old.handled, next.handled)
	}

	snapshot := form.Fields()
	snapshot[0] = old
	if got := form.Fields()[0]; got != next {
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
	form.Set(base.NewConfirm(base.ConfirmConfig{}))
	root.FlushNotifications()
	if form.Element().Focused() {
		t.Fatal("a form with a field kept focus from it")
	}
}

func TestFormRejectsANilFieldAtTheCollectionBoundary(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewForm accepted a nil field")
		}
	}()
	base.NewForm(base.FormConfig{Fields: []base.Field{nil}})
}

func TestTextFieldOwnsItsTypedAnswer(t *testing.T) {
	field := base.NewText(base.TextConfig{Label: "Name"})
	typeInto(field, "ada")
	if field.Text() != "ada" {
		t.Fatalf("field text = %q", field.Text())
	}
}

func TestAFieldStartsFromWhatTheCallerAlreadyHas(t *testing.T) {
	scenes := scenetest.For(t)

	name := "ada"
	field := base.NewText(base.TextConfig{Label: "Name", Initial: name})
	rows := scenes.Paint(12, field.HeightForWidth(12), field)
	if !strings.Contains(strings.Join(rows, "\n"), "ada") {
		t.Fatalf("drawn:\n%s\nwant what the caller already had", strings.Join(rows, "\n"))
	}
}

func TestAnAnswerIsCheckedOnTheWayOutAndNotOnTheWayIn(t *testing.T) {
	scenes := scenetest.For(t)

	missing := errors.New("required")
	var name string
	checks := 0
	field := base.NewText(base.TextConfig{
		Label: "Name", Initial: name, Check: func(s string) error {
			checks++
			if s == "" {
				return missing
			}
			return nil
		},
	})
	if field.Error() != nil {
		t.Fatalf("a field nobody has visited complained: %v", field.Error())
	}
	scenes.Focus(field, true)
	if field.Error() != nil {
		t.Fatalf("a field complained on arrival: %v", field.Error())
	}
	scenes.Focus(field, false)
	if !errors.Is(field.Error(), missing) {
		t.Fatalf("error on the way out = %v, want the check's", field.Error())
	}
	scenes.Focus(field, false)
	if checks != 1 {
		t.Fatalf("one real focus loss ran the check %d times", checks)
	}
	scenes.Focus(field, true)
	scenes.Focus(field, false)
	if checks != 2 {
		t.Fatalf("a second visit and loss ran %d total checks, want 2", checks)
	}
}

func TestAChoiceFollowsTheCursor(t *testing.T) {
	scenes := scenetest.For(t)

	// There is nothing to press. A list that made somebody move to a row and then take
	// it is a list that can be left on a row nobody took.
	var picked string
	field := selectWith(base.Options("fast", "good", "cheap"))
	field.SetLabel("Model")
	field.Choose(picked)
	scenes.Mount(field).Draw(grid.NewSurface(12, 4).View())
	if chosenValue(field) != "fast" {
		t.Fatalf("drawing chose %q for the caller", chosenValue(field))
	}
	field.Bindings().Handle(input.Key{Code: input.Down})
	if chosenValue(field) != "good" {
		t.Fatalf("value = %q, want the option the cursor moved to", chosenValue(field))
	}
}

func TestDrawingAChoiceDoesNotChooseForTheCaller(t *testing.T) {
	scenes := scenetest.For(t)

	picked := "not an option"
	field := selectWith(base.Options("fast", "good", "cheap"))
	field.Choose(picked)

	scenes.Mount(field).Draw(grid.NewSurface(12, 4).View())
	if chosenValue(field) != "fast" {
		t.Fatalf("Draw changed the caller's value to %q", chosenValue(field))
	}
}

func TestAChoiceStartsOnWhatWasAlreadyChosen(t *testing.T) {
	picked := "cheap"
	field := selectWith(base.Options("fast", "good", "cheap"))
	field.Choose(picked)
	chosen, ok := field.Chosen()
	if !ok || chosen.Value != "cheap" {
		t.Fatalf("cursor on %+v (ok=%v), want the choice already made", chosen, ok)
	}
}

func TestReplacingChoicesPreservesTheChosenValueRatherThanItsOldPosition(t *testing.T) {
	picked := "b"
	field := selectWith(base.Options("a", "b", "c"))
	field.Choose(picked)
	if chosen, ok := field.Chosen(); !ok || chosen.Value != "b" {
		t.Fatalf("initial choice = %+v, %v", chosen, ok)
	}

	field.SetOptions(base.Options("c", "a", "b"))
	if chosen, ok := field.Chosen(); !ok || chosen.Value != "b" || chosenValue(field) != "b" {
		t.Fatalf("choice after moving options = %+v, %v; bound value %q", chosen, ok, chosenValue(field))
	}

	field.SetOptions(base.Options("c", "a"))
	if chosen, ok := field.Chosen(); !ok || chosen.Value != "a" || chosenValue(field) != "a" {
		t.Fatalf("choice after removal = %+v, %v; bound value %q", chosen, ok, chosenValue(field))
	}
}

func TestAChoiceOwnsItsOptionsAndReturnsSnapshots(t *testing.T) {
	options := base.Options("a", "b")
	field := base.NewSelect(base.SelectConfig[string]{})
	field.SetOptions(options)
	options[0].Label = "changed input"
	if got := field.Options()[0].Label; got != "a" {
		t.Fatalf("first label after input mutation = %q", got)
	}
	snapshot := field.Options()
	snapshot[0].Label = "changed snapshot"
	if got := field.Options()[0].Label; got != "a" {
		t.Fatalf("first label after snapshot mutation = %q", got)
	}
}

func TestPickingSeveralIsMovingAndThenTaking(t *testing.T) {
	// The whole difference between picking one and picking some: here the cursor and
	// the choice are two things.
	var picked []string
	field := multiWith(base.Options("a", "b", "c"))
	field.SetLabel("Files")
	field.SetTaken(picked)
	field.Bindings().Handle(input.Key{Code: input.Down})
	if len(field.Taken()) != 0 {
		t.Fatalf("moving took a choice: %v", field.Taken())
	}
	field.Bindings().Handle(input.Key{Code: input.Character, Rune: ' '})
	if len(field.Taken()) != 1 || field.Taken()[0] != "b" {
		t.Fatalf("after taking = %v, want the row under the cursor", field.Taken())
	}
	field.Bindings().Handle(input.Key{Code: input.Character, Rune: ' '})
	if len(field.Taken()) != 0 {
		t.Fatalf("taking it again did not give it back: %v", field.Taken())
	}
}

func TestPickingSeveralStopsAtItsLimit(t *testing.T) {
	var picked []string
	field := multiWith(base.Options("a", "b", "c"))
	field.SetTaken(picked)
	field.SetLimit(1)
	field.Do(base.Toggle)
	field.Do(base.SelectNext)
	field.Do(base.Toggle)
	if len(field.Taken()) != 1 || field.Taken()[0] != "a" {
		t.Fatalf("= %v, want only what fits in the limit", field.Taken())
	}
}

func TestLoweringMultipleChoiceLimitSettlesTheBoundValue(t *testing.T) {
	picked := []string{"a", "b", "c"}
	field := multiWith(base.Options("a", "b", "c"))
	field.SetTaken(picked)
	if got := field.Taken(); len(got) != 3 {
		t.Fatalf("initially taken = %v, want all three", got)
	}

	field.SetLimit(1)
	if field.Limit() != 1 {
		t.Fatalf("limit = %d, want 1", field.Limit())
	}
	if len(field.Taken()) != 1 || field.Taken()[0] != "a" {
		t.Fatalf("settled binding = %v, want the first option", field.Taken())
	}
}

func TestAnAnswerBeyondTheLimitKeepsItsFirstOptions(t *testing.T) {
	field := multiWith(base.Options("a", "b", "c"))
	field.SetLimit(2)
	field.SetTaken([]string{"c", "b", "a"})
	if got := field.Taken(); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("taken = %v, want the first two options", got)
	}
}

func TestMultipleChoiceLimitRejectsNegativeValues(t *testing.T) {
	defer func() {
		if got := recover(); got != "base: multi-select Limit cannot be negative" {
			t.Fatalf("negative limit panic = %v", got)
		}
	}()
	base.NewMultiSelect(base.MultiSelectConfig[string]{}).SetLimit(-1)
}

func TestReplacingMultipleChoicesMovesTheTakenSetByValue(t *testing.T) {
	picked := []string{"b"}
	field := multiWith(base.Options("a", "b", "c"))
	field.SetTaken(picked)
	if got := field.Taken(); len(got) != 1 || got[0] != "b" {
		t.Fatalf("initially taken = %v", got)
	}

	field.SetOptions(base.Options("c", "a", "b"))
	if got := field.Taken(); len(got) != 1 || got[0] != "b" {
		t.Fatalf("taken after moving options = %v", got)
	}
	if len(field.Taken()) != 1 || field.Taken()[0] != "b" {
		t.Fatalf("bound values after moving options = %v", field.Taken())
	}

	field.SetOptions(base.Options("c", "a"))
	if got := field.Taken(); len(got) != 0 || len(field.Taken()) != 0 {
		t.Fatalf("taken after removal = %v; bound values %v", got, field.Taken())
	}
}

// An answer is kept by the option's key, so a value needs no comparison of its own and
// an option may be relabelled while it is chosen.
func TestReplacingChoicesKeepsTheAnswerByKey(t *testing.T) {
	type payload []int
	options := []base.Option[payload]{
		{Key: "1", Label: "one", Value: payload{1}},
		{Key: "2", Label: "two", Value: payload{2}},
	}
	replacement := []base.Option[payload]{
		{Key: "2", Label: "second", Value: payload{20}},
		{Key: "1", Label: "first", Value: payload{10}},
	}

	one := base.NewSelect(base.SelectConfig[payload]{})
	one.SetOptions(options)
	one.Do(base.SelectNext)
	one.SetOptions(replacement)
	chosen, ok := one.Chosen()
	if !ok || chosen.Label != "second" || chosen.Value[0] != 20 {
		t.Fatalf("single choice after reorder = %+v, %v; want the option that took its key", chosen, ok)
	}

	many := base.NewMultiSelect(base.MultiSelectConfig[payload]{})
	many.SetOptions(options)
	many.Do(base.SelectNext)
	many.Do(base.Toggle)
	many.SetOptions(replacement)
	taken := many.Taken()
	if len(taken) != 1 || len(taken[0]) != 1 || taken[0][0] != 20 {
		t.Fatalf("multiple choices after reorder = %v; want the value that took its key", taken)
	}
}

func TestAChoiceIsMarkedAsTaken(t *testing.T) {
	scenes := scenetest.For(t)

	var picked []string
	field := multiWith(base.Options("a", "b"))
	field.SetTaken(picked)
	form := base.NewForm(base.FormConfig{Fields: []base.Field{field}})
	styleFields(form, bare())
	scenes.Mount(form).Draw(grid.NewSurface(8, 4).View())
	field.Do(base.Toggle)

	rows := scenes.Paint(8, 4, form)

	if !strings.HasPrefix(rows[0], "x.a") {
		t.Fatalf("first row = %q, want it marked as taken", rows[0])
	}
	if !strings.HasPrefix(rows[1], "-.b") {
		t.Fatalf("second row = %q, want it marked as still on offer", rows[1])
	}
}

func TestAConfirmAnswersYesOrNo(t *testing.T) {
	var sure bool
	field := base.NewConfirm(base.ConfirmConfig{Label: "Delete it?", Initial: sure})
	field.Bindings().Handle(input.Key{Code: input.Left})
	if !field.Answer() {
		t.Fatal("left did not say yes")
	}
	field.Bindings().Handle(input.Key{Code: input.Right})
	if field.Answer() {
		t.Fatal("right did not say no")
	}
	field.Bindings().Handle(input.Key{Code: input.Character, Rune: ' '})
	if !field.Answer() {
		t.Fatal("space did not turn it over")
	}
}

func TestAFormWalksItsFieldsAndSubmitsWhenEverythingChecksOut(t *testing.T) {
	scenes := scenetest.For(t)

	var name, model string
	missing := errors.New("required")
	nameField := base.NewText(base.TextConfig{
		Label: "Name", Initial: name, Check: func(s string) error {
			if s == "" {
				return missing
			}
			return nil
		},
	})
	modelField := selectWith(base.Options("fast", "good"))
	modelField.SetLabel("Model")
	modelField.Choose(model)
	done := 0
	form := base.NewForm(base.FormConfig{Fields: []base.Field{nameField, modelField}, Submit: func(base.SubmissionID) (scene.ActionState, error) {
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

	typeInto(nameField, "ada")
	scenes.Mount(form).Handle(input.Key{Code: input.Enter})
	if done != 1 {
		t.Fatalf("submitted %d times, want one", done)
	}
	if nameField.Text() != "ada" || chosenValue(modelField) != "fast" {
		t.Fatalf("collected %q and %q", nameField.Text(), chosenValue(modelField))
	}

	scenes.Mount(form).Handle(input.Key{Code: input.Tab})
	if form.Focused() != base.Field(modelField) {
		t.Fatal("tab did not move to the next field")
	}
}

func TestAFormChecksEveryAnswerAndNotJustTheFirstOneThatFails(t *testing.T) {
	empty := func(s string) error {
		if s == "" {
			return errors.New("required")
		}
		return nil
	}
	first := base.NewText(base.TextConfig{Label: "One", Check: empty})
	second := base.NewText(base.TextConfig{Label: "Two", Check: empty})
	form := base.NewForm(base.FormConfig{Fields: []base.Field{first, second}})
	if _, err := form.Submit(); err == nil {
		t.Fatal("an empty form said it was complete")
	}
	if first.Error() == nil || second.Error() == nil {
		t.Fatal("only some of the fields were checked")
	}
}

func TestAFormChecksTheAnswersTogetherOnlyOnceEachIsGood(t *testing.T) {
	clash := errors.New("those two cannot both be so")
	one := base.NewText(base.TextConfig{Label: "One"})
	form := base.NewForm(base.FormConfig{Fields: []base.Field{one}, Check: func() error { return clash }})
	if _, err := form.Submit(); err == nil {
		t.Fatal("the form was submitted with a problem across its fields")
	}
	if !errors.Is(form.Error(), clash) {
		t.Fatalf("the form says %v", form.Error())
	}
}

func TestAFieldShowsWhatWasWrongUnderItself(t *testing.T) {
	scenes := scenetest.For(t)

	field := base.NewText(base.TextConfig{
		Label: "Name",
		Check: func(string) error { return errors.New("required") },
	})
	form := base.NewForm(base.FormConfig{Fields: []base.Field{field}})
	styleFields(form, bare())
	if before := field.HeightForWidth(20); before != 2 {
		t.Fatalf("a field with no problem is %d rows, want the label and the answer", before)
	}
	_, _ = form.Submit()
	if after := field.HeightForWidth(20); after != 3 {
		t.Fatalf("a field with a problem is %d rows, want a row for it", after)
	}
	rows := scenes.Paint(20, field.HeightForWidth(20), form)
	if !strings.HasPrefix(rows[0], "Name") {
		t.Fatalf("first row = %q, want what the field is asking for", rows[0])
	}
	if !strings.HasPrefix(rows[2], "required") {
		t.Fatalf("last row = %q, want what was wrong with it", rows[2])
	}
}

func TestAChoiceCanBePressed(t *testing.T) {
	scenes := scenetest.For(t)

	// A list could be walked with the arrow keys and not pointed at. The label is a row
	// of the field and not part of what it holds, so a press under it means a row lower
	// than the position says — the same translation a container does for its children.
	var picked string
	field := selectWith(base.Options("fast", "good", "cheap"))
	field.SetLabel("Model")
	field.Choose(picked)
	form := base.NewForm(base.FormConfig{Fields: []base.Field{field}})
	styleFields(form, bare())
	scenes.Mount(form).Draw(grid.NewSurface(12, 4).View())

	scenes.Mount(form).Handle(input.Mouse{
		Pos: image.Pt(2, 3), Action: input.MouseDown, Button: input.ButtonLeft,
	})
	if chosenValue(field) != "cheap" {
		t.Fatalf("pressing the third row chose %q", chosenValue(field))
	}

	scenes.Mount(form).Handle(input.Mouse{Pos: image.Pt(2, 1), Action: input.MouseDrag})
	if chosenValue(field) != "fast" {
		t.Fatalf("dragging back up chose %q", chosenValue(field))
	}
}

func TestAPressAboveTheOptionsIsNotAChoice(t *testing.T) {
	scenes := scenetest.For(t)

	// The label's own row belongs to the label. A field that read it as the first
	// option would answer a press nobody made.
	var picked string
	field := selectWith(base.Options("fast", "good"))
	field.SetLabel("Model")
	field.Choose(picked)
	form := base.NewForm(base.FormConfig{Fields: []base.Field{field}})
	styleFields(form, bare())
	scenes.Mount(form).Draw(grid.NewSurface(12, 3).View())
	field.Do(base.SelectNext)

	scenes.Mount(form).Handle(input.Mouse{
		Pos: image.Pt(2, 0), Action: input.MouseDown, Button: input.ButtonLeft,
	})
	if chosenValue(field) != "good" {
		t.Fatalf("a press on the label chose %q", chosenValue(field))
	}
}

func TestAConfirmCanBePressed(t *testing.T) {
	scenes := scenetest.For(t)

	var sure bool
	field := base.NewConfirm(base.ConfirmConfig{Label: "Delete it?", Initial: sure, Yes: "yes", No: "no"})
	form := base.NewForm(base.FormConfig{Fields: []base.Field{field}})
	styleFields(form, bare())
	scenes.Mount(form).Draw(grid.NewSurface(20, 2).View())

	press := func(x int) {
		scenes.Mount(form).Handle(input.Mouse{
			Pos: image.Pt(x, 1), Action: input.MouseDown, Button: input.ButtonLeft,
		})
	}
	press(1)
	if !field.Answer() {
		t.Fatal("pressing the first answer did not say yes")
	}
	press(10)
	if field.Answer() {
		t.Fatal("pressing the second answer did not say no")
	}
}

func TestAFieldNobodyHasDrawnAnswersNoPress(t *testing.T) {
	field := base.NewText(base.TextConfig{Label: "Name"})
	if scenetest.For(t).Mount(field).Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("a field that has never been drawn answered a press")
	}
}

func TestAChoiceIsNamedByItsKeyOrByItsLabelWithoutOne(t *testing.T) {
	options := []base.Option[int]{{Label: "file", Value: 1}, {Key: "dir", Label: "folder", Value: 2}}
	field := base.NewSelect(base.SelectConfig[int]{Options: options, Initial: "dir"})
	if chosen, _ := field.Chosen(); chosen.Value != 2 {
		t.Fatalf("started on %+v, want the option with the initial key", chosen)
	}
	if !field.Choose("file") || field.Choose("folder") {
		t.Fatal("an option answered to the wrong name")
	}
	if chosen, _ := field.Chosen(); chosen.Value != 1 {
		t.Fatalf("cursor on %+v, want the option chosen last", chosen)
	}
	if elsewhere := base.NewSelect(base.SelectConfig[int]{Options: options, Initial: "gone"}); chosenValue(elsewhere) != 1 {
		t.Fatalf("a key that is not on offer started on %d", chosenValue(elsewhere))
	}
}

func TestEveryFieldAnswersToTheNameOfWhatItDoes(t *testing.T) {
	// The same promise the widgets make, kept by the fields built on them: an action
	// is reachable from somewhere that is not the keyboard.
	var name string
	text := base.NewText(base.TextConfig{Initial: name})
	typeInto(text, "one two")
	if !text.Do(base.DeleteWordBack) || text.Text() != "one " {
		t.Fatalf("text = %q", text.Text())
	}

	var sure bool
	confirm := base.NewConfirm(base.ConfirmConfig{Initial: sure})
	if !confirm.Do(base.Toggle) || !confirm.Answer() {
		t.Fatal("the confirm did not turn over")
	}
	if confirm.Do("fly") {
		t.Fatal("the confirm claimed an action nobody taught it")
	}
}

func TestEveryFieldChecksWhatItHolds(t *testing.T) {
	tooMany := errors.New("too many")
	multi := multiWith(base.Options("a", "b"))
	multi.SetCheck(func(v []string) error {
		if len(v) > 1 {
			return tooMany
		}
		return nil
	})
	multi.Do(base.Toggle)
	multi.Do(base.SelectNext)
	multi.Do(base.Toggle)
	if !errors.Is(multi.Validate(), tooMany) {
		t.Fatalf("the multi-select says %v", multi.Error())
	}

	never := errors.New("never")
	confirm := base.NewConfirm(base.ConfirmConfig{Check: func(bool) error { return never }})
	if !errors.Is(confirm.Validate(), never) {
		t.Fatalf("the confirm says %v", confirm.Error())
	}
}

func TestAFormPassesTheKeyboardToTheFieldThatHasIt(t *testing.T) {
	scenes := scenetest.For(t)

	first := base.NewText(base.TextConfig{Label: "One"})
	second := base.NewText(base.TextConfig{Label: "Two"})
	form := base.NewForm(base.FormConfig{Fields: []base.Field{first, second}})
	scenes.Mount(form).Draw(grid.NewSurface(20, 6).View())

	scenes.Focus(form, false)
	if first.Bindings().Handle(input.Key{Code: input.Character, Rune: 'x'}); first.Text() != "x" {
		t.Fatal("the field itself stopped taking text")
	}
	scenes.Focus(form, true)
	if got := form.HeightForWidth(20); got != 4 {
		t.Fatalf("a form of two one-line fields with labels is %d rows", got)
	}
}

func TestAReleaseOutsideAFieldStillEndsTheSelectionItStarted(t *testing.T) {
	scenes := scenetest.For(t)

	field := base.NewText(base.TextConfig{Label: "Name"})
	field.SetText("abcdef")
	scenes.Mount(field).Draw(grid.NewSurface(20, 2).View())

	if !scenes.Mount(field).Handle(input.Mouse{Pos: image.Pt(2, 1), Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("the press inside the field was not answered")
	}

	if !scenes.Mount(field).Handle(input.Mouse{Pos: image.Pt(2, 9), Action: input.MouseUp, Button: input.ButtonLeft}) {
		t.Fatal("the release outside the field was not answered")
	}

	if scenes.Mount(field).Handle(input.Mouse{Pos: image.Pt(5, 1), Action: input.MouseDrag, Button: input.ButtonLeft}) {
		t.Fatal("a drag from elsewhere went on extending the field's selection")
	}
}

// normalizingValue is a controlled value whose owner reacts to being written.
//
// It is the ordinary shape of a controlled field in an application: Set is the
// change notification, and what an application does there is update its model and
// tell the interface. Doing that synchronously is not exotic — it is what a
// single-goroutine interface does, and the alternative would be to post the change
// back to itself.

func styleFields(form *base.Form, look base.Look) {
	for _, field := range form.Fields() {
		themed := field.(base.ThemedField)
		field.Element().SetPaint(func(frame scene.Frame) { themed.DrawWith(frame, look) })
	}
}

func TestFormMeasuresTheSameFieldSlotsItLaysOut(t *testing.T) {
	a, b := new(observedField), new(observedField)
	a.element = scene.NewElement(scene.ElementConfig{Measure: func(layout.Axis, int) int { return 3 }})
	b.element = scene.NewElement(scene.ElementConfig{})
	form := base.NewForm(base.FormConfig{Fields: []base.Field{a, b}, Gap: 2})
	if got := form.HeightForWidth(4); got != 6 {
		t.Fatalf("form measured %d rows, want three for its first field, two for the gap and one for the second field", got)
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

type probingField struct {
	observedField
	inspect func(string)
}

func (f *probingField) Revision() uint64 {
	f.inspect("revision")
	return 0
}

func (f *probingField) Validation() func() bool {
	f.inspect("validation")
	return func() bool { f.inspect("receipt"); return true }
}

func TestFormBorrowsCustomFieldEvidenceReadOnly(t *testing.T) {
	field := &probingField{}
	form := base.NewForm(base.FormConfig{Fields: []base.Field{field}})
	seen := make(map[string]int)
	field.inspect = func(operation string) {
		seen[operation]++
		defer func() {
			got, _ := recover().(error)
			if !errors.Is(got, scene.ErrBusy) {
				t.Errorf("%s query allowed form mutation: %v", operation, got)
			}
		}()
		form.SetTitle("mutated from evidence")
	}
	if _, err := form.Submit(); err != nil {
		t.Fatal(err)
	}
	if !form.Submission().Current || seen["receipt"] == 0 || seen["validation"] == 0 || seen["revision"] < 2 || form.Title() != "" {
		t.Fatalf("invalid submission evidence: calls=%v title=%q", seen, form.Title())
	}
}

type countedFormField struct {
	observedField
	calls int
}

func (f *countedFormField) Element() scene.Element {
	f.calls++
	return f.observedField.Element()
}

func TestFormAcquiresEachElementOnceAfterMutationAdmission(t *testing.T) {
	form := base.NewForm(base.FormConfig{})
	field := &countedFormField{}
	form.Element().ReadOnly(func() {
		defer func() {
			got, _ := recover().(error)
			if !errors.Is(got, scene.ErrBusy) || field.calls != 0 {
				t.Errorf("refused Set inspected %d field elements, err=%v", field.calls, got)
			}
		}()
		form.Set(field)
	})
	form.Set(field)
	if field.calls != 1 {
		t.Fatalf("Set acquired the field identity %d times", field.calls)
	}
}

type customFieldElement struct {
	base.Field
	element func() scene.Element
}

func (f *customFieldElement) Element() scene.Element { return f.element() }

func BenchmarkFormReplaceFields(b *testing.B) {
	fields := make([]base.Field, 128)
	for i := range fields {
		fields[i] = new(observedField)
	}
	form := base.NewForm(base.FormConfig{Fields: fields})
	scenetest.For(b).Mount(form)
	b.ReportAllocs()
	for b.Loop() {
		form.Set(fields...)
	}
}

func TestFormReadsFieldIdentitiesBeforePublishingAReplacement(t *testing.T) {
	original := new(observedField)
	form := base.NewForm(base.FormConfig{Title: "original", Fields: []base.Field{original}})
	scenetest.For(t).Mount(form)
	field := &customFieldElement{Field: new(observedField)}
	field.element = func() scene.Element {
		form.SetTitle("partial replacement")
		return field.Field.Element()
	}
	failure, _ := configurationFailure(func() { form.Set(field) }).(error)
	if !errors.Is(failure, scene.ErrBusy) || form.Title() != "original" || form.Fields()[0] != original || !original.Element().Alive() {
		t.Fatalf("field projection published a partial replacement: error %v, title %q", failure, form.Title())
	}
}

func TestFormMountsTheFieldsItAcceptsBeforeCallingTheirElements(t *testing.T) {
	first, next := new(observedField), new(observedField)
	offered := []base.Field{nil, first}
	field := &customFieldElement{Field: new(observedField)}
	field.element = func() scene.Element {
		offered[0], offered[1] = first, next
		return field.Field.Element()
	}
	offered[0] = field
	form := base.NewForm(base.FormConfig{Fields: offered})
	scenetest.For(t).Mount(form)
	if got := form.Fields(); got[0] != field || got[1] != first || !field.Field.Element().Alive() || !first.Element().Alive() || next.Element().Alive() {
		t.Fatal("field registration changed with the caller's slice during element acquisition")
	}
}

func TestFormUsesTheMountedElementForValidationFocus(t *testing.T) {
	problem := errors.New("invalid answer")
	answer := base.NewText(base.TextConfig{Check: func(string) error { return problem }})
	field := &customFieldElement{Field: answer, element: answer.Element}
	first := new(observedField)
	form := base.NewForm(base.FormConfig{Fields: []base.Field{first, field}})
	scenetest.For(t).Mount(form)
	field.element = new(observedField).Element
	focusElement(t, first.Element())
	if _, err := form.Submit(); !errors.Is(err, problem) {
		t.Fatalf("validation returned %v", err)
	}
	if !answer.Element().FocusedWithin() || form.Focused() != field {
		t.Fatal("validation did not focus the field element registered with the scene")
	}
}

// A click only ever moved the cursor of a MultiSelect: the pointer could reach every
// option and take none of them.
func TestEveryWayToAnswerTakesTheOptionItReaches(t *testing.T) {
	field := multiWith([]base.Option[string]{{Label: "A", Value: "a"}, {Label: "B", Value: "b"}, {Label: "Also A", Value: "a"}})
	root := scenetest.For(t).Mount(field)
	var drawn []bool
	field.SetRow(func(_ base.RowView, row base.Row[base.Option[string]]) { drawn = append(drawn, row.Taken) })
	taken := func() []bool {
		drawn = nil
		root.Draw(grid.NewSurface(8, 3).View())
		return drawn
	}
	taken()
	for _, test := range []struct {
		name   string
		answer func()
		want   []bool
	}{
		{"a click", func() { root.Handle(regionPress(1, 2)); root.Handle(regionRelease(1, 2)) }, []bool{false, false, true}},
		{"a press dragged to another option", func() {
			root.Handle(regionPress(1, 2))
			root.Handle(regionDrag(1, 0))
			root.Handle(regionRelease(1, 0))
		}, []bool{false, false, true}},
		{"space", func() { root.Handle(input.Key{Rune: ' '}) }, []bool{true, false, true}},
		{"another click", func() { root.Handle(regionPress(1, 2)); root.Handle(regionRelease(1, 2)) }, []bool{true, false, false}},
		{"a reply", func() { testcheck.NoError(t, field.Reply("B, Also A")) }, []bool{false, true, true}},
		{"its method", func() { field.Toggle() }, []bool{false, true, false}},
	} {
		if test.answer(); !slices.Equal(taken(), test.want) {
			t.Fatalf("after %s the options taken are %v, want %v", test.name, drawn, test.want)
		}
	}
	before := field.Revision()
	field.SetOptions([]base.Option[string]{{Label: "new"}, {Label: "A"}, {Label: "B", Value: "newer b"}})
	if field.Revision() != before+1 || !slices.Equal(field.Taken(), []string{"newer b"}) {
		t.Fatalf("replaced options left %q taken", field.Taken())
	}
}

func TestAnOptionWithoutANameIsKnownByItsPlaceAlone(t *testing.T) {
	unnamed := []base.Option[int]{{Value: 1}, {Value: 2}, {Label: "three", Value: 3}}
	one := base.NewSelect(base.SelectConfig[int]{Options: unnamed[1:]})
	if one.Choose("") {
		t.Fatal("an empty name found an option")
	}
	many := base.NewMultiSelect(base.MultiSelectConfig[int]{Options: unnamed, Initial: []string{"", "three"}})
	many.Do(base.SelectNext)
	many.Toggle()
	many.SetOptions([]base.Option[int]{{Label: "three", Value: 30}, {Value: 20}})
	if got := many.Taken(); !slices.Equal(got, []int{30, 20}) {
		t.Fatalf("taken after a replacement = %v", got)
	}
	many.SetOptions(numbered("four", "five"))
	if got := many.Taken(); len(got) != 0 {
		t.Fatalf("a named option inherited the answer of an unnamed one: %v", got)
	}
}

func TestSelectRevisionsFollowOptionSelectionAndReplacement(t *testing.T) {
	field := selectWith([]base.Option[string]{{Label: "A", Value: "a"}, {Label: "Also A", Value: "a"}, {Label: "B", Value: "b"}})
	version := field.Revision()
	field.Do(base.SelectNext)
	if field.Revision() != version+1 {
		t.Fatal("moving to an option with the same value lost its answer revision")
	}
	testcheck.NoError(t, field.Reply("A"))
	if field.Revision() != version+2 {
		t.Fatal("replying with another label lost its answer revision")
	}
	field.SetOptions([]base.Option[string]{{Key: "b", Label: "B"}, {Key: "A", Label: "renamed"}})
	chosen, _ := field.Chosen()
	if field.Revision() != version+3 || chosen.Label != "renamed" {
		t.Fatal("replacing the options lost its answer revision or selected identity")
	}
	if !field.Choose("b") || field.Revision() != version+4 {
		t.Fatal("replacing the answer lost its revision")
	}
	field.SetOptions(nil)
	if field.Revision() != version+5 {
		t.Fatal("removing the answer lost its revision")
	}
}

func TestConfirmLabelsAndHitRegionsKeepTheirColumnsWhenTheAnswerChanges(t *testing.T) {
	scenes := scenetest.For(t)

	field := base.NewConfirm(base.ConfirmConfig{})
	form := base.NewForm(base.FormConfig{Fields: []base.Field{field}})
	styleFields(form, base.Look{Taken: "XX"})
	for _, answer := range []bool{true, false} {
		field.Say(answer)
		rows := scenes.Paint(20, 1, form)
		if strings.Index(rows[0], "yes") != 3 || strings.Index(rows[0], "no") != 11 {
			t.Fatalf("changed choice moved the labels: %q", rows[0])
		}
		scenes.Mount(field).Handle(input.Mouse{Pos: image.Pt(7, 0), Action: input.MouseDown, Button: input.ButtonLeft})
		if !field.Answer() {
			t.Fatalf("first choice lost the last cell of its hit region when %t was selected", answer)
		}
	}
}
