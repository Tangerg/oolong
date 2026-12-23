package base

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

func (e *Editor) HeightForWidth(width int) int {
	width = e.textWidth(width)
	if e.oneLine() {
		return 1 + feedbackRows(e.ClipboardError())
	}
	rows := e.layoutFor(width).Len()
	if e.maxRows > 0 {
		rows = min(rows, e.maxRows)
	}
	return layout.Sum(rows, feedbackRows(e.ClipboardError()))
}

func (e *Editor) Draw(frame scene.Frame) {
	e.DrawWith(frame, e.look)
}

// DrawWith paints one projection with look without changing the editor's configured
// appearance.
//
// Appearance components use this when an editor participates in a larger theme. The
// editor remains the single owner of its text, cursor and input configuration; drawing
// it through another look does not make that look its configuration.
// It panics unless the editor is mounted in the frame's scene outside read-only projection.
func (e *Editor) DrawWith(frame scene.Frame, look Look) {
	requireProjection(e.element, frame)
	frame = feedbackFrame(frame, e.ClipboardError(), look)
	presented := &e.presentation
	if e.oneLine() {
		e.lineView().draw(frame, look, presented)
		return
	}
	v := frame.View
	total, height := v.Size()
	if total <= 0 || height <= 0 {
		presented.Stage(frame, editorPresentation{})
		return
	}
	gutter := min(e.gutterWidth(), total)
	width := layout.Remaining(total, gutter)
	gutterView := v.Sub(grid.Area(0, 0, gutter, height))
	v = v.Sub(grid.Area(gutter, 0, width, height))
	if width <= 0 {
		presented.Stage(frame, editorPresentation{})
		return
	}
	presentation := e.drawMultiline(frame, v, gutterView, look, width, height, gutter)
	presented.Stage(frame, presentation)
}

func (e *Editor) drawMultiline(
	frame scene.Frame,
	view, gutterView grid.View,
	look Look,
	width, height, gutter int,
) editorPresentation {
	projection := e.layoutFor(width)
	cursor := projection.Caret(e.caret)

	scroll := e.scroll.stage(frame, projection.Len(), height, func(target any, from scrollGeometry) scrollGeometry {
		return e.placeTarget(projection, target, from)
	})
	first := scroll.Offset()
	presentation := editorPresentation{content: e.projectionKey(), width: width, gutter: gutter, first: first, visible: frame.Visible()}
	last := min(layout.Sum(first, height), projection.Len())
	e.drawGutter(gutterView, projection, first, last)

	if e.Empty() && e.placeholder != "" {
		text.Of(e.placeholder, look.Subtle).Truncate(width, look.Ellipsis).Draw(view, 0, 0)
		e.placeCursor(view, 0, 0)
		return presentation
	}

	document := view.Sub(grid.Area(0, -first, width, projection.Len()))
	projection.Draw(document, look.Text)
	if start, end, ok := e.Selection(); ok {
		visible := document.Visible()
		for rect := range projection.TextRects(text.Range{Start: start, End: end}, visible.Min.Y, visible.Max.Y) {
			rect = rect.Intersect(visible)
			for x := rect.Min.X; x < rect.Max.X; x++ {
				document.MergeStyle(x, rect.Min.Y, look.Selection)
			}
		}
	}
	if y := cursor.Y - first; y >= 0 && y < height {
		e.placeCursor(view, cursor.X, y)
	}
	return presentation
}

func (e *Editor) gutterWidth() int {
	if e.gutter == nil {
		return 0
	}
	return readProjection(e.element, func() int { return max(e.gutter.Width(len(e.session.lines)), 0) })
}

func (e *Editor) textWidth(total int) int {
	return layout.Remaining(total, e.gutterWidth())
}

func (e *Editor) drawGutter(view grid.View, projection *text.Layout, first, last int) {
	if e.gutter == nil {
		return
	}
	rows := make([]text.Row, last-first)
	for i := range rows {
		row, _ := projection.Row(first + i)
		rows[i] = text.Row{Content: row.Content, SourceLine: row.Line + 1, Joined: row.Joined}
	}
	e.gutter.Draw(view, rows)
}

func (e *Editor) placeCursor(v grid.View, x, y int) {
	if !e.element.Focused() {
		return
	}
	v.PlaceCursor(x, y, e.cursorStyle)
}

// revealCursor is the semantic navigation boundary. A draw never creates a request,
// so manual scrolling can cancel it.
func (e *Editor) revealCursor() {
	if !e.oneLine() {
		e.scroll.show(cursorTarget{})
	}
}

// placeTarget finds the cursor in one wrapping of the text, the committed one between
// frames and the candidate's while drawing.
func (e *Editor) placeTarget(projection *text.Layout, target any, from scrollGeometry) scrollGeometry {
	if target != (cursorTarget{}) {
		return placeRows(target, from)
	}
	from.layout(projection.Len(), from.window)
	row := projection.Caret(e.caret).Y
	from.revealRange(row, row)
	return from
}

// Scroll exposes the field's position, for a scrollbar beside a tall field.
// Editing and cursor navigation reveal the cursor once. Manual scrolling remains
// in effect through redraws and resizes until the next navigation or edit.
func (e *Editor) Scroll() *Scroll { return &e.scroll }

// A pointer may only address the text and display policy used by its arrival frame.
type editorProjectionKey struct {
	revision   uint64
	singleLine bool
	mask       string
}

func (e *Editor) projectionKey() editorProjectionKey {
	return editorProjectionKey{revision: e.Revision(), singleLine: e.oneLine(), mask: e.Mask()}
}

func (e *Editor) lineView() editorLineView {
	return editorLineView{
		editorProjectionKey: e.projectionKey(),
		value:               e.Text(), placeholder: e.placeholder,
		cursorByte: e.caret.Byte, anchorByte: e.anchor.Byte, selecting: e.selection != editorSelectionNone,
		focused: e.element.Focused(), left: e.presentation.Value().left,
		gutter: e.gutter, cursorStyle: e.cursorStyle,
	}
}

// sourceByteOf maps a byte offset in the shown one-line text to the source byte
// it stands for. A mask shows one copy of itself for every source cluster.
func (e *Editor) sourceByteOf(shownByte int) int {
	if e.Mask() == "" {
		return shownByte
	}
	line := e.session.lines[0]
	if shownByte <= 0 {
		return 0
	}
	want := shownByte / len(e.Mask())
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
	byteOffset := e.sourceByteOf(text.OffsetAt(e.lineView().shown(), layout.Translate(x, left)))
	return text.Position{Byte: e.session.snapElementBoundary(0, byteOffset, text.Forward)}
}
