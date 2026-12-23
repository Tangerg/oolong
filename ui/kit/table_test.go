package kit_test

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

func BenchmarkDirectTablePaint(b *testing.B) {
	columns := make([]kit.Column, 12)
	for i := range columns {
		columns[i].Title = "Column " + strconv.Itoa(i+1)
	}
	value := kit.LabelCell(kit.Label{Text: "value"})
	table := kit.Table{Columns: columns, Header: true, Rows: 4, Cell: func(int, int) kit.Cell { return value }}
	view := grid.NewSurface(120, 5).View()
	b.ReportAllocs()
	for b.Loop() {
		table.Draw(view)
	}
}

func TestTableColumnWidthsFillTheSpaceExactly(t *testing.T) {
	// The right edge has to line up with whatever is drawn beside it.
	table := kit.Table{Columns: []kit.Column{
		{Size: layout.Fixed(6)}, {Size: layout.Flex(1)}, {Size: layout.Flex(2)},
	}, Gap: 1}
	widths := table.Layout(30).Widths()
	total := widths[0] + widths[1] + widths[2] + 2
	if total != 30 {
		t.Fatalf("widths %v plus gaps add up to %d, want 30", widths, total)
	}
	if widths[0] != 6 {
		t.Fatalf("fixed column = %d, want 6", widths[0])
	}
	if widths[2] <= widths[1] {
		t.Fatalf("widths %v, want the larger share wider", widths)
	}
}

func TestTableMeasureNormalizesInvalidRowCounts(t *testing.T) {
	if got := (kit.Table{Rows: -3}).HeightForWidth(10); got != 0 {
		t.Fatalf("negative rows measured %d, want 0", got)
	}
	if got := (kit.Table{Rows: -3, Header: true}).HeightForWidth(10); got != 1 {
		t.Fatalf("header over negative rows measured %d, want 1", got)
	}
}

func TestTableLayoutOwnsTheColumnDefinitionItMeasured(t *testing.T) {
	columns := []kit.Column{{Title: "old", Size: layout.Fixed(4)}}
	tableLayout := (kit.Table{Columns: columns}).Layout(6)
	columns[0].Title = "new"
	columns[0].Size = layout.Fixed(1)

	surface := grid.NewSurface(6, 1)
	tableLayout.Titles(surface.View())
	var rendered strings.Builder
	for x := range 6 {
		rendered.WriteString(gridtest.CellAt(surface, x, 0).Content())
	}
	if got := rendered.String(); !strings.HasPrefix(got, "old") || strings.Contains(got, "new") {
		t.Fatalf("layout drew %q after its source columns changed", got)
	}
	if got := tableLayout.Widths(); len(got) != 1 || got[0] != 4 {
		t.Fatalf("layout widths after source mutation = %v, want [4]", got)
	}
}

func TestTableDrawsOnlyRowsInsideTheClip(t *testing.T) {
	var styled, painted []int
	table := kit.Table{
		Columns: []kit.Column{{Size: layout.Fixed(8)}},
		Rows:    100,
		RowStyle: func(row int) grid.Style {
			styled = append(styled, row)
			return grid.Style{}
		},
		Cell: func(row, _ int) kit.Cell {
			painted = append(painted, row)
			return kit.Cell{}
		},
	}
	surface := grid.NewSurface(8, 3)
	table.Draw(surface.View().Sub(grid.Area(0, -50, 8, 100)))

	want := []int{50, 51, 52}
	if !reflect.DeepEqual(styled, want) {
		t.Fatalf("styled rows = %v, want %v", styled, want)
	}
	if !reflect.DeepEqual(painted, want) {
		t.Fatalf("painted rows = %v, want %v", painted, want)
	}
	table.Draw(surface.View().Sub(grid.Area(0, -200, 8, 100)))
	if !reflect.DeepEqual(styled, want) || !reflect.DeepEqual(painted, want) {
		t.Fatal("a fully clipped table evaluated hidden rows")
	}
}

func TestTableFlexibleColumnsHaveAFloor(t *testing.T) {
	table := kit.Table{Columns: []kit.Column{
		{Size: layout.Fixed(8)}, {Size: layout.Flex(1).AtLeast(4)},
	}, Gap: 1}
	if widths := table.Layout(22).Widths(); widths[1] < 4 {
		t.Fatalf("widths %v, want the flexible column to keep its floor", widths)
	}

	// And keeps it only while there is room for it. A floor that was handed out
	// anyway would tell the column it had a width the view then clipped, which the
	// column cannot see and lays its cells out against.
	squeezed := kit.Table{Columns: []kit.Column{
		{Size: layout.Fixed(20)}, {Size: layout.Flex(1).AtLeast(4)},
	}, Gap: 1}
	widths := squeezed.Layout(22).Widths()
	if total := widths[0] + widths[1] + 1; total > 22 {
		t.Fatalf("widths %v and the gap come to %d, which is more than the table has", widths, total)
	}
}

func TestTableFitsAColumnToItsWidestCell(t *testing.T) {
	data := [][]string{{"a", "one"}, {"longest", "two"}}
	table := kit.Table{
		Columns: []kit.Column{{Title: "name", Size: layout.Measured(0, 0)}, {Title: "value"}},
		Rows:    len(data),
		Header:  true,
		Cell: func(row, column int) kit.Cell {
			return kit.LabelCell(kit.Label{Text: data[row][column], Ellipsis: "…"})
		},
	}

	layout := table.Layout(20)
	if got := layout.Widths(); !reflect.DeepEqual(got, []int{7, 12}) {
		t.Fatalf("widths = %v, want the first column fitted to %q", got, "longest")
	}
	gridtest.RequireRows(t, gridtest.Paint(20, 3, table.Draw), []string{
		"name....value.......",
		"a.......one.........",
		"longest.two.........",
	})
}

func TestTableCapsAContentFittedColumn(t *testing.T) {
	table := kit.Table{
		Columns: []kit.Column{{Size: layout.Measured(0, 5)}, {Size: layout.Flex(1)}},
		Rows:    1,
		Cell: func(_, column int) kit.Cell {
			return kit.LabelCell(kit.Label{Text: []string{"far too long", "rest"}[column], Ellipsis: "…"})
		},
	}
	if got := table.Layout(12).Widths(); !reflect.DeepEqual(got, []int{5, 6}) {
		t.Fatalf("widths = %v, want the fitted column capped at five", got)
	}
}

func TestTableFitMeasuresOnlyTheSortMarkItDraws(t *testing.T) {
	table := kit.Table{
		Columns: []kit.Column{{Title: "x", Size: layout.Measured(0, 0)}, {Size: layout.Flex(1)}},
		Sorted:  func() (base.SortOrder, bool) { return base.SortOrder{}, false },
		Theme:   kit.Theme{Glyphs: kit.Glyphs{Ascending: "very-wide", Descending: "also-wide"}},
	}
	if got := table.Layout(12).Widths(); !reflect.DeepEqual(got, []int{1, 10}) {
		t.Fatalf("widths = %v, want only the visible title measured", got)
	}

	table.Sorted = func() (base.SortOrder, bool) { return base.SortOrder{}, true }
	if got := table.Layout(20).Widths()[0]; got != len("xvery-wide") {
		t.Fatalf("sorted fitted width = %d, want the title and its visible mark", got)
	}
}

func TestTableDrawsHeaderAndRows(t *testing.T) {
	table := kit.Table{
		Columns: []kit.Column{{Title: "id", Size: layout.Fixed(4)}, {Title: "name"}},
		Rows:    2,
		Header:  true,
		Cell: func(row, col int) kit.Cell {
			data := [][]string{{"a1", "alpha"}, {"b2", "bravo"}}
			return kit.LabelCell(kit.Label{Text: data[row][col]})
		},
	}
	rows := gridtest.Paint(12, 3, func(v grid.View) { table.Draw(v) })
	gridtest.RequireRows(t, rows, []string{
		"id...name...",
		"a1...alpha..",
		"b2...bravo..",
	})
	if got := table.HeightForWidth(12); got != 3 {
		t.Fatalf("height = %d, want the rows plus the header", got)
	}
}

func TestTableCellsAreTruncatedToTheirColumn(t *testing.T) {
	table := kit.Table{
		Columns: []kit.Column{{Size: layout.Fixed(5)}, {}},
		Rows:    1,
		Cell: func(_, col int) kit.Cell {
			_ = col
			return kit.LabelCell(kit.Label{Text: "far too long", Ellipsis: "…"})
		},
	}
	rows := gridtest.Paint(12, 1, func(v grid.View) { table.Draw(v) })
	// Neither cell may spill into the other's column.
	if !strings.HasPrefix(rows[0], "far …") {
		t.Fatalf("row = %q, want the first cell truncated at its column", rows[0])
	}
}

func TestTableRowStyleBandsTheWholeRow(t *testing.T) {
	selected := grid.Style{BG: grid.RGBColor(40, 40, 40)}
	table := kit.Table{
		Columns: []kit.Column{{}},
		Rows:    2,
		RowStyle: func(row int) grid.Style {
			if row == 1 {
				return selected
			}
			return grid.Style{}
		},
		Cell: func(_, _ int) kit.Cell {
			return kit.LabelCell(kit.Label{Text: "x"})
		},
	}
	s := grid.NewSurface(6, 2)
	table.Draw(s.View())
	for x := range 6 {
		if got := gridtest.CellAt(s, x, 1).Style.BG; got != selected.BG {
			t.Fatalf("column %d of the banded row = %+v, want the row style across the whole row", x, got)
		}
	}
}

func TestAPressOnAHeadingSortsTheRowsUnderIt(t *testing.T) {
	// The two halves meeting: the geometry is the table's, the order is the rows',
	// and a press is turned into a column by the one that knows where the columns
	// went.
	rows := base.NewTable(base.ListConfig[[2]string]{})
	rows.SetSortColumns(func(column int) func([2]string, [2]string) int {
		if column < 0 || column >= len([2]string{}) {
			return nil
		}
		return func(a, b [2]string) int { return strings.Compare(a[column], b[column]) }
	})
	rows.SetItems([][2]string{{"b", "2"}, {"a", "1"}})

	view := kit.Table{
		Theme:   kit.Dark(kit.ASCII()),
		Columns: []kit.Column{{Title: "name"}, {Title: "size"}},
		Rows:    rows.Len(),
		Sorted:  rows.Sorted,
		Header:  true,
		Cell: func(row, column int) kit.Cell {
			item, _ := rows.At(row)
			return kit.LabelCell(kit.Label{Text: item[column]})
		},
	}

	columns := view.Layout(20)
	column, on := columns.ColumnAt(2)
	if !on || column != 0 {
		t.Fatalf("a press at column 2 landed on column %d, on a heading %v", column, on)
	}
	rows.SortBy(column)
	first, _ := rows.At(0)
	if first[0] != "a" {
		t.Fatalf("after sorting by the pressed column the first row is %q", first[0])
	}
	// And the heading says so, which is the only way a reader can tell an order from
	// a coincidence.
	if drawn := gridtest.Paint(20, 1, columns.Titles); !strings.Contains(drawn[0], "name^") {
		t.Fatalf("the heading reads %q, want the mark beside the sorted column", drawn[0])
	}
}
