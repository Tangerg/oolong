package markdown

import (
	"context"
	"slices"

	east "github.com/yuin/goldmark/extension/ast"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// tableColumnFloor is the least width of a column that has more to show. A table without
// that much room shows its rows as records.
const tableColumnFloor = 4

type table struct {
	rows   [][]text.Line
	aligns []layout.Align

	separator text.Line
	divider   text.Line
	rail      grid.Style
	rule      grid.Style
}

func columnAlignments(in []east.Alignment) []layout.Align {
	out := make([]layout.Align, len(in))
	for i, alignment := range in {
		switch alignment {
		case east.AlignCenter:
			out[i] = layout.Center
		case east.AlignRight:
			out[i] = layout.End
		case east.AlignLeft, east.AlignNone:
			out[i] = layout.Start
		}
	}
	return out
}

// placedTable is a table at one width. ends has the number of display rows up to the end of
// each table row, including the line below the header.
type placedTable struct {
	wrappedRows
	source       *table
	widths, ends []int
}

func (t *table) layout(_ context.Context, room int, earlier placedBody) (placedBody, int, error) {
	widths, grid := t.columnWidths(room)
	if !grid {
		return wrappedRows(t.appendRecords(nil, room)), 0, nil
	}
	placed := &placedTable{source: t, widths: widths, ends: make([]int, len(t.rows))}
	// New text can change how earlier lines are read, so compare the cells.
	from, kept := 0, 0
	if old, ok := earlier.(*placedTable); ok && slices.Equal(widths, old.widths) && slices.Equal(t.aligns, old.source.aligns) {
		for from < min(len(t.rows), len(old.source.rows)) && slices.EqualFunc(t.rows[from], old.source.rows[from], slices.Equal[text.Line]) {
			placed.ends[from] = old.ends[from]
			kept = old.ends[from]
			from++
		}
		placed.wrappedRows = append(make(wrappedRows, 0, kept+len(t.rows)-from), old.wrappedRows[:kept]...)
	}
	for i := from; i < len(t.rows); i++ {
		placed.wrappedRows = t.appendRow(placed.wrappedRows, t.rows[i], widths)
		if i == 0 {
			placed.wrappedRows = append(placed.wrappedRows, text.Wrapped{Line: t.ruleLine(widths)})
		}
		placed.ends[i] = len(placed.wrappedRows)
	}
	return placed, kept, nil
}

// columnWidths gives narrow columns their natural width first and divides the rest among
// the others. It returns false if not even the least widths fit.
func (t *table) columnWidths(room int) ([]int, bool) {
	measures := t.measureColumns()
	if len(measures) == 0 {
		return nil, true
	}
	budget := room - t.separatorWidth(len(measures))
	widths := make([]int, len(measures))
	used := 0
	for i, measure := range measures {
		widths[i] = min(measure.natural, max(tableColumnFloor, measure.indivisible))
		used = layout.Sum(used, widths[i])
	}
	if used > budget {
		return nil, false
	}
	t.growColumns(widths, measures, budget-used)
	return widths, true
}

type columnMeasure struct{ natural, indivisible int }

func (t *table) measureColumns() []columnMeasure {
	measures := make([]columnMeasure, len(t.aligns))
	for _, row := range t.rows {
		for column, cell := range row {
			measure := &measures[column]
			measure.natural = max(measure.natural, cell.Width())
			// A grapheme cluster cannot be split, so a column must be as wide as its widest
			// one.
			for cluster := range cell.Clusters() {
				measure.indivisible = max(measure.indivisible, grid.ClusterWidth(cluster.Text))
			}
		}
	}
	return measures
}

func (t *table) separatorWidth(columns int) int {
	width := 0
	for range max(columns-1, 0) {
		width = layout.Sum(width, t.separator.Width())
	}
	return width
}

// growColumns divides remaining equally among the columns below their natural width. What
// one of them does not need goes to the others.
func (t *table) growColumns(widths []int, measures []columnMeasure, remaining int) {
	pending := make([]int, 0, len(widths))
	for i := range widths {
		if widths[i] < measures[i].natural {
			pending = append(pending, i)
		}
	}
	for remaining > 0 && len(pending) > 0 {
		share := remaining / len(pending)
		if share == 0 {
			break
		}
		rest, left := settleColumns(widths, measures, pending, share, remaining)
		if len(rest) < len(pending) {
			pending, remaining = rest, left
			continue
		}
		for _, column := range pending {
			widths[column] += share
		}
		remaining -= share * len(pending)
		break
	}
	scatter(widths, pending, remaining)
}

func settleColumns(widths []int, measures []columnMeasure, pending []int, share, remaining int) ([]int, int) {
	still := pending[:0]
	for _, column := range pending {
		need := measures[column].natural - widths[column]
		if need > share {
			still = append(still, column)
			continue
		}
		widths[column] += need
		remaining -= need
	}
	return still, remaining
}

func scatter(widths, pending []int, n int) {
	for _, column := range pending[:min(max(n, 0), len(pending))] {
		widths[column]++
	}
}

// appendRow adds the display rows of one table row, which is as high as its highest cell.
func (t *table) appendRow(dst []text.Wrapped, cells []text.Line, widths []int) []text.Wrapped {
	wrapped := make([][]text.Wrapped, len(widths))
	height := 1
	for column, width := range widths {
		wrapped[column] = cells[column].Wrap(width)
		height = max(height, len(wrapped[column]))
	}
	for physical := range height {
		line := make(text.Line, 0, len(widths)*3)
		for column, width := range widths {
			if column > 0 {
				line = append(line, t.separator...)
			}
			var cell text.Line
			if physical < len(wrapped[column]) {
				cell = wrapped[column][physical].Line
			}
			line = append(line, cell.Pad(width, t.aligns[column])...)
		}
		dst = append(dst, text.Wrapped{Line: line})
	}
	return dst
}

func (t *table) ruleLine(widths []int) text.Line {
	divider := t.divider
	if len(divider) == 0 {
		divider = text.Of(" ", t.rule)
	}
	out := make(text.Line, 0, len(widths)*2)
	for i, width := range widths {
		if i > 0 {
			out = append(out, t.separator...)
		}
		out = append(out, divider.Fill(width)...)
	}
	return out
}

// appendRecords shows each row as lines of heading and value. A table of only a header
// shows the headings as values.
func (t *table) appendRecords(dst []text.Wrapped, room int) []text.Wrapped {
	var keys []text.Line
	records := t.rows
	if len(t.rows) > 1 {
		keys, records = t.rows[0], t.rows[1:]
	}
	for recordIndex, record := range records {
		if recordIndex > 0 {
			dst = append(dst, text.Wrapped{})
		}
		for column, value := range record {
			var key text.Line
			if len(keys) > 0 {
				key = keys[column]
			}
			line := make(text.Line, 0, len(key)+len(value)+1)
			line = append(line, key...)
			if len(key) > 0 {
				line = append(line, text.Span{Text: ": ", Style: t.rail})
			}
			line = append(line, value...)
			dst = append(dst, line.Wrap(room)...)
		}
	}
	return dst
}
