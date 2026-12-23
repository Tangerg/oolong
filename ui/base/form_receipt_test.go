package base_test

import (
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestAFormSubmitsOnlyWhatStillPassedItsChecks(t *testing.T) {
	denied := errors.New("the new rule refuses this answer")
	for _, test := range []struct {
		name    string
		check   func(string) error
		during  func(first *base.Field, answer *base.Editor) error
		blocked error
	}{
		{"the answer was edited", nil, func(_ *base.Field, answer *base.Editor) error { answer.SetText("edited"); return nil }, nil},
		{"the rule was replaced", nil, func(first *base.Field, _ *base.Editor) error {
			first.SetCheck(func() error { return denied })
			return nil
		}, denied},
		{"a failed check was replaced", func(string) error { return denied }, func(first *base.Field, _ *base.Editor) error {
			first.SetCheck(nil)
			return first.Validate()
		}, nil},
	} {
		for _, phase := range []string{"later field", "whole form"} {
			if test.check != nil && phase == "whole form" {
				continue // The whole form is checked only when every field is fine.
			}
			t.Run(test.name+"/"+phase, func(t *testing.T) {
				first, answer := lineField("", "answer", test.check)
				change, submitted := true, 0
				during := func() error {
					if !change {
						return nil
					}
					change = false
					return test.during(first, answer)
				}
				config := base.FormConfig{Fields: []*base.Field{first}, Submit: func(base.SubmissionID) (scene.ActionState, error) {
					submitted++
					return scene.Applied, nil
				}}
				if phase == "later field" {
					config.Fields = append(config.Fields, base.NewField(base.FieldConfig{Control: newObservedControl(), Check: during}))
				} else {
					config.Check = during
				}
				form := base.NewForm(config)
				if _, err := form.Submit(); submitted != 0 || !errors.Is(err, base.ErrValidationSuperseded) || form.Error() != nil || form.Submission().Current {
					t.Fatalf("submitted %d times with %v while the form says %v", submitted, err, form.Error())
				}
				if _, err := form.Submit(); !errors.Is(err, test.blocked) || (submitted == 1) != (test.blocked == nil) {
					t.Fatalf("the next attempt submitted %d times with %v", submitted, err)
				}
			})
		}
	}
}

func TestACollectorCannotSubmitAnAnswerThatWasNotAccepted(t *testing.T) {
	denied := errors.New("not this answer")
	for _, test := range []struct {
		name    string
		collect func(field *base.Field) error
		want    error
	}{
		{"it ignored the problem", func(field *base.Field) error { _ = field.Reply("answer"); return nil }, denied},
		{"it never checked", func(*base.Field) error { return nil }, base.ErrValidationSuperseded},
		{"it recovered from the check", func(field *base.Field) error {
			field.SetCheck(func() error { panic("interrupted callback") })
			configurationFailure(func() { _ = field.Validate() })
			return nil
		}, base.ErrValidationSuperseded},
	} {
		t.Run(test.name, func(t *testing.T) {
			field, _ := lineField("", "", func(string) error { return denied })
			form := base.NewForm(base.FormConfig{Fields: []*base.Field{field}, Submit: func(base.SubmissionID) (scene.ActionState, error) {
				t.Error("the form was submitted")
				return scene.Applied, nil
			}})
			if _, err := form.SubmitWith(test.collect); !errors.Is(err, test.want) {
				t.Fatalf("submitted with %v, want %v", err, test.want)
			}
		})
	}
}

func TestASubmissionIsCurrentWhileItsAnswersStand(t *testing.T) {
	one := base.NewSelect(base.SelectConfig[int]{Items: numbered("a", "b")})
	several := base.NewMultiSelect(base.MultiSelectConfig[int]{Items: numbered("a", "b"), Initial: []int{1}})
	form := base.NewForm(base.FormConfig{Fields: []*base.Field{fieldOf(one), fieldOf(several)}})
	for _, test := range []struct {
		name    string
		change  func()
		current bool
	}{
		{"moving the cursor of several", func() { several.Do(base.SelectNext) }, true},
		{"moving their options", func() {
			one.SetItems([]base.Option[int]{{Label: "b", Value: 1}, {Label: "a", Value: 0}})
			several.SetItems([]base.Option[int]{{Label: "b", Value: 1}, {Label: "a", Value: 0}})
		}, true},
		{"removing an option in the answer", func() { several.SetItems(numbered("a")) }, false},
		{"choosing another option", func() { one.Choose(1) }, false},
	} {
		_, err := form.Submit()
		testcheck.NoError(t, err)
		if !form.Submission().Current {
			t.Fatal("a submission does not describe the answers it was made of")
		}
		if test.change(); form.Submission().Current != test.current {
			t.Fatalf("%s left the submission current: %v", test.name, !test.current)
		}
	}
}

func TestCancelFailureCannotReplaceANewerSubmissionOutcome(t *testing.T) {
	var form *base.Form
	failed := errors.New("old cancellation failed")
	form = base.NewForm(base.FormConfig{
		Submit: func(base.SubmissionID) (scene.ActionState, error) {
			return scene.Started, nil
		},
		Cancel: func(id base.SubmissionID) error {
			if !form.Settle(id, base.SubmissionOutcome{Cancelled: true}) {
				t.Fatal("pending attempt was not settled")
			}
			return failed
		},
	})
	_, _ = form.Submit()
	form.Do(base.Cancel)
	if result := form.Submission(); result.State != base.SubmissionCancelled || result.Err != nil || form.Error() != nil {
		t.Fatalf("settled attempt %+v shows stale problem %v", result, form.Error())
	}
}
