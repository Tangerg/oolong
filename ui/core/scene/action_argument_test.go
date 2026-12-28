package scene_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestErasedNullableArgumentHasTheSameDomainAsItsTypedAction(t *testing.T) {
	var calls, checks int
	action := scene.NewAction(scene.ActionConfig[*int, int]{ID: scene.ActionSetValue, Availability: func(*int) scene.Availability { checks++; return scene.Availability{} }, Run: func(_ context.Context, p *int) (scene.ActionResult[int], error) {
		if p != nil {
			t.Fatalf("Run got a pointer to %d, want nil", *p)
		}
		calls++
		return scene.ActionResult[int]{Value: calls}, nil
	}})
	e := scene.NewElement(scene.ElementConfig{Actions: []scene.ActionBinding{action.Binding()}})
	r := root(t, e)
	o, err := r.Observe(scene.Query{})
	if err != nil || len(o.Nodes) != 1 || !o.Nodes[0].Actions[0].RequiresParameters || checks != 0 {
		t.Fatal("discovery invented an argument", o, err, checks)
	}
	if _, err = action.Invoke(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	v, err := r.Invoke(t.Context(), e.Target(), scene.ActionSetValue, nil)
	if err != nil || v.Value != 2 || checks != 2 {
		t.Fatalf("erased nil: %+v %v checks=%d", v, err, checks)
	}
}

func TestObservedRelationsNameLiveAttachmentsInTheObservedRoot(t *testing.T) {
	good := scene.NewElement(scene.ElementConfig{Key: "label"})
	gone := scene.NewElement(scene.ElementConfig{Key: "old"})
	foreign := scene.NewElement(scene.ElementConfig{Key: "elsewhere"})
	root(t, foreign)
	var old scene.Target
	e := scene.NewElement(scene.ElementConfig{Key: "field", Semantics: func() scene.Semantic {
		return scene.Semantic{Relations: []scene.Relation{{Target: foreign.Target()}, {Target: old}, {Target: good.Target()}}}
	}})
	g := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{item("old", gone), item("label", good), item("field", e)}})
	r := root(t, g.Element())
	old = gone.Target()
	testcheck.NoError(t, g.Set(item("field", e), item("label", good)))
	got, err := r.Observe(scene.Query{RootKey: "field"})
	if err != nil || len(got.Nodes) != 1 {
		t.Fatal(got, err)
	}
	links := got.Nodes[0].Relations
	if len(links) != 1 || links[0].Target != good.Target() {
		t.Fatalf("exposed dangling or foreign relation: %v", links)
	}
}

func TestAnUnavailableOperationAlwaysExplainsItself(t *testing.T) {
	if (scene.Availability{}).Disabled() {
		t.Fatal("the zero availability refused its operation")
	}
	refused := scene.Unavailable("busy")
	if !refused.Disabled() || refused.Reason() != "busy" {
		t.Fatalf("refusal = disabled %t, reason %q", refused.Disabled(), refused.Reason())
	}
	defer func() {
		if recover() == nil {
			t.Fatal("an unexplained refusal was accepted")
		}
	}()
	scene.Unavailable("")
}

func TestNamedUnitActionChecksOnlyItsOwnArgument(t *testing.T) {
	type activate struct{}
	checks := 0
	action := scene.NewAction(scene.ActionConfig[activate, bool]{
		ID: scene.ActionActivate,
		Availability: func(activate) scene.Availability {
			checks++
			return scene.Unavailable("busy")
		},
		Run: func(context.Context, activate) (scene.ActionResult[bool], error) {
			t.Fatal("a refused operation reached its owner")
			return scene.ActionResult[bool]{}, nil
		},
	})
	e := scene.NewElement(scene.ElementConfig{Actions: []scene.ActionBinding{action.Binding()}})
	r := root(t, e)
	o, err := r.Observe(scene.Query{})
	if err != nil || len(o.Nodes) != 1 || len(o.Nodes[0].Actions) != 1 {
		t.Fatal(o, err)
	}
	description := o.Nodes[0].Actions[0]
	if description.RequiresParameters || !description.Disabled || description.Reason != "busy" || checks != 1 {
		t.Fatalf("description = %+v, checks = %d", description, checks)
	}
	if _, err := r.Invoke(t.Context(), e.Target(), action.ID(), struct{}{}); !errors.Is(err, scene.ErrArgument) || checks != 1 {
		t.Fatalf("wrong type reached availability, checks = %d, error = %v", checks, err)
	}
	for _, arg := range []any{nil, activate{}} {
		result, err := r.Invoke(t.Context(), e.Target(), action.ID(), arg)
		var denied *scene.UnavailableError
		if !errors.As(err, &denied) || denied.Action != action.ID() || denied.Reason != "busy" || result != (scene.Invocation{}) {
			t.Fatalf("refused %T: %+v, %v", arg, result, err)
		}
	}
	if checks != 3 {
		t.Fatalf("availability checks = %d, want one discovery and two invocations", checks)
	}
}
