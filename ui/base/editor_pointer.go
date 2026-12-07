package base

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

type editorPresentation struct {
	content                    editorProjectionKey
	width, gutter, first, left int
	visible                    image.Rectangle
}

// firstRow is the first visible row of a presentation laid out at width. Rows
// of another width cannot be addressed through it, so they start at zero.
func (p editorPresentation) firstRow(width int) int {
	if p.width != width {
		return 0
	}
	return p.first
}

func (p editorPresentation) textPoint(point image.Point) (image.Point, bool) {
	if p.width <= 0 || point.X < p.gutter {
		return image.Point{}, false
	}
	point.X = layout.Relative(point.X, p.gutter)
	return point, true
}

// At maps field-local coordinates to a caret, accounting for scrolling and gutter.
// It shares the cursor and selection wrap so hit testing agrees with rendering.
func (e *Editor) At(x, y, width int) (Caret, bool) {
	gutter := e.gutterWidth()
	if x < gutter {
		return Caret{}, false
	}
	position, ok := e.hit(x-gutter, y, layout.Remaining(width, gutter))
	return Caret{Line: position.Line, Byte: position.Byte}, ok
}

func (e *Editor) hit(x, y, width int) (text.Position, bool) {
	if width <= 0 || x < 0 || y < 0 {
		return text.Position{}, false
	}
	e.ensure()
	if e.oneLine() {
		return text.Position{Byte: e.caretAtColumn(x).Byte}, true
	}
	projection := e.layoutFor(width)
	first := e.geometry.read(&e.presentation).firstRow(width)
	row := layout.Sum(first, y)
	position := projection.Hit(image.Pt(x, row))
	position.Byte = e.Session().snapElementBoundary(position.Line, position.Byte, text.Forward)
	if row >= projection.Len() {
		// A click below the document follows its end without pinning a soft break.
		position.Affinity = text.Forward
	}
	return position, true
}

func (e *Editor) handleMouse(ev input.Mouse, presented editorPresentation) bool {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	switch ev.Action {
	case input.MouseCancel:
		e.endDrag()
		return false
	case input.MouseUp:
		if !ev.Releases(input.ButtonLeft) {
			return false
		}
		return e.endDrag()
	case input.MouseDown:
		e.endDrag()
		if ev.Button != input.ButtonLeft || !ev.Pos.In(presented.visible) {
			return false
		}
	case input.MouseDrag:
		if e.selection != editorDragging || !ev.Drags(input.ButtonLeft) {
			return false
		}
	default:
		return false
	}
	if presented.content != e.projectionKey() {
		return false
	}
	point, ok := presented.textPoint(ev.Pos)
	if !ok {
		return false
	}
	position, ok := e.hit(point.X, point.Y, presented.width)
	if !ok {
		return false
	}
	at := Caret{Line: position.Line, Byte: position.Byte}
	if ev.Action == input.MouseDown {
		e.endTyping()
		e.anchor, e.selection = at, editorDragging
		e.rowEnd = nil
		if position.Affinity == text.Backward {
			e.rowEnd = &at
		}
	}
	e.caret = at
	e.desiredColumn = editorColumn{}
	e.revealCursor()
	return true
}

// handleWheel scrolls a field whose text overflows its rows, as any scrolled view
// does. A field showing all of its text leaves the wheel to what encloses it.
func (e *Editor) handleWheel(ev input.Mouse, presented editorPresentation) bool {
	if e.oneLine() || !ev.Pos.In(presented.visible) {
		return false
	}
	if shown := e.scroll.resolved(); shown.max() == 0 {
		return false
	}
	return e.scroll.HandleWheel(ev)
}

func (e *Editor) prefersRowEnd() bool {
	return e.rowEnd != nil && *e.rowEnd == e.caret
}
