package base

import "github.com/Tangerg/oolong/ui/core/text"

type editorRow struct {
	line       int
	start, end int
}

// The editor retains one immutable projection; wrapping and byte/cell conversion
// belong to text.Layout and cannot diverge between editing and selection.
type editorLayout struct {
	rows       []editorRow
	projection *text.Layout
}

func (l *editorLayout) rowsFor(lines []string, width int) []editorRow {
	width = max(width, 0)
	if l.projection != nil && l.projection.Width() == width {
		return l.rows
	}
	content := make([]text.Line, len(lines))
	for i, line := range lines {
		content[i] = text.Line{{Text: line}}
	}
	l.projection = text.NewLayout(text.LayoutConfig{Lines: content, Width: width, ReserveCaret: true})
	l.rows = make([]editorRow, l.projection.Len())
	for i, row := range l.projection.Rows() {
		l.rows[i] = editorRow{line: row.Line, start: row.From, end: row.To}
	}
	return l.rows
}

func (l *editorLayout) lastOfLine(i int) bool {
	return i == len(l.rows)-1 || l.rows[i+1].line != l.rows[i].line
}
