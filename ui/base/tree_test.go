package base_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func BenchmarkTreeToggleBranch(b *testing.B) {
	for _, roots := range []int{128, 8_192} {
		b.Run(fmt.Sprintf("roots=%d", roots), func(b *testing.B) {
			nodes := make([]base.Node[int], roots)
			at := roots / 2
			nodes[at].Children = make([]base.Node[int], 32)
			tree := base.NewTree(base.TreeConfig[int]{Nodes: nodes})
			b.ReportAllocs()
			for b.Loop() {
				tree.Open(at)
				tree.Close(at)
			}
		})
	}
}

func files() []base.Node[string] {
	return []base.Node[string]{
		{Item: "core", Children: []base.Node[string]{
			{Item: "grid"},
			{Item: "term", Children: []base.Node[string]{{Item: "pty"}}},
		}},
		{Item: "README"},
	}
}

func shape(t *base.Tree[string]) string {
	var b strings.Builder
	for i, row := range t.Rows() {
		if i > 0 {
			b.WriteString("/")
		}
		b.WriteString(strings.Repeat(" ", row.Depth))
		b.WriteString(row.Item)
	}
	return b.String()
}

func TestATreeShowsWhatHasBeenOpened(t *testing.T) {
	tree := base.NewTree(base.TreeConfig[string]{Nodes: files()})
	if got := shape(tree); got != "core/README" {
		t.Fatalf("a tree nobody opened shows %q", got)
	}

	tree.Open(0)
	if got := shape(tree); got != "core/ grid/ term/README" {
		t.Fatalf("opening the first shows %q", got)
	}
	tree.Open(2)
	if got := shape(tree); got != "core/ grid/ term/  pty/README" {
		t.Fatalf("opening what is inside it shows %q", got)
	}
	tree.Close(0)
	if got := shape(tree); got != "core/README" {
		t.Fatalf("closing it again shows %q", got)
	}
	// And what was open inside it is still open, so opening it again does not undo
	// the reader's work.
	tree.Open(0)
	if got := shape(tree); got != "core/ grid/ term/  pty/README" {
		t.Fatalf("opening it again shows %q", got)
	}
}

func TestATreeKeepsItsShapeWhenTheItemsAreReplaced(t *testing.T) {
	// A file tree is refreshed while the reader is looking at it. Everything they
	// opened closing again is the difference between a tree and a list of paths.
	tree := base.NewTree(base.TreeConfig[string]{Nodes: files()})
	tree.Open(0)
	tree.SetNodes(files())
	if got := shape(tree); got != "core/ grid/ term/README" {
		t.Fatalf("after the items were replaced the tree shows %q", got)
	}
}

func TestTreeRefreshPreservesHiddenBranchesWithoutRevivingRemovedOnes(t *testing.T) {
	tree := base.NewTree(base.TreeConfig[string]{Nodes: files()})
	tree.Open(0)
	tree.Open(2)
	tree.Close(0)
	tree.SetNodes(files())
	tree.Open(0)
	if got := shape(tree); got != "core/ grid/ term/  pty/README" {
		t.Fatalf("refresh lost a hidden open branch: %q", got)
	}

	tree.SetNodes([]base.Node[string]{{Item: "leaf"}})
	tree.SetNodes(files())
	if got := shape(tree); got != "core/README" {
		t.Fatalf("replacement revived a removed branch: %q", got)
	}
	tree.Open(0)
	if got := shape(tree); got != "core/ grid/ term/README" {
		t.Fatalf("replacement revived a removed descendant: %q", got)
	}
}

func TestTreeRowsRemainDetachedAcrossBranchChanges(t *testing.T) {
	empty := base.NewTree(base.TreeConfig[string]{})
	if empty.Rows() != nil {
		t.Fatal("zero tree returned a non-nil row snapshot")
	}
	tree := base.NewTree(base.TreeConfig[string]{Nodes: files()})
	before := tree.Rows()
	tree.Open(0)
	opened := tree.Rows()
	current, ok := tree.CurrentRow()
	if !ok || !current.Open || before[0].Open {
		t.Fatalf("opening a branch changed its old snapshot: before=%+v current=%+v", before, current)
	}
	tree.Close(0)
	if !opened[0].Open {
		t.Fatal("closing a branch changed its open snapshot")
	}
}

func TestATreeOwnsItsRecursiveNodeCollection(t *testing.T) {
	nodes := files()
	tree := base.NewTree(base.TreeConfig[string]{Nodes: nodes})
	nodes[0].Children[0].Item = "changed outside"
	if got := tree.Nodes()[0].Children[0].Item; got != "grid" {
		t.Fatalf("input mutation changed the tree to %q", got)
	}

	snapshot := tree.Nodes()
	snapshot[0].Children[0].Item = "changed snapshot"
	if got := tree.Nodes()[0].Children[0].Item; got != "grid" {
		t.Fatalf("output mutation changed the tree to %q", got)
	}
}

func TestTreeTraversesDeepHierarchies(t *testing.T) {
	const depth = 32_768
	var nodes []base.Node[int]
	for value := depth - 1; value >= 0; value-- {
		nodes = []base.Node[int]{{Item: value, Children: nodes}}
	}
	tree := base.NewTree(base.TreeConfig[int]{Nodes: nodes})
	for at := range depth - 1 {
		if !tree.Open(at) {
			t.Fatalf("could not open level %d", at)
		}
	}
	// Refresh exercises the full projection of a hierarchy already open to its leaves.
	tree.SetNodes(nodes)
	rows := tree.Rows()
	if len(rows) != depth || rows[depth-1].Depth != depth-1 {
		t.Fatalf("deep refresh returned %d rows; want %d nested levels", len(rows), depth)
	}
	snapshot := tree.Nodes()
	for level := range depth {
		if len(snapshot) != 1 || snapshot[0].Item != level {
			t.Fatalf("snapshot lost the node at level %d", level)
		}
		snapshot = snapshot[0].Children
	}
	if len(snapshot) != 0 {
		t.Fatalf("deep snapshot has %d trailing nodes", len(snapshot))
	}
}

func TestTheArrowsMoveThroughATreeTheWayATreeMoves(t *testing.T) {
	scenes := scenetest.For(t)

	tree := base.NewTree(base.TreeConfig[string]{Nodes: files()})
	scenes.Paint(12, 6, tree)

	right := input.Key{Code: input.Right}
	left := input.Key{Code: input.Left}

	// Right opens; right again steps into what was opened.
	tree.Bindings().Handle(right)
	tree.Bindings().Handle(right)
	if got, _ := tree.Current(); got != "grid" {
		t.Fatalf("two rights left the cursor on %q", got)
	}
	// Left on something with nothing to close goes up to what it is under.
	tree.Bindings().Handle(left)
	if got, _ := tree.Current(); got != "core" {
		t.Fatalf("left from a leaf left the cursor on %q", got)
	}
	// And left again closes it.
	tree.Bindings().Handle(left)
	if got := shape(tree); got != "core/README" {
		t.Fatalf("left on an open branch shows %q", got)
	}
	// A tree answers to the names as well as to the keys, which is what lets one be
	// driven from a menu or from a test that presses nothing.
	if !tree.Do(base.Toggle) || shape(tree) != "core/ grid/ term/README" {
		t.Fatalf("toggling shows %q", shape(tree))
	}
}

func TestATreeDrawsTheRowsThatFit(t *testing.T) {
	scenes := scenetest.For(t)

	tree := base.NewTree(base.TreeConfig[string]{Nodes: files()})
	tree.SetRow(func(v grid.View, _ int, row base.Shown[string], selected bool) {
		mark := " "
		if selected {
			mark = ">"
		}
		v.Text(0, 0, mark+strings.Repeat(" ", row.Depth)+row.Item, grid.Style{})
	})
	tree.Open(0)
	rows := scenes.Paint(10, 3, tree)
	gridtest.RequireRows(t, rows, []string{">core.....", "  grid....", "  term...."})
	if tree.HeightForWidth(10) != 4 {
		t.Fatalf("a tree showing four rows asked for %d", tree.HeightForWidth(10))
	}
}
