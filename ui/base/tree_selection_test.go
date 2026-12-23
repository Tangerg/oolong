package base_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestTreeBranchChangesPreserveTheSelectedNode(t *testing.T) {
	tree := base.NewTree(base.TreeConfig[string]{Nodes: files()})
	tree.Select(1)
	var observed []string
	tree.Subscribe(func() {
		current, _ := tree.Current()
		observed = append(observed, current)
	})
	for _, change := range []func() bool{
		func() bool { return tree.Open(0) },
		func() bool { return tree.Open(2) },
		func() bool { return tree.Close(0) },
	} {
		if !change() {
			t.Fatal("branch did not change")
		}
		if got, _ := tree.Current(); got != "README" {
			t.Fatalf("changing another branch moved selection to %q", got)
		}
	}
	if len(observed) != 3 {
		t.Fatalf("published %d changes, want one complete change per branch transition", len(observed))
	}
	for _, got := range observed {
		if got != "README" {
			t.Fatalf("subscriber saw a partial selection on %q", got)
		}
	}
}

func TestTreeCollapseSelectsTheAncestorOfAHiddenNode(t *testing.T) {
	tree := base.NewTree(base.TreeConfig[string]{Nodes: files()})
	tree.Open(0)
	tree.Open(2)
	tree.Select(3)
	if !tree.Close(0) {
		t.Fatal("branch did not close")
	}
	if got, _ := tree.Current(); got != "core" {
		t.Fatalf("hiding the selected descendant moved selection to %q, want its ancestor", got)
	}
}

func TestTreeBranchChangesCancelDeferredNavigation(t *testing.T) {
	scenes := scenetest.For(t)

	for _, test := range []struct {
		name string
		open bool
	}{{"open", true}, {"close", false}} {
		t.Run(test.name, func(t *testing.T) {
			keys, resolve := deferredKeys(base.SelectNext, base.SelectLast)
			tree := base.NewTree(base.TreeConfig[string]{Nodes: files()})
			tree.Bindings().SetMap(keys)
			if !test.open {
				tree.Open(0)
			}
			root := scenes.Mount(tree.Element())
			t.Cleanup(root.Root.Close)
			focusElement(t, tree.Element())
			if !root.Handle(input.Key{Rune: 'x'}) || *resolve == nil {
				t.Fatal("tree navigation was not deferred")
			}
			if test.open {
				tree.Open(0)
			} else {
				tree.Close(0)
			}
			(*resolve)()
			if got, _ := tree.Current(); got != "core" {
				t.Fatalf("obsolete navigation selected %q", got)
			}
		})
	}
}

func TestTreeRejectedReplacementPreservesPendingNavigation(t *testing.T) {
	keys, resolve := deferredKeys(base.SelectNext, base.SelectLast)
	tree := base.NewTree(base.TreeConfig[string]{Nodes: files(), Keys: keys})
	root := scenetest.For(t).Mount(tree.Element())
	focusElement(t, tree.Element())
	if !root.Handle(input.Key{Rune: 'x'}) || *resolve == nil {
		t.Fatal("tree navigation was not deferred")
	}
	cyclic := make([]base.Node[string], 1)
	cyclic[0].Children = cyclic
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("cyclic hierarchy did not panic")
			}
		}()
		tree.SetNodes(cyclic)
	}()
	if got := shape(tree); got != "core/README" || tree.Selected() != 0 {
		t.Fatalf("rejected replacement left %q with row %d selected", got, tree.Selected())
	}
	(*resolve)()
	if got, _ := tree.Current(); got != "README" {
		t.Fatalf("pending navigation selected %q after the rejected replacement", got)
	}
}
