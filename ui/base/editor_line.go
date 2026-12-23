package base

import (
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// A field that holds one line does not wrap: it slides sideways to keep the cursor in
// view, the way every one-line field in every terminal does. Wrapping is what the rest
// of this editor is arranged around, so the one place the two differ is here.

// shownLine is the line as it is drawn, with a mask in the place of every character.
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

// shownColumn is the column of shown at which a byte of the line is drawn.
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

// sourceByteOf maps a byte offset in the shown line to the source byte it stands for.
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

// caretAtColumn is the caret a column of the one-line view addresses once left
// columns of its text have slid out of view.
func (e *Editor) caretAtColumn(x, left int) text.Position {
	byteOffset := e.sourceByteOf(text.OffsetAt(e.shownLine(), layout.Translate(x, left)))
	return text.Position{Byte: e.session.snapElementBoundary(0, byteOffset, text.Forward)}
}

// drawLine draws the one line and returns how many columns of it have slid out of view.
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
