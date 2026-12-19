package scene_test

import (
	"errors"
	"strconv"
	"testing"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestContinuationBelongsToItsSemanticTraversal(t *testing.T) {
	makeRoot := func() *scene.Root {
		group := func(key string) scene.Element {
			g := scene.NewGroup(scene.GroupConfig{Element: scene.ElementConfig{Key: key}, Items: []scene.Item{item("leaf", scene.NewElement(scene.ElementConfig{Key: "leaf"}))}})
			return g.Element()
		}
		return root(t, scene.NewGroup(scene.GroupConfig{Items: []scene.Item{item("a", group("a")), item("b", group("b"))}}).Element())
	}
	a, b := makeRoot(), makeRoot()
	page, err := a.Observe(scene.Query{RootKey: "a", Limit: 1})
	if err != nil || len(page.Nodes) != 1 || !page.Truncated {
		t.Fatal(page, err)
	}
	for _, c := range []struct {
		r *scene.Root
		q scene.Query
	}{{b, scene.Query{RootKey: "a"}}, {a, scene.Query{RootKey: "b"}}, {a, scene.Query{RootKey: "a", Depth: 1}}} {
		c.q.Cursor = page.Next
		if _, pageErr := c.r.Observe(c.q); !errors.Is(pageErr, scene.ErrObservationChanged) {
			t.Errorf("mixed traversal accepted: %v", pageErr)
		}
	}
	continued, err := a.Observe(scene.Query{Root: page.Nodes[0].Target, Limit: 8, Cursor: page.Next})
	if err != nil || len(continued.Nodes) != 1 || continued.Nodes[0].Key != "leaf" {
		t.Fatal(continued, err)
	}
}

func TestContinuationResumesWithoutReplayingEarlierSiblings(t *testing.T) {
	const count = 128
	items := make([]scene.Item, count)
	var reads int
	for i := range items {
		items[i].Element = scene.NewElement(scene.ElementConfig{Semantics: func() scene.Semantic {
			reads++
			return scene.Semantic{Name: strconv.Itoa(i)}
		}})
	}
	r := root(t, scene.NewGroup(scene.GroupConfig{Items: items}).Element())
	query := scene.Query{Limit: 4}
	for seen := 0; ; {
		page, err := r.Observe(query)
		testcheck.NoError(t, err)
		for _, n := range page.Nodes {
			if n.Name != strconv.Itoa(seen) {
				t.Fatalf("node %d named %q", seen, n.Name)
			}
			seen++
		}
		query.Cursor = page.Next
		if page.Next == (scene.Cursor{}) {
			if seen != count {
				t.Fatalf("observed %d nodes", seen)
			}
			break
		}
	}
	if reads != count {
		t.Fatalf("pagination projected %d siblings %d times", count, reads)
	}
}

func TestNestedContinuationCanBeReplayedWithDifferentPageSizes(t *testing.T) {
	group := func(key string, children ...scene.Element) scene.Element {
		items := make([]scene.Item, len(children))
		for i, child := range children {
			items[i] = item(strconv.Itoa(i), child)
		}
		return scene.NewGroup(scene.GroupConfig{Element: scene.ElementConfig{Key: key}, Items: items}).Element()
	}
	a := group("a", group("", group("first"), group("second")))
	r := root(t, group("root", a, group("", group("last"))))
	first, err := r.Observe(scene.Query{Limit: 2})
	if err != nil || first.Next == (scene.Cursor{}) {
		t.Fatal(first, err)
	}
	one, err := r.Observe(scene.Query{Cursor: first.Next, Limit: 1})
	if err != nil || len(one.Nodes) != 1 || one.Nodes[0].Key != "first" || one.Nodes[0].Parent != a.Target() {
		t.Fatal(one, err)
	}
	rest, err := r.Observe(scene.Query{Cursor: one.Next, Limit: 2})
	if err != nil || len(rest.Nodes) != 2 || rest.Nodes[0].Key != "second" || rest.Nodes[0].Parent != a.Target() ||
		rest.Nodes[1].Key != "last" || rest.Nodes[1].Parent != first.Nodes[0].Target || rest.Next != (scene.Cursor{}) {
		t.Fatal(rest, err)
	}
	replay, err := r.Observe(scene.Query{Cursor: first.Next, Limit: 3})
	if err != nil || len(replay.Nodes) != 3 || replay.Next != (scene.Cursor{}) {
		t.Fatal(replay, err)
	}
	for i, want := range append(one.Nodes, rest.Nodes...) {
		if got := replay.Nodes[i]; got.Target != want.Target || got.Parent != want.Parent {
			t.Fatalf("node %d = %+v, want %+v", i, got, want)
		}
	}
}

func TestObservationKeepsDeclaredSemanticsWhenValuesHaveNoRoleOrName(t *testing.T) {
	value := "42"
	field := scene.NewElement(scene.ElementConfig{Semantics: func() scene.Semantic {
		return scene.Semantic{Value: value}
	}})
	container := scene.NewGroup(scene.GroupConfig{
		Element: scene.ElementConfig{Semantics: func() scene.Semantic {
			return scene.Semantic{Description: "sensor readings"}
		}},
		Items: []scene.Item{{Element: field}},
	})
	r := root(t, scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{Element: container.Element()}}}).Element())
	query := scene.Query{Limit: 1}
	first, err := r.Observe(query)
	testcheck.NoError(t, err)
	if len(first.Nodes) != 1 || first.Nodes[0].Description != "sensor readings" || first.Next == (scene.Cursor{}) {
		t.Fatalf("lost semantic parent: %+v", first)
	}
	query.Cursor = first.Next
	second, err := r.Observe(query)
	testcheck.NoError(t, err)
	if len(second.Nodes) != 1 || second.Nodes[0].Value != "42" || second.Nodes[0].Parent != container.Element().Target() || second.Next != (scene.Cursor{}) {
		t.Fatalf("lost semantic child: %+v", second)
	}
	value = ""
	field.Invalidate()
	empty, err := r.Observe(scene.Query{})
	testcheck.NoError(t, err)
	if len(empty.Nodes) != 2 || empty.Nodes[1].Target != field.Target() || empty.Nodes[1].Value != "" || empty.Nodes[1].Parent != container.Element().Target() {
		t.Fatalf("empty value changed node membership: %+v", empty)
	}
}

func TestFullObservationPageDefersLaterValidation(t *testing.T) {
	bad := scene.NewElement(scene.ElementConfig{Semantics: func() scene.Semantic {
		return scene.Semantic{State: scene.StateFocused}
	}})
	r := root(t, scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{Element: scene.NewElement(scene.ElementConfig{Key: "valid"})}, {Element: bad}}}).Element())
	first, err := r.Observe(scene.Query{Limit: 1})
	testcheck.NoError(t, err)
	if len(first.Nodes) != 1 || first.Nodes[0].Key != "valid" || first.Next == (scene.Cursor{}) {
		t.Fatalf("first page: %+v", first)
	}
	if _, err := r.Observe(scene.Query{Cursor: first.Next}); !errors.Is(err, scene.ErrInvalid) {
		t.Fatalf("invalid next page = %v", err)
	}
}
