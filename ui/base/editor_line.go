package base

import (
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// shownLine returns the line with the mask, if there is one, in place of each cluster.
func (e *Editor) shownLine() string {
	line, mask := e.session.lines[0], e.Mask()
	if mask == "" {
		return line
	}
	var shown strings.Builder
	for range text.Clusters(line) {
		shown.WriteString(mask)
	}
	return shown.String()
}

// shownColumn returns the column in shown of a byte of the line.
func (e *Editor) shownColumn(shown string, sourceByte int) int {
	mask := e.Mask()
	if mask == "" {
		return text.ColumnOf(shown, sourceByte)
	}
	at := 0
	for offset := range text.Clusters(e.session.lines[0]) {
		if offset >= sourceByte {
			break
		}
		at += len(mask)
	}
	return text.ColumnOf(shown, at)
}

func (e *Editor) sourceByteOf(shownByte int) int {
	mask := e.Mask()
	if mask == "" {
		return shownByte
	}
	line := e.session.lines[0]
	if shownByte <= 0 {
		return 0
	}
	want := shownByte / len(mask)
	seen := 0
	for offset := range text.Clusters(line) {
		if seen == want {
			return offset
		}
		seen++
	}
	return len(line)
}

// caretAtColumn expects left columns to be scrolled out of view.
func (e *Editor) caretAtColumn(x, left int) text.Position {
	byteOffset := e.sourceByteOf(text.OffsetAt(e.shownLine(), layout.Translate(x, left)))
	return text.Position{Byte: e.session.snapElementBoundary(0, byteOffset, text.Forward)}
}

// drawLine returns how many columns are scrolled out of view.
func (e *Editor) drawLine(view, gutter grid.View, look Look) (left int) {
	width, _ := view.Size()
	shown := e.shownLine()
	cursor := e.shownColumn(shown, e.caret.Byte)
	left = min(cursor, e.presentation.Value().left)
	if cursor > layout.Sum(left, width-1) {
		left = layout.Remaining(cursor, width-1)
	}
	left = max(min(left, layout.Remaining(text.Width(shown), width-1)), 0)
	if e.gutter != nil {
		e.gutter.Draw(gutter, []text.Row{{Content: text.Of(shown, grid.Style{}), SourceLine: 1}})
	}
	if e.drawPlaceholder(view, look) {
		return left
	}
	text.Of(shown, look.Text).Draw(view, -left, 0)
	if start, end, ok := e.Selection(); ok {
		from, to := e.shownColumn(shown, start.Byte)-left, e.shownColumn(shown, end.Byte)-left
		for x := max(from, 0); x < min(to, width); x++ {
			view.MergeStyle(x, 0, look.Selection)
		}
	}
	e.placeCursor(view, cursor-left, 0)
	return left
}
