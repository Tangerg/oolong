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

// DataTable shows the items of a [base.List] in columns. A press on a title sorts by a
// column with a Compare, and a second press reverses the order. The titles stay in place
// while the rows scroll. Without titles, and with [base.DefaultSettingsKeys] and
// [base.DefaultSettingsActions], it is a list of settings. A DataTable must not be copied
// after first use.
type DataTable[T any] struct {
	_          identity.NoCopy
	appearance *appearance
	columns    []Column
	cells      []func(item T, theme Theme) Cell
	gap        int

	controller *base.List[T]
	group      *scene.Group
	// geometry is shared by the titles, the rows and a press on a title.
	geometry scene.Snapshot[TableLayout]
}

type DataColumn[T any] struct {
	Column
	// Text returns the text of an item, drawn with Align.
	Text func(item T) string
	// Cell draws an item instead of Text. Both must be pure.
	Cell func(item T, theme Theme) Cell
	// Compare orders two items. Without it the column cannot be sorted.
	Compare func(a, b T) int
}

type DataTableConfig[T any] struct {
	// Behavior must leave Row, Look and SortColumns unset, because the table sets them.
	Behavior base.ListConfig[T]
	Scope    *ThemeScope
	Columns  []DataColumn[T]
	// Gap is the space between columns. Zero means one.
	Gap int
}

// NewDataTable panics for an invalid alignment, for a Row, Look or SortColumns in Behavior,
// and for two items with the same key.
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

// layOut measures the columns once for the whole frame.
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

// pressTitle goes by the columns that were on the screen when the event was made.
func (t *DataTable[T]) pressTitle(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok || !mouse.Presses(input.ButtonLeft) {
		return scene.EventResult{}
	}
	type title struct {
		column int
		ok     bool
	}
	pressed, _ := event.Read(&t.geometry, func(columns TableLayout) title {
		column, ok := columns.ColumnAt(mouse.Pos.X)
		return title{column: column, ok: ok}
	})
	return scene.EventResult{Consumed: pressed.ok && t.controller.SortBy(pressed.column)}
}
