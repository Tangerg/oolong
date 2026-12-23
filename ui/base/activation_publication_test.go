package base_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestButtonPressPublishesEffectsIndependentlyOfErrors(t *testing.T) {
	problem := errors.New("notification failed after activation")
	for _, test := range []struct {
		name  string
		state scene.ActionState
		err   error
	}{
		{"unchanged", scene.Unchanged, nil},
		{"rejected", scene.Unchanged, problem},
		{"applied", scene.Applied, nil},
		{"partially applied", scene.Applied, problem},
		{"started", scene.Started, nil},
		{"partially started", scene.Started, problem},
	} {
		t.Run(test.name, func(t *testing.T) {
			button := base.NewButton(base.ButtonConfig{Activate: func(context.Context) (scene.ActionResult[struct{}], error) {
				return scene.ActionResult[struct{}]{State: test.state}, test.err
			}})
			root := semanticOwner(t, button.Element())
			before, changed := root.Progress().ModelRevision, root.Changes()
			result, err := button.Press(t.Context())
			if result.State != test.state || !errors.Is(err, test.err) || button.Error() != nil {
				t.Fatalf("activation = %+v, %v, UI error = %v", result, err, button.Error())
			}
			assertModelPublication(t, root, before, changed, test.state != scene.Unchanged)
		})
	}
}

func TestButtonInputPublishesFeedbackBeforeScenePredicates(t *testing.T) {
	problem := errors.New("activation failed")
	for _, source := range []string{"command", "keyboard", "pointer"} {
		t.Run(source, func(t *testing.T) {
			var outcome scene.ActionState
			var failure error
			invoked, observed := false, false
			button := base.NewButton(base.ButtonConfig{Label: "Run", Activate: func(context.Context) (scene.ActionResult[struct{}], error) {
				invoked = true
				return scene.ActionResult[struct{}]{State: outcome}, failure
			}})
			button.Element().SetFocusable(func() bool {
				if invoked {
					observed = true
					if !errors.Is(button.Error(), failure) {
						t.Errorf("predicate saw error %v before feedback %v was installed", button.Error(), failure)
					}
				}
				return true
			})
			root := semanticOwner(t, button.Element())
			root.FlushNotifications()
			frame, err := root.Prepare(grid.NewSurface(10, 1).View())
			testcheck.NoError(t, err)
			frame.Commit(1)
			root.Wrote(1)
			for _, step := range []struct {
				name    string
				state   scene.ActionState
				err     error
				publish bool
			}{
				{"failure", scene.Unchanged, problem, true},
				{"clear on no-op", scene.Unchanged, nil, true},
				{"partial effect", scene.Applied, problem, true},
				{"clear on effect", scene.Applied, nil, true},
				{"no-op", scene.Unchanged, nil, false},
			} {
				t.Run(step.name, func(t *testing.T) {
					outcome, failure = step.state, step.err
					invoked, observed = false, false
					before, changed := root.Progress().ModelRevision, root.Changes()
					switch source {
					case "command":
						button.Do(base.Activate)
					case "keyboard":
						root.Handle(input.Key{Code: input.Enter})
					case "pointer":
						root.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft})
						root.Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonLeft})
					}
					if !invoked || !errors.Is(button.Error(), failure) || step.publish && !observed {
						t.Fatalf("invoked=%t observed=%t error=%v want=%v", invoked, observed, button.Error(), failure)
					}
					assertModelPublication(t, root, before, changed, step.publish)
				})
			}
			invoked = false
		})
	}
}

func TestButtonProgrammaticActivationPreservesPhysicalFeedback(t *testing.T) {
	problem := errors.New("physical activation failed")
	var outcome scene.ActionState
	failure := problem
	button := base.NewButton(base.ButtonConfig{Activate: func(context.Context) (scene.ActionResult[struct{}], error) {
		return scene.ActionResult[struct{}]{State: outcome}, failure
	}})
	button.Do(base.Activate)
	root := semanticOwner(t, button.Element())
	outcome, failure = scene.Applied, nil
	if _, err := button.Press(t.Context()); err != nil || !errors.Is(button.Error(), problem) {
		t.Fatalf("direct activation changed physical feedback: %v, %v", err, button.Error())
	}
	if _, err := root.Invoke(t.Context(), button.Element().Target(), scene.ActionActivate, nil); err != nil || !errors.Is(button.Error(), problem) {
		t.Fatalf("semantic activation changed physical feedback: %v, %v", err, button.Error())
	}
}

func TestAChoiceShowsWhatBecameOfTheLatestRequest(t *testing.T) {
	refused, late := errors.New("refused"), errors.New("applied with a problem")
	var state scene.ActionState
	var problem error
	owner := base.NewValue(base.ValueConfig[bool]{Change: func(context.Context, bool) (scene.ActionState, error) { return state, problem }})
	field := base.NewSelect(base.SelectConfig[bool]{Owner: owner, Items: base.YesNo("yes", "no")})
	root := semanticOwner(t, field.Element())
	for _, step := range []struct {
		name    string
		ask     bool
		state   scene.ActionState
		problem error
		shown   error
		answer  bool
		publish bool
	}{
		{"refused", true, scene.Unchanged, refused, refused, false, true},
		{"the answer in force", false, scene.Unchanged, refused, nil, false, true},
		{"the same again", false, scene.Unchanged, refused, nil, false, false},
		{"started", true, scene.Started, nil, nil, false, true},
		{"applied with a problem", true, scene.Applied, late, late, true, true},
		{"applied", false, scene.Applied, nil, nil, false, true},
	} {
		t.Run(step.name, func(t *testing.T) {
			state, problem = step.state, step.problem
			before, changed := root.Progress().ModelRevision, root.Changes()
			if !field.Choose(step.ask) || field.Value() != step.answer || !errors.Is(field.Error(), step.shown) {
				t.Fatalf("answer %v with %v, want %v with %v", field.Value(), field.Error(), step.answer, step.shown)
			}
			woken := false
			select {
			case <-changed:
				woken = true
			default:
			}
			if woken != step.publish || (root.Progress().ModelRevision != before) != step.publish {
				t.Fatalf("scene was told: %v, want %v", woken, step.publish)
			}
		})
	}
}

func assertModelPublication(t *testing.T, root *scene.Root, before uint64, changed <-chan struct{}, publish bool) {
	t.Helper()
	want := before
	if publish {
		want++
	}
	if got := root.Progress().ModelRevision; got != want {
		t.Fatalf("model revision = %d, want %d", got, want)
	}
	select {
	case <-changed:
		if !publish {
			t.Fatal("no-op published a scene change")
		}
	default:
		if publish {
			t.Fatal("completed transition did not notify scene observers")
		}
	}
}
