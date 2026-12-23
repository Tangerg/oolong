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

// Draw panics unless the editor is mounted in the frame's scene outside read-only
// projection.
func (e *Editor) Draw(frame scene.Frame) {
	requireProjection(e.element, frame)
	look := e.Look()
	frame = feedbackFrame(frame, e.ClipboardError(), look)
	total, height := frame.Size()
	gutter := min(e.gutterWidth(), max(total, 0))
	width := layout.Remaining(total, gutter)
	if width <= 0 || height <= 0 {
		e.presentation.Stage(frame, editorPresentation{})
		return
	}
	shown := editorPresentation{content: e.projectionKey(), width: width, gutter: gutter, visible: frame.Visible()}
	beside, content := frame.Sub(grid.Area(0, 0, gutter, height)), frame.Sub(grid.Area(gutter, 0, width, height))
	if e.oneLine() {
		shown.left = e.drawLine(content.View, beside.View, look)
	} else {
		shown.first = e.drawLines(content, beside.View, look)
	}
	e.presentation.Stage(frame, shown)
}

// drawLines draws the wrapped text and returns the first row of it in view.
func (e *Editor) drawLines(frame scene.Frame, gutter grid.View, look Look) (first int) {
	width, height := frame.Size()
	projection := e.layoutFor(width)
	cursor := projection.Caret(e.caret)
	scroll := e.scroll.stage(frame, projection.Len(), height, func(target any, from scrollGeometry) scrollGeometry {
		return e.placeTarget(projection, target, from)
	})
	first = scroll.Offset()
	e.drawGutter(gutter, projection, first, min(layout.Sum(first, height), projection.Len()))
	if e.drawPlaceholder(frame.View, look) {
		return first
	}
	document := frame.View.Sub(grid.Area(0, -first, width, projection.Len()))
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
		e.placeCursor(frame.View, cursor.X, y)
	}
	return first
}

// drawPlaceholder stands in for the text of an empty editor, and reports whether it did.
func (e *Editor) drawPlaceholder(view grid.View, look Look) bool {
	if !e.Empty() || e.placeholder == "" {
		return false
	}
	width, _ := view.Size()
	text.Of(e.placeholder, look.Subtle).Truncate(width, look.Ellipsis).Draw(view, 0, 0)
	e.placeCursor(view, 0, 0)
	return true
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
