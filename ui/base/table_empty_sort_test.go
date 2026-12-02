package base_test

import (
	"cmp"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
)

func TestTableOwnsRowsAcrossSortAndReplacement(t *testing.T) {
	table := base.NewTable(base.TableConfig[int]{})
	table.SetSortColumns(func(int) func(int, int) int { return cmp.Compare[int] })
	for _, sorted := range []bool{false, true} {
		if sorted {
			table.SetSort(base.SortOrder{})
		}
		for _, source := range [][]int{{3}, {3, 1, 2}} {
			want := slices.Clone(source)
			table.SetItems(source)
			if !slices.Equal(source, want) {
				t.Fatalf("sorted=%t: input mutated during replacement", sorted)
			}
			source[0] = 99
			if sorted {
				slices.Sort(want)
			}
			if got := table.Items(); !slices.Equal(got, want) {
				t.Fatalf("sorted=%t: got %v after reusing input, want %v", sorted, got, want)
			}
		}
	}
}

// A sort chosen before rows arrive used to be dropped, although an order that
// survives emptying the table already applied to later rows.
func TestAnEmptyTableKeepsTheSortItIsGiven(t *testing.T) {
	table := base.NewTable(base.TableConfig[int]{})
	table.SetSortColumns(func(int) func(a, b int) int { return cmp.Compare[int] })
	if !table.SetSort(base.SortOrder{Descending: true}) {
		t.Fatal("an empty table refused a sort")
	}
	if order, ok := table.Sorted(); !ok || !order.Descending {
		t.Fatal("the sort was not recorded")
	}
	table.SetItems([]int{1, 3, 2})
	if got := table.Items(); !slices.Equal(got, []int{3, 2, 1}) {
		t.Fatalf("items = %v, want them in the recorded order", got)
	}
}
