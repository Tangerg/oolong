package base_test

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

// record has two columns, so a test can sort by either.
type record struct {
	name string
	size int
}

func table(items ...record) *base.List[record] {
	return base.NewList(base.ListConfig[record]{
		Items: items, Text: func(r record) string { return r.name },
		SortColumns: []func(a, b record) int{
			func(a, b record) int { return cmp.Compare(a.name, b.name) },
			func(a, b record) int { return cmp.Compare(a.size, b.size) },
		},
	})
}

func greek() *base.List[record] {
	return table(record{"gamma", 2}, record{"alpha", 30}, record{"beta", 1})
}

func numbers(compare func(a, b int) int, items ...int) *base.List[int] {
	return base.NewList(base.ListConfig[int]{Items: items, SortColumns: []func(a, b int) int{compare}})
}

func rowNames(list *base.List[record]) string {
	shown := make([]string, 0, list.Shown())
	for _, r := range shownItems(list) {
		shown = append(shown, r.name)
	}
	return strings.Join(shown, " ")
}

func TestRowsAreOrderedByTheColumnTheyWereAsked(t *testing.T) {
	list := greek()
	if got := rowNames(list); got != "gamma alpha beta" {
		t.Fatalf("rows nobody sorted are %q", got)
	}
	list.SortBy(0)
	if got := rowNames(list); got != "alpha beta gamma" {
		t.Fatalf("sorted by name they are %q", got)
	}
	// The same column again turns it round, which is what pressing a header twice
	// means.
	list.SortBy(0)
	if got := rowNames(list); got != "gamma beta alpha" {
		t.Fatalf("sorted the other way they are %q", got)
	}
	if order, ok := list.Sorted(); !ok || order != (base.SortOrder{Descending: true}) {
		t.Fatalf("the list says it is sorted by %+v, at all %v", order, ok)
	}
	list.SortBy(1)
	if got := rowNames(list); got != "beta gamma alpha" {
		t.Fatalf("sorted by size they are %q", got)
	}
}

// Clearing a sort used to forget the order without undoing it: the rows stayed where the
// last comparison had put them, because sorting had overwritten the caller's order.
func TestClearingASortBringsBackTheCallersOrder(t *testing.T) {
	list := greek()
	if list.ClearSort() {
		t.Fatal("clearing a sort nobody asked for reported a change")
	}
	list.Select(1)
	list.SortBy(1)
	list.SortBy(0)
	if !list.ClearSort() || rowNames(list) != "gamma alpha beta" {
		t.Fatalf("rows after clearing the sort are %q", rowNames(list))
	}
	if order, sorted := list.Sorted(); sorted {
		t.Fatalf("a list that gave up its order still reports %+v", order)
	}
	if got, _ := list.Current(); got.name != "alpha" || list.Selected() != 1 {
		t.Fatalf("clearing the sort moved the cursor to %q on row %d", got.name, list.Selected())
	}
}

func TestTheCursorStaysOnItsItemThroughASort(t *testing.T) {
	// Following it by row would land on whatever moved into that position, which is
	// how a reader acts on the wrong item.
	list := greek()
	list.Select(2)
	list.SortBy(0)
	if got, _ := list.Current(); got.name != "beta" {
		t.Fatalf("after sorting the cursor is on %q", got.name)
	}
}

func TestASortAppliesToTheItemsThatFollowIt(t *testing.T) {
	// Items refreshed while they are being read must not jump back into the order they
	// happened to arrive in.
	for _, list := range []*base.List[record]{greek(), table()} {
		if !list.SetSort(base.SortOrder{Descending: true}) {
			t.Fatal("the list refused a sort")
		}
		replacement := []record{{"charlie", 8}, {"delta", 9}, {"alpha", 7}}
		list.SetItems(replacement)
		if replacement[0].name != "charlie" {
			t.Fatalf("sorting changed the caller's items: %v", replacement)
		}
		replacement[1].name = "caller edit"
		if got := rowNames(list); got != "delta charlie alpha" {
			t.Fatalf("the replaced rows are %q", got)
		}
		if order, ok := list.Sorted(); !ok || !order.Descending {
			t.Fatalf("the order was lost when the items were replaced: %+v %t", order, ok)
		}
	}
}

func TestASortOrdersWhatThePatternLeaves(t *testing.T) {
	list := table(record{"write", 1}, record{"read", 1}, record{"run", 0}, record{"rewire", 5})
	list.SetPattern("r")
	list.SortBy(1)
	// Items of one size keep the order the pattern ranked them in, not the caller's.
	if got := rowNames(list); got != "run read write rewire" {
		t.Fatalf("sorted matches are %q", got)
	}
	list.SetPattern("re")
	if got := rowNames(list); got != "read write rewire" {
		t.Fatalf("a new pattern lost the sort: %q", got)
	}
	list.ClearSort()
	if got := rowNames(list); got != "read rewire write" {
		t.Fatalf("without the sort the matches are %q, want the best first", got)
	}
}

// scrambled are the numbers below 10,000 in an order that no sort gives them.
func scrambled() []int {
	items := make([]int, 10_000)
	for i := range items {
		items[i] = i * 7919 % len(items)
	}
	return items
}

func BenchmarkTurnASort(b *testing.B) {
	list := numbers(cmp.Compare, scrambled()...)
	list.SortBy(0)
	b.ReportAllocs()
	for b.Loop() {
		list.SortBy(0)
	}
}

func TestASortTurnedRoundIsTheOneAskedForAfresh(t *testing.T) {
	items := []record{{"a1", 2}, {"b", 1}, {"a2", 1}, {"a3", 2}, {"a4", 1}, {"a5", 3}, {"a6", 2}}
	for _, pattern := range []string{"", "a"} {
		list, afresh := table(items...), table(items...)
		list.SetPattern(pattern)
		afresh.SetPattern(pattern)
		list.SortBy(1)
		list.Select(2)
		under, _ := list.Current()
		for _, descending := range []bool{true, false} {
			list.SortBy(1)
			afresh.ClearSort()
			afresh.SetSort(base.SortOrder{Column: 1, Descending: descending})
			if got, _ := list.Current(); rowNames(list) != rowNames(afresh) || got != under {
				t.Fatalf("pattern %q, descending = %t: %q with the cursor on %+v, want %q with it on %+v",
					pattern, descending, rowNames(list), got, rowNames(afresh), under)
			}
		}
	}
}

func TestTurningASortRoundDoesNotSortAgain(t *testing.T) {
	compared := 0
	list := numbers(func(a, b int) int { compared++; return cmp.Compare(a, b) }, scrambled()...)
	list.SortBy(0)
	compared = 0
	if list.SortBy(0); compared >= list.Shown() {
		t.Fatalf("%d comparisons for %d rows that were in order already", compared, list.Shown())
	}
}

func TestAListWithNothingToCompareCannotBeSorted(t *testing.T) {
	// Items that arrive in an order that means something — a log, a queue — are left
	// exactly as they came.
	list := base.NewList(base.ListConfig[int]{Items: []int{2, 1}})
	if list.SortBy(0) || !slices.Equal(shownItems(list), []int{2, 1}) {
		t.Fatalf("a list with no columns sorted itself: %v", shownItems(list))
	}
}

func TestSortAvailabilityComesFromTheColumns(t *testing.T) {
	comparisons := 0
	list := base.NewList(base.ListConfig[int]{Items: []int{2, 1}, SortColumns: []func(a, b int) int{
		func(a, b int) int { comparisons++; return cmp.Compare(a, b) },
		nil,
	}})
	root := scenetest.For(t).Mount(list)
	for _, column := range []int{-1, 1, 2} {
		order := base.SortOrder{Column: column}
		if list.SetSort(order) {
			t.Fatalf("unsupported column %d changed the order", column)
		}
		result, err := root.Invoke(t.Context(), list.Element().Target(), base.ActionSort, order)
		if !errors.Is(err, scene.ErrUnavailable) || result.State != scene.Unchanged {
			t.Fatalf("column %d: result=%+v error=%v", column, result, err)
		}
	}
	if comparisons != 0 || !slices.Equal(shownItems(list), []int{2, 1}) {
		t.Fatal("an unsupported column reached a comparison")
	}
	result, err := root.Invoke(t.Context(), list.Element().Target(), base.ActionSort, base.SortOrder{})
	if err != nil || result.State != scene.Applied || !slices.Equal(shownItems(list), []int{1, 2}) {
		t.Fatalf("supported column: %+v, %v, rows=%v", result, err, shownItems(list))
	}
	result, err = root.Invoke(t.Context(), list.Element().Target(), base.ActionClearSort, nil)
	if err != nil || result.State != scene.Applied || !slices.Equal(shownItems(list), []int{2, 1}) {
		t.Fatalf("clear sort: %+v, %v, rows=%v", result, err, shownItems(list))
	}
}

func TestAFailedComparisonLeavesThePublishedOrderIntact(t *testing.T) {
	for _, operation := range []string{"first sort", "reverse", "items"} {
		t.Run(operation, func(t *testing.T) {
			fail := false
			list := numbers(func(a, b int) int {
				if fail {
					panic("comparison failed")
				}
				return cmp.Compare(a, b)
			}, 3, 1, 2)
			if operation != "first sort" {
				list.SortBy(0)
			}
			list.Select(1)
			before := shownItems(list)
			order, sorted := list.Sorted()
			fail = true
			failure := configurationFailure(func() {
				if operation == "items" {
					list.SetItems([]int{9, 7, 8})
				} else {
					list.SortBy(0)
				}
			})
			gotOrder, gotSorted := list.Sorted()
			if failure != "comparison failed" || !slices.Equal(shownItems(list), before) || list.Selected() != 1 || gotOrder != order || gotSorted != sorted {
				t.Fatalf("failed operation (%v) changed publication: rows=%v cursor=%d order=%+v sorted=%t",
					failure, shownItems(list), list.Selected(), gotOrder, gotSorted)
			}
			fail = false
			list.SortBy(0)
			want := []int{3, 2, 1}
			if !sorted {
				want = []int{1, 2, 3}
			}
			if !slices.Equal(shownItems(list), want) {
				t.Fatalf("retry rows = %v, want %v", shownItems(list), want)
			}
		})
	}
}

func TestAComparisonCannotReplaceItsOwnInputs(t *testing.T) {
	for _, operation := range []string{"items", "sort", "clear"} {
		t.Run(operation, func(t *testing.T) {
			var list *base.List[int]
			entered := false
			list = numbers(func(a, b int) int {
				if !entered {
					entered = true
					switch operation {
					case "items":
						list.SetItems([]int{6, 5, 4})
					case "sort":
						list.SetSort(base.SortOrder{Descending: true})
					case "clear":
						list.ClearSort()
					}
				}
				return cmp.Compare(a, b)
			}, 3, 1, 2)
			if configurationFailure(func() { list.SortBy(0) }) == nil {
				t.Error("a comparison changed the inputs it was comparing")
			}
			if _, sorted := list.Sorted(); sorted || !slices.Equal(shownItems(list), []int{3, 1, 2}) {
				t.Fatalf("interrupted comparison changed rows or order: %v sorted=%t", shownItems(list), sorted)
			}
			list.SortBy(0)
			if !slices.Equal(shownItems(list), []int{1, 2, 3}) {
				t.Fatalf("list could not sort after interruption: %v", shownItems(list))
			}
		})
	}
}

func TestAComparisonReadsTheLastCompleteOrder(t *testing.T) {
	var list *base.List[int]
	checking := false
	list = numbers(func(a, b int) int {
		if checking {
			order, sorted := list.Sorted()
			if !sorted || order.Descending || !slices.Equal(shownItems(list), []int{1, 2, 3}) {
				t.Fatal("comparison observed partial ordering publication")
			}
		}
		return cmp.Compare(a, b)
	}, 3, 1, 2)
	list.SortBy(0)
	checking = true
	list.SortBy(0)
}
