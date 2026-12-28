package kit

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

type Column struct {
	// Title is the heading. A table without titles has no heading row.
	Title string
	Align layout.Align
	// Size is the width. The zero value means layout.Flex(1), an equal share of the
	// remaining space.
	Size layout.Sizing
}

// Cell is what a table cell draws, and the width it asks for but may not get.
type Cell struct {
	Preferred int
	// Paint must only draw on view.
	Paint func(view grid.View, rowStyle grid.Style)
}

// LabelCell draws a label in a cell, with the style of the row below that of the label. It
// panics for an invalid alignment.
func LabelCell(label Label) Cell {
	if err := label.Align.Validate(); err != nil {
		panic(err)
	}
	style := label.Style
	return Cell{
		Preferred: text.Width(label.Text),
		Paint: func(view grid.View, rowStyle grid.Style) {
			shown := label
			shown.Style = rowStyle.Merge(style)
			shown.Draw(view)
		},
	}
}

func (Cell) HeightForWidth(int) int { return 1 }

func (c Cell) Draw(view grid.View, rowStyle grid.Style) {
	if c.Paint != nil {
		c.Paint(view, rowStyle)
	}
}

// Table lays out rows of cells in columns. The caller keeps the data. [DataTable] adds a
// cursor, scrolling and sorting.
type Table struct {
	Theme   Theme
	Columns []Column
	Rows    int
	// Cell returns a cell, for example from [LabelCell]. A cell that draws itself gets the
	// style of the row, such as a selection, and should build on it. Cell may be called
	// many times and must be pure.
	Cell func(row, column int) Cell
	// Gap is the space between columns. Zero means one.
	Gap int
	// Sorted returns the order of the rows, if there is one, to be marked in the title. It
	// must be pure.
	Sorted func() (base.SortOrder, bool)
	// RowStyle returns the style of a whole row, such as a selected one. It must be pure.
	RowStyle func(row int) grid.Style
}

// TableLayout is the widths of the columns. It is measured once, because finding the widest
// cell visits every row.
type TableLayout struct {
	table Table
	boxes []image.Rectangle
}

// Layout panics for an invalid alignment.
func (t Table) Layout(width int) TableLayout {
	if err := t.validate(); err != nil {
		panic(err)
	}
	t.Columns = slices.Clone(t.Columns)
	for i := range t.Columns {
		t.Columns[i].Title = strings.Clone(t.Columns[i].Title)
	}
	return t.layout(width)
}

func headingRows(columns []Column) int {
	if slices.ContainsFunc(columns, func(c Column) bool { return c.Title != "" }) {
		return 1
	}
	return 0
}

func (t Table) layout(width int) TableLayout {
	boxes := t.flow().Rects(image.Pt(max(width, 0), 1), t.slots())
	return TableLayout{table: t, boxes: boxes}
}

func (t Table) validate() error {
	for i, column := range t.Columns {
		if err := column.Align.Validate(); err != nil {
			return fmt.Errorf("kit: table column %d: %w", i, err)
		}
	}
	return nil
}

func (l TableLayout) Widths() []int {
	widths := make([]int, len(l.boxes))
	for i, box := range l.boxes {
		widths[i] = box.Dx()
	}
	return widths
}

// slots gives a column without a Size an equal share.
func (t Table) slots() []layout.Slot {
	slots := make([]layout.Slot, len(t.Columns))
	for i, c := range t.Columns {
		size := c.Size
		if size.IsZero() {
			size = layout.Flex(1)
		}
		column := i
		slots[i] = layout.Slot{
			Size: size,
			Of: layout.MeasureFunc(func(layout.Axis, int) int {
				return t.preferred(column)
			}),
		}
	}
	return slots
}

func (t Table) preferred(column int) int {
	widest := text.Width(t.heading(column))
	if t.Cell == nil {
		return widest
	}
	for row := range max(t.Rows, 0) {
		widest = max(widest, t.Cell(row, column).Preferred)
	}
	return widest
}

func (t Table) flow() layout.Flow {
	return layout.Flow{Axis: layout.Across, Gap: max(t.Gap, 1)}
}

func (t Table) HeightForWidth(int) int {
	return layout.Sum(headingRows(t.Columns), max(t.Rows, 0))
}

// Draw panics for an invalid alignment, and then nothing has been drawn.
func (t Table) Draw(v grid.View) {
	if err := t.validate(); err != nil {
		panic(err)
	}
	visible := v.Visible()
	if visible.Empty() || len(t.Columns) == 0 {
		return
	}
	width, _ := v.Size()
	columns := t.layout(width)
	header := headingRows(t.Columns)
	if header > 0 && visible.Min.Y == 0 {
		columns.Titles(v)
	}
	if t.Cell == nil {
		return
	}
	firstRow := max(visible.Min.Y-header, 0)
	lastRow := min(visible.Max.Y-header, t.Rows)
	for row := firstRow; row < lastRow; row++ {
		y := row + header
		var band grid.Style
		if t.RowStyle != nil {
			band = t.RowStyle(row)
		}
		if band != (grid.Style{}) {
			v.Fill(grid.Area(0, y, width, 1), band)
		}
		columns.Cells(v.Sub(grid.Area(0, y, width, 1)), row, band)
	}
}

func (l TableLayout) Titles(v grid.View) {
	l.drawRow(v, func(col int, cell grid.View) {
		c := l.table.Columns[col]
		Label{Text: l.table.heading(col), Style: l.table.Theme.Heading, Align: c.Align, Ellipsis: l.table.Theme.Glyphs.Ellipsis}.
			Draw(cell)
	})
}

// Cells draws one row. rowStyle is the style of the whole row, such as a selection.
func (l TableLayout) Cells(v grid.View, row int, rowStyle grid.Style) {
	if l.table.Cell == nil {
		return
	}
	l.drawRow(v, func(col int, view grid.View) {
		l.table.Cell(row, col).Draw(view, rowStyle)
	})
}

// ColumnAt returns the column at x, or false in a gap. For a mouse event use the layout
// that was on the screen.
func (l TableLayout) ColumnAt(x int) (int, bool) {
	for i, box := range l.boxes {
		if x >= box.Min.X && x < box.Max.X {
			return i, true
		}
	}
	return 0, false
}

func (t Table) heading(column int) string {
	title := t.Columns[column].Title
	if title == "" || t.Sorted == nil {
		return title
	}
	order, ok := t.Sorted()
	switch {
	case !ok || order.Column != column:
		return title
	case order.Descending:
		return title + t.Theme.Glyphs.Descending
	default:
		return title + t.Theme.Glyphs.Ascending
	}
}

func (l TableLayout) drawRow(v grid.View, draw func(col int, cell grid.View)) {
	for col, box := range l.boxes {
		cell := v.Sub(grid.Area(box.Min.X, 0, box.Dx(), 1))
		if !cell.Empty() {
			draw(col, cell)
		}
	}
}
