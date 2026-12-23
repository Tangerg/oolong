package base_test

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

// row is a table row of two columns, so a test can sort by either.
type row struct {
	name string
	size int
}

func table() *base.Table[row] {
	t := base.NewTable(base.ListConfig[row]{})
	t.SetSortColumns(func(column int) func(row, row) int {
		switch column {
		case 0:
			return func(a, b row) int { return cmp.Compare(a.name, b.name) }
		case 1:
			return func(a, b row) int { return cmp.Compare(a.size, b.size) }
		default:
			return nil
		}
	})
	t.SetItems([]row{{"gamma", 2}, {"alpha", 30}, {"beta", 1}})
	return t
}

func TestChangingTheComparisonKeepsTheReportedOrderTrue(t *testing.T) {
	tbl := table()
	tbl.SortBy(0)
	tbl.SetSortColumns(singleSortColumn(func(a, b row) int { return cmp.Compare(a.size, b.size) }))
	if got := ordered(tbl); got != "beta gamma alpha" {
		t.Fatalf("rows after changing the comparison are %q", got)
	}
	if order, ok := tbl.Sorted(); !ok || order != (base.SortOrder{}) {
		t.Fatalf("table reports order %+v, sorted %v", order, ok)
	}

	tbl.SetSortColumns(nil)
	if _, ok := tbl.Sorted(); ok {
		t.Fatal("table without a comparison still reports a sorted order")
	}
}

func ordered(t *base.Table[row]) string {
	out := make([]string, 0, t.Len())
	for _, r := range t.Items() {
		out = append(out, r.name)
	}
	return strings.Join(out, " ")
}

func TestATableIsOrderedByTheColumnItWasAsked(t *testing.T) {
	tbl := table()
	if got := ordered(tbl); got != "gamma alpha beta" {
		t.Fatalf("rows nobody sorted are %q", got)
	}
	tbl.SortBy(0)
	if got := ordered(tbl); got != "alpha beta gamma" {
		t.Fatalf("sorted by name they are %q", got)
	}
	// The same column again turns it round, which is what pressing a header twice
	// means.
	tbl.SortBy(0)
	if got := ordered(tbl); got != "gamma beta alpha" {
		t.Fatalf("sorted the other way they are %q", got)
	}
	if order, ok := tbl.Sorted(); !ok || order != (base.SortOrder{Descending: true}) {
		t.Fatalf("the table says it is sorted by %+v, at all %v", order, ok)
	}
	tbl.SortBy(1)
	if got := ordered(tbl); got != "beta gamma alpha" {
		t.Fatalf("sorted by size they are %q", got)
	}
}

func TestTheCursorStaysOnTheRowItWasOnThroughASort(t *testing.T) {
	scenes := scenetest.For(t)

	// Following it by index would land on whatever moved into that position, which is
	// how a reader acts on the wrong row.
	tbl := table()
	scenes.Paint(20, 3, tbl)
	tbl.Select(2) // beta
	tbl.SortBy(0)
	if got, _ := tbl.Current(); got.name != "beta" {
		t.Fatalf("after sorting the cursor is on %q", got.name)
	}
}

func TestReplacingTheRowsKeepsTheOrder(t *testing.T) {
	// A table refreshed while it is being read must not jump back into the order the
	// rows happened to arrive in — and it is the list's own method that does it, so
	// there is no second way to set the rows that forgets.
	tbl := table()
	tbl.SortBy(0)
	replacement := []row{{"delta", 9}, {"charlie", 8}}
	tbl.SetItems(replacement)
	if replacement[0].name != "delta" {
		t.Fatalf("sorting changed caller rows: %v", replacement)
	}
	replacement[1].name = "caller edit"
	if got := ordered(tbl); got != "charlie delta" {
		t.Fatalf("the replaced rows are %q", got)
	}

	// Until the order is given up, which is what a caller does when the rows arrive
	// in an order that means something.
	tbl.ClearSort()
	replacement[1].name = "charlie"
	tbl.SetItems(replacement)
	replacement[0].name = "caller edit"
	if got := ordered(tbl); got != "delta charlie" {
		t.Fatalf("after giving up the order the rows are %q", got)
	}
	if _, ok := tbl.Sorted(); ok {
		t.Error("a table that gave up its order still says it has one")
	}
}

func TestATableWithNoComparisonCannotBeSorted(t *testing.T) {
	// Rows that arrive in an order that means something — a log, a queue — are left
	// exactly as they came.
	tbl := base.NewTable(base.ListConfig[row]{})
	tbl.SetItems([]row{{"b", 1}, {"a", 2}})
	if tbl.SortBy(0) {
		t.Fatal("a table with nothing to compare with sorted itself")
	}
	if got := ordered(tbl); got != "b a" {
		t.Fatalf("the rows are %q", got)
	}
}

func TestATableIsConfiguredBeforeItIsAsked(t *testing.T) {
	// The table's fields own what wrapping means and the list works from a copy of
	// them. Copying at the operations thought to need it left cursor movement out,
	// so a table told to wrap did not wrap until something had drawn it — and what
	// had drawn it is not something a caller moving a cursor knows about.
	table := base.NewTable(base.ListConfig[int]{})
	table.SetItems([]int{1, 2})
	table.Select(1)
	table.SetWrap(true)

	table.Move(1)
	if got := table.Selected(); got != 0 {
		t.Fatalf("selected %d after moving past the last row, want it wrapped to the first", got)
	}
}

func TestATablesRowsCanOnlyBeReplacedThroughTheTable(t *testing.T) {
	// The order is the table's, so replacing the rows has to be the table's too. An
	// embedded list gave every caller a second way in, and a caller who took it left
	// the header saying the rows were sorted by a column they were no longer in the
	// order of.
	table := base.NewTable(base.ListConfig[string]{})
	table.SetSortColumns(singleSortColumn(strings.Compare))
	table.SetItems([]string{"pear", "apple", "fig"})
	table.SortBy(0)
	if got := table.Items(); !slices.Equal(got, []string{"apple", "fig", "pear"}) {
		t.Fatalf("sorted rows = %v", got)
	}

	table.SetItems([]string{"plum", "cherry"})
	if order, sorted := table.Sorted(); !sorted || order != (base.SortOrder{}) {
		t.Fatalf("the order was lost when the rows were replaced: %+v %t", order, sorted)
	}
	if got := table.Items(); !slices.Equal(got, []string{"cherry", "plum"}) {
		t.Fatalf("replaced rows = %v, want them in the order the header says", got)
	}
}

func singleSortColumn[T any](compare func(T, T) int) func(int) func(T, T) int {
	return func(column int) func(T, T) int {
		if column != 0 {
			return nil
		}
		return compare
	}
}
