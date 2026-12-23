package base_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
)

type choicePayload struct{ allowed bool }

func TestAKeyCannotCarryValidationToAnotherPayload(t *testing.T) {
	for _, transition := range []string{"navigate", "replace options", "retain selected option"} {
		t.Run(transition, func(t *testing.T) {
			denied := errors.New("choice payload is not allowed")
			first := base.NewSelect(base.SelectConfig[choicePayload]{
				Options: []base.Option[choicePayload]{
					{Key: "first", Label: "allowed", Value: choicePayload{allowed: true}},
					{Key: "second", Label: "denied"},
				},
				Check: func(value choicePayload) error {
					if !value.allowed {
						return denied
					}
					return nil
				},
			})
			before := first.Revision()
			unchanged := transition == "retain selected option"
			second := base.NewText(base.TextConfig{Check: func(string) error {
				receipt := first.Validation()
				if receipt == nil || !receipt() {
					t.Fatal("first field did not publish its validation")
				}
				switch transition {
				case "navigate":
					first.Do(base.SelectNext)
				case "replace options":
					first.SetOptions([]base.Option[choicePayload]{{Key: "first", Label: "denied"}})
				case "retain selected option":
					first.Choose("first")
				}
				if receipt() != unchanged {
					t.Fatal("validation receipt does not describe its selected payload")
				}
				return nil
			}})
			submitted := false
			form := base.NewForm(base.FormConfig{
				Fields: []base.Field{first, second},
				Submit: func(base.SubmissionID) (scene.ActionState, error) {
					submitted = true
					return scene.Applied, nil
				},
			})
			_, err := form.Submit()
			if unchanged {
				if err != nil || !submitted || first.Revision() != before {
					t.Fatalf("unchanged selection: submitted=%v revision=%d error=%v", submitted, first.Revision(), err)
				}
				return
			}
			if submitted || !errors.Is(err, base.ErrValidationSuperseded) || first.Revision() != before+1 {
				t.Fatalf("replaced selection: submitted=%v revision=%d error=%v", submitted, first.Revision(), err)
			}
			if err = first.Validate(); !errors.Is(err, denied) {
				t.Fatalf("replacement payload should fail its own check: %v", err)
			}
		})
	}
}

func TestChoiceReplacementRevokesSubmissionSnapshot(t *testing.T) {
	for _, kind := range []string{"select", "multi-select"} {
		t.Run(kind, func(t *testing.T) {
			initial := []base.Option[choicePayload]{{Key: "one", Label: "initial", Value: choicePayload{allowed: true}}}
			replacement := []base.Option[choicePayload]{{Key: "one", Label: "replacement"}}
			var field base.Field
			var replace func()
			if kind == "select" {
				choice := base.NewSelect(base.SelectConfig[choicePayload]{Options: initial})
				field, replace = choice, func() { choice.SetOptions(replacement) }
			} else {
				choice := base.NewMultiSelect(base.MultiSelectConfig[choicePayload]{Options: initial, Initial: []string{"one"}})
				field, replace = choice, func() { choice.SetOptions(replacement) }
			}
			form := base.NewForm(base.FormConfig{Fields: []base.Field{field}})
			if _, err := form.Submit(); err != nil || !form.Submission().Current {
				t.Fatalf("initial submission: state=%+v error=%v", form.Submission(), err)
			}
			before := field.Revision()
			replace()
			if form.Submission().Current || field.Revision() != before+1 {
				t.Fatalf("changed payload retained submission: revision=%d submission=%+v", field.Revision(), form.Submission())
			}
			if _, err := form.Submit(); err != nil || !form.Submission().Current {
				t.Fatalf("replacement submission: state=%+v error=%v", form.Submission(), err)
			}
		})
	}
}

func TestAMultiSelectAnswersWithThePayloadsOnOffer(t *testing.T) {
	field := base.NewMultiSelect(base.MultiSelectConfig[choicePayload]{
		Options: []base.Option[choicePayload]{{Label: "one", Value: choicePayload{allowed: true}}, {Label: "two"}},
		Initial: []string{"one"},
	})
	before := field.Revision()
	field.Do(base.SelectNext)
	field.SetTaken([]string{"one", "one"})
	if !slices.Equal(field.Taken(), []choicePayload{{allowed: true}}) || field.Revision() != before {
		t.Fatal("cursor movement or naming the same option again replaced the answer")
	}
	field.SetOptions([]base.Option[choicePayload]{{Label: "one"}})
	if !slices.Equal(field.Taken(), []choicePayload{{}}) || field.Revision() != before+1 {
		t.Fatal("option replacement did not publish the complete answer")
	}
}

func TestEmptyChoiceOwnersDoNotInventAnswerChanges(t *testing.T) {
	single := base.NewSelect(base.SelectConfig[string]{})
	multiple := base.NewMultiSelect(base.MultiSelectConfig[string]{})
	for _, field := range []interface {
		base.Field
		SetOptions(options []base.Option[string])
	}{single, multiple} {
		before := field.Revision()
		field.SetOptions(nil)
		if field.Revision() != before {
			t.Fatal("empty options advanced the empty answer")
		}
		if err := field.Validate(); err != nil {
			t.Fatalf("a field with nothing on offer cannot validate: %v", err)
		}
	}
	if _, exists := single.Chosen(); exists || len(multiple.Taken()) != 0 {
		t.Fatal("a field with nothing on offer has an answer")
	}
	single.SetOptions(base.Options("available"))
	if chosen, exists := single.Chosen(); !exists || chosen.Value != "available" {
		t.Fatal("the first options after none left nothing chosen")
	}
}
