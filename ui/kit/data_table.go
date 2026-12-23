package kit

import (
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// DataTable shows the items of a [base.List] in columns. A press on the title of a
// column that can be compared sorts by it, and a second one reverses the order. The
// list owns the items, the cursor and the order; the titles stay above its rows as they
// scroll. A list of settings is a table without titles: a column of names and one of
// values, with [base.DefaultSettingsKeys] and [base.DefaultSettingsActions].
// A DataTable must not be copied after first use: its list retains this appearance.
type DataTable[T any] struct {
	_          identity.NoCopy
	appearance *appearance
	columns    []Column
	cells      []func(item T, theme Theme) Cell
	gap        int

	controller *base.List[T]
	group      *scene.Group
	// geometry is what the titles, the rows and a press on a title share.
	geometry scene.Snapshot[TableLayout]
}

// DataColumn is one column of a [DataTable]: how wide it is, what it says about an item
// and how it orders two of them.
type DataColumn[T any] struct {
	Column
	// Text is what an item reads as in this column. It is drawn with the column's
	// Align.
	Text func(item T) string
	// Cell draws an item in place of Text, with the theme in force. Both run during
	// measurement and drawing and must be observationally pure.
	Cell func(item T, theme Theme) Cell
	// Compare orders two items by this column. Without it the title answers no press.
	Compare func(a, b T) int
}

type DataTableConfig[T any] struct {
	// Behavior lists the items. The table draws the rows and its columns order them, so
	// Row, Look and SortColumns must be unset.
	Behavior base.ListConfig[T]
	Scope    *ThemeScope
	Columns  []DataColumn[T]
	// Gap is the space between columns. Zero uses one column.
	Gap int
}

// NewDataTable panics for an invalid column alignment, a Row, Look or SortColumns in
// Behavior, or two items that share a key.
func NewDataTable[T any](config DataTableConfig[T]) *DataTable[T] {
	look, behavior := newAppearance(config.Scope), config.Behavior
	requireSkinOwned("data table Behavior.Row", behavior.Row == nil)
	requireSkinOwned("data table Behavior.Look", behavior.Look == nil)
	requireSkinOwned("data table Behavior.SortColumns", behavior.SortColumns == nil)
	t := &DataTable[T]{appearance: look, gap: config.Gap}
	for _, column := range config.Columns {
		column.Title = strings.Clone(column.Title)
		t.columns = append(t.columns, column.Column)
		t.cells = append(t.cells, column.cell())
		behavior.SortColumns = append(behavior.SortColumns, column.Compare)
	}
	if err := (Table{Columns: t.columns}).validate(); err != nil {
		panic(err)
	}
	behavior.Look = look
	t.controller = base.NewList(behavior)
	t.controller.Element().SetPaint(t.drawRows)
	items := []scene.Item{{Element: t.controller.Element(), Size: layout.Flex(1)}}
	if headingRows(t.columns) > 0 {
		titles := scene.NewElement(scene.ElementConfig{Paint: t.drawTitles, Handle: t.pressTitle})
		items = []scene.Item{{Element: titles, Size: layout.Fixed(1)}, items[0]}
	}
	t.group = scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: items, Element: scene.ElementConfig{
		Measure: layout.MeasureRows(t.HeightForWidth), Paint: t.layOut,
	}})
	look.bind(t.Element())
	return t
}

// cell is how the column shows an item.
func (c DataColumn[T]) cell() func(T, Theme) Cell {
	if c.Cell != nil {
		return c.Cell
	}
	read, align := c.Text, c.Align
	if read == nil {
		return func(T, Theme) Cell { return Cell{} }
	}
	return func(item T, theme Theme) Cell {
		return LabelCell(Label{Text: read(item), Align: align, Ellipsis: theme.Glyphs.Ellipsis})
	}
}

func (t *DataTable[T]) Element() scene.Element { return t.group.Element() }

func (t *DataTable[T]) Controller() *base.List[T] { return t.controller }

func (t *DataTable[T]) HeightForWidth(width int) int {
	return layout.Sum(headingRows(t.columns), t.controller.HeightForWidth(width))
}

// table is the current rows as the columns are measured against them.
func (t *DataTable[T]) table() Table {
	theme := *t.appearance.theme
	return Table{
		Theme: theme, Columns: t.columns, Gap: t.gap,
		Rows: t.controller.Shown(), Sorted: t.controller.Sorted,
		Cell: func(row, column int) Cell {
			item, _ := t.controller.At(row)
			return t.cells[column](item, theme)
		},
	}
}

// layOut finds the columns once for everything this frame draws.
func (t *DataTable[T]) layOut(frame scene.Frame) {
	width, _ := frame.Size()
	t.geometry.Stage(frame, t.table().layout(width))
}

func (t *DataTable[T]) drawTitles(frame scene.Frame) {
	t.geometry.Candidate(frame).Titles(frame.View)
}

func (t *DataTable[T]) drawRows(frame scene.Frame) {
	columns, theme := t.geometry.Candidate(frame), *t.appearance.theme
	t.controller.DrawRows(frame, func(view base.RowView, row base.Row[T]) {
		band := view.Band(row.Selected)
		columns.drawRow(view.View, func(column int, cell grid.View) {
			t.cells[column](row.Item, theme).Draw(cell, band)
		})
	})
}

// pressTitle sorts by the column the reader saw under the pointer.
func (t *DataTable[T]) pressTitle(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok || !mouse.Presses(input.ButtonLeft) {
		return scene.EventResult{}
	}
	columns, _ := event.Read(&t.geometry)
	column, on := columns.ColumnAt(mouse.Pos.X)
	return scene.EventResult{Consumed: on && t.controller.SortBy(column)}
}
