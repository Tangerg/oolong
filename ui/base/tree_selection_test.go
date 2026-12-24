package base_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestTreeBranchChangesPreserveTheSelectedItem(t *testing.T) {
	tree := base.NewTree(outline(files()...))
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

func TestTreeCollapseSelectsTheBranchAroundAHiddenItem(t *testing.T) {
	tree := base.NewTree(outline(files()...))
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

func TestDeferredTreeNavigationStartsWhereItWasTyped(t *testing.T) {
	for _, test := range []struct {
		name   string
		cursor int
		change func(*base.Tree[string])
		want   string
	}{
		{"another branch opens", 0, func(tree *base.Tree[string]) { tree.Open(2) }, " grid"},
		{"its branch closes", 1, func(tree *base.Tree[string]) { tree.Close(0) }, "core"},
	} {
		t.Run(test.name, func(t *testing.T) {
			keys, resolve := deferredKeys(base.SelectNext, base.SelectLast)
			tree := base.NewTree(outline(files()...))
			tree.Bindings().SetMap(keys)
			tree.Open(0)
			tree.Select(test.cursor)
			root := scenetest.For(t).Mount(tree.Element())
			focusElement(t, tree.Element())
			if !root.Handle(input.Key{Rune: 'x'}) || *resolve == nil {
				t.Fatal("tree navigation was not deferred")
			}
			test.change(tree)
			(*resolve)()
			if got, _ := tree.Current(); got != test.want {
				t.Fatalf("the key left the cursor on %q, want %q", got, test.want)
			}
		})
	}
}

func TestTreeRejectedReplacementPreservesPendingNavigation(t *testing.T) {
	keys, resolve := deferredKeys(base.SelectNext, base.SelectLast)
	tree := base.NewTree(outline(files()...))
	tree.Bindings().SetMap(keys)
	root := scenetest.For(t).Mount(tree.Element())
	focusElement(t, tree.Element())
	if !root.Handle(input.Key{Rune: 'x'}) || *resolve == nil {
		t.Fatal("tree navigation was not deferred")
	}
	if configurationFailure(func() { tree.SetItems([]string{"core", " core"}) }) == nil {
		t.Fatal("two items with one key were accepted")
	}
	if got := shape(tree); got != "core/README" || tree.Selected() != 0 {
		t.Fatalf("rejected replacement left %q with row %d selected", got, tree.Selected())
	}
	(*resolve)()
	if got, _ := tree.Current(); got != "README" {
		t.Fatalf("pending navigation selected %q after the rejected replacement", got)
	}
}
