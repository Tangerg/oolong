package base_test

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func BenchmarkTreeToggleBranch(b *testing.B) {
	for _, roots := range []int{128, 8_192} {
		b.Run(fmt.Sprintf("roots=%d", roots), func(b *testing.B) {
			at := roots / 2
			tree := base.NewTree(base.TreeConfig[int]{
				Items: slices.Concat(make([]int, at+1), slices.Repeat([]int{1}, 32), make([]int, roots-at-1)),
				Depth: func(level int) int { return level },
			})
			b.ReportAllocs()
			for b.Loop() {
				tree.Open(at)
				tree.Close(at)
			}
			if tree.Shown() != roots {
				b.Fatalf("a closed tree shows %d rows, want %d", tree.Shown(), roots)
			}
		})
	}
}

func files() []string { return []string{"core", " grid", " term", "  pty", "README"} }

// shape is what a tree shows, each name as far in as it is deep.
func shape(t *base.Tree[string]) string {
	rows := make([]string, t.Shown())
	for i := range rows {
		row, _ := t.RowAt(i)
		rows[i] = strings.Repeat(" ", row.Depth) + row.Text
	}
	return strings.Join(rows, "/")
}

func TestATreeShowsWhatHasBeenOpened(t *testing.T) {
	tree := base.NewTree(outline(files()...))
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
	for _, row := range []int{-1, 1, 4, 5} {
		if tree.Open(row) || tree.Close(row) {
			t.Fatalf("row %d, which is no branch, was opened or closed", row)
		}
	}
}

// What an item is under follows from its depth alone, so numbers that skip levels or
// start anywhere still describe a tree and cannot describe a cycle.
func TestDepthsNeedOnlyBeComparable(t *testing.T) {
	type item struct {
		name  string
		depth int
	}
	tree := base.NewTree(base.TreeConfig[item]{
		Items: []item{{"a", 7}, {"b", 9}, {"c", 8}, {"d", math.MinInt}, {"e", math.MaxInt}},
		Text:  func(i item) string { return i.name },
		Depth: func(i item) int { return i.depth },
	})
	tree.Open(0)
	tree.Open(3)
	var got []string
	for i := range tree.Shown() {
		row, _ := tree.RowAt(i)
		got = append(got, fmt.Sprintf("%s%d", row.Text, row.Depth))
	}
	if want := []string{"a0", "b1", "c1", "d0", "e1"}; !slices.Equal(got, want) {
		t.Fatalf("depths %v, want %v", got, want)
	}
}

// A tree used to keep what was open, and the cursor, at a position: an item arriving
// above them handed both to whichever item moved into it.
func TestARefreshedTreeKeepsItsShapeAndItsCursorOnTheirItems(t *testing.T) {
	tree := base.NewTree(outline("a", " a1", "b", " b1"))
	tree.Select(1)
	tree.Open(1)
	tree.SetItems([]string{"new", " new1", "a", " a1", "b", " b0", " b1"})
	if got := shape(tree); got != "new/a/b/ b0/ b1" {
		t.Fatalf("after an item arrived above it the tree shows %q", got)
	}
	if got, _ := tree.Current(); got != "b" {
		t.Fatalf("the refresh moved the cursor to %q", got)
	}
	tree.SetItems([]string{"b", " b1"})
	if got, _ := tree.Current(); got != "b" || shape(tree) != "b/ b1" {
		t.Fatalf("the refresh left the cursor on %q in %q", got, shape(tree))
	}
}

func TestATreeWithoutKeysKeepsItsShapeByPlace(t *testing.T) {
	config := outline(files()...)
	config.Key = nil
	tree := base.NewTree(config)
	tree.Open(0)
	tree.SetItems(files())
	if got := shape(tree); got != "core/ grid/ term/README" {
		t.Fatalf("after the same items came again the tree shows %q", got)
	}
}

func TestTreeRefreshPreservesHiddenBranchesWithoutRevivingRemovedOnes(t *testing.T) {
	tree := base.NewTree(outline(files()...))
	tree.Open(0)
	tree.Open(2)
	tree.Close(0)
	tree.SetItems(files())
	tree.Open(0)
	if got := shape(tree); got != "core/ grid/ term/  pty/README" {
		t.Fatalf("refresh lost a hidden open branch: %q", got)
	}

	// An item that no longer has anything under it has nothing open either, should it
	// become a branch again.
	tree.SetItems([]string{"core", "leaf"})
	tree.SetItems(files())
	if got := shape(tree); got != "core/README" {
		t.Fatalf("replacement revived a removed branch: %q", got)
	}
	tree.Open(0)
	if got := shape(tree); got != "core/ grid/ term/README" {
		t.Fatalf("replacement revived a removed descendant: %q", got)
	}
}

func TestARefreshThatHidesTheCursorsItemLeavesItOnTheBranchAroundIt(t *testing.T) {
	tree := base.NewTree(outline("core", "pty", "README"))
	tree.Select(1)
	tree.SetItems([]string{"README", "core", " grid", " term", "  pty"})
	if got, _ := tree.Current(); got != "core" {
		t.Fatalf("the cursor is on %q, want the branch its item went into", got)
	}
}

func TestATreeOwnsItsItemsAndReturnsSnapshots(t *testing.T) {
	items := files()
	tree := base.NewTree(outline(items...))
	items[1] = "changed outside"
	snapshot := tree.Items()
	snapshot[2] = "changed snapshot"
	if got := tree.Items(); !slices.Equal(got, files()) {
		t.Fatalf("a caller's slice changed the tree to %q", got)
	}
	before, _ := tree.RowAt(0)
	tree.Open(0)
	if after, _ := tree.RowAt(0); before.Open || !after.Open || !after.Selected {
		t.Fatalf("opening a branch changed the row read before it: before=%+v after=%+v", before, after)
	}
	if row, ok := tree.RowAt(tree.Shown()); ok {
		t.Fatalf("a row past the last is %+v", row)
	}
}

func TestTreeTraversesDeepHierarchies(t *testing.T) {
	const depth = 32_768
	items := make([]int, depth)
	for level := range items {
		items[level] = level
	}
	tree := base.NewTree(base.TreeConfig[int]{Items: items, Depth: func(level int) int { return level }})
	for at := range depth - 1 {
		if !tree.Open(at) {
			t.Fatalf("could not open level %d", at)
		}
	}
	// Refresh exercises the full projection of a hierarchy already open to its leaves.
	tree.SetItems(items)
	if last, ok := tree.RowAt(depth - 1); tree.Shown() != depth || !ok || last.Depth != depth-1 || last.Item != depth-1 {
		t.Fatalf("deep refresh shows %d rows ending in %+v; want %d nested levels", tree.Shown(), last, depth)
	}
}

func TestTheArrowsMoveThroughATreeTheWayATreeMoves(t *testing.T) {
	scenes := scenetest.For(t)

	tree := base.NewTree(outline(files()...))
	scenes.Paint(12, 6, tree)

	right := input.Key{Code: input.Right}
	left := input.Key{Code: input.Left}

	// Right opens; right again steps into what was opened.
	tree.Bindings().Handle(right)
	tree.Bindings().Handle(right)
	if got, _ := tree.Current(); got != " grid" {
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
	if tree.Bindings().Handle(left) {
		t.Fatal("left at the top, with nothing to close, was kept from the container")
	}
	// A tree answers to the names as well as to the keys, which is what lets one be
	// driven from a menu or from a test that presses nothing.
	if !tree.Do(base.Toggle) || shape(tree) != "core/ grid/ term/README" {
		t.Fatalf("toggling shows %q", shape(tree))
	}
}

func TestATreeDrawsTheRowsThatFit(t *testing.T) {
	scenes := scenetest.For(t)

	tree := base.NewTree(outline(files()...))
	tree.SetRow(func(v base.RowView, row base.Row[string]) {
		mark := " "
		if row.Selected {
			mark = ">"
		}
		v.Text(0, 0, mark+strings.Repeat(" ", row.Depth)+row.Text, grid.Style{})
	})
	tree.Open(0)
	rows := scenes.Paint(10, 3, tree)
	gridtest.RequireRows(t, rows, []string{">core.....", "  grid....", "  term...."})
	if tree.HeightForWidth(10) != 4 {
		t.Fatalf("a tree showing four rows asked for %d", tree.HeightForWidth(10))
	}
}

func TestATreesOwnRowsAlignWhateverHasNothingUnderIt(t *testing.T) {
	scenes := scenetest.For(t)
	tree := base.NewTree(outline(files()...))
	tree.Element().SetPaint(func(frame scene.Frame) {
		tree.DrawWith(frame, base.Look{Expanded: "v", Collapsed: ">", Ellipsis: "~"})
	})
	tree.Open(0)
	gridtest.RequireRows(t, scenes.Paint(9, 4, tree), []string{"v.core...", "....grid.", "..>.term.", "..README."})

	// A narrow tree still says there is more to the right, and never starts a row
	// beyond its edge.
	tree.Open(2)
	gridtest.RequireRows(t, scenes.Paint(5, 5, tree), []string{"v.co~", "....~", "..v.~", ".....", "..RE~"})
	gridtest.RequireRows(t, scenes.Paint(3, 5, tree), []string{"v.~", "...", "..v", "...", "..~"})
}

// activating returns a tree and the names of the items it was asked to open.
func activating(items ...string) (*base.Tree[string], *[]string) {
	var opened []string
	config := outline(items...)
	config.Act = func(_ context.Context, item string, action keymap.Action) (scene.ActionState, error) {
		if action != base.Activate {
			return scene.Unchanged, scene.ErrUnavailable
		}
		opened = append(opened, strings.TrimSpace(item))
		return scene.Applied, nil
	}
	return base.NewTree(config), &opened
}

// Enter on a file did nothing at all: a tree could be walked, and what it led to could
// not be opened with the key that opens everything else.
func TestATreeActivatesItsItemsAndItsMarksOpenBranches(t *testing.T) {
	tree, opened := activating(files()...)
	tree.Element().SetPaint(func(frame scene.Frame) { tree.DrawWith(frame, base.Look{Expanded: "v", Collapsed: ">"}) })
	root := scenetest.For(t).Mount(tree)
	draw := func() { root.Draw(grid.NewSurface(12, 5).View()) }
	click := func(x, y int) {
		root.Handle(regionPress(x, y))
		root.Handle(regionRelease(x, y))
		draw()
	}
	draw()

	click(0, 0)
	if got := shape(tree); got != "core/ grid/ term/README" || len(*opened) != 0 {
		t.Fatalf("a click on the mark shows %q and activated %q", got, *opened)
	}
	click(4, 1)
	click(3, 0)
	if got := shape(tree); got != "core/ grid/ term/README" || !slices.Equal(*opened, []string{"grid", "core"}) {
		t.Fatalf("clicks on two names show %q and activated %q", got, *opened)
	}
	tree.Select(3)
	draw()
	if !root.Handle(input.Key{Code: input.Enter}) || !slices.Equal(*opened, []string{"grid", "core", "README"}) {
		t.Fatalf("Enter on a leaf activated %q", *opened)
	}
	click(0, 0)
	if got := shape(tree); got != "core/README" {
		t.Fatalf("a second click on the mark shows %q", got)
	}
	// The press closed the branch under it, so its release is over another row by then.
	root.Handle(regionPress(0, 0))
	root.Handle(input.Mouse{Pos: image.Pt(4, 0), Action: input.MouseDrag, Button: input.ButtonLeft})
	root.Handle(regionRelease(4, 0))
	if got := shape(tree); got != "core/README" || len(*opened) != 3 {
		t.Fatalf("a press dragged from the mark to the name shows %q and activated %q", got, *opened)
	}
}
