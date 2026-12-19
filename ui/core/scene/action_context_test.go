package scene_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/core/scene"
)

func TestTypedAndSemanticActionsPreserveCancellationCause(t *testing.T) {
	cause := errors.New("request owner ended")
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(cause)
	called := false
	action := scene.NewAction(scene.ActionConfig[struct{}, bool]{
		ID: scene.ActionActivate,
		Run: func(context.Context, struct{}) (scene.ActionResult[bool], error) {
			called = true
			return scene.ActionResult[bool]{State: scene.Applied, Value: true}, nil
		},
	})
	if result, err := action.Invoke(ctx, struct{}{}); !errors.Is(err, cause) || result.State != scene.Unchanged {
		t.Errorf("typed cancellation = %+v, %v", result, err)
	}
	element := scene.NewElement(scene.ElementConfig{Actions: []scene.ActionBinding{action.Binding()}})
	sceneRoot := root(t, element)
	if result, err := sceneRoot.Invoke(ctx, element.Target(), scene.ActionActivate, nil); !errors.Is(err, cause) || result.State != scene.Unchanged {
		t.Errorf("semantic cancellation = %+v, %v", result, err)
	}
	if called {
		t.Fatal("cancelled action reached its handler")
	}
}

func TestActionCancellationDuringAvailabilityStopsBeforeTheHandler(t *testing.T) {
	for _, call := range []string{"typed", "semantic"} {
		t.Run(call, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			cause := errors.New("no longer requested")
			checks := 0
			action := scene.NewAction(scene.ActionConfig[string, int]{
				ID: scene.ActionSetValue,
				Availability: func(value string) scene.Availability {
					checks++
					if value != "proposed" {
						t.Errorf("checking %q", value)
					}
					cancel(cause)
					return scene.Availability{}
				},
				Run: func(context.Context, string) (scene.ActionResult[int], error) {
					t.Fatal("a cancelled operation reached its owner")
					return scene.ActionResult[int]{}, nil
				},
			})
			var err error
			if call == "typed" {
				_, err = action.Invoke(ctx, "proposed")
			} else {
				element := scene.NewElement(scene.ElementConfig{Actions: []scene.ActionBinding{action.Binding()}})
				r := root(t, element)
				_, err = r.Invoke(ctx, element.Target(), action.ID(), "proposed")
			}
			if checks != 1 || !errors.Is(err, cause) {
				t.Fatalf("availability checks = %d, error = %v", checks, err)
			}
		})
	}
}
