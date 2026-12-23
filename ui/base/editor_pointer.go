package base

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

type editorPresentation struct {
	content                    editorProjectionKey
	width, gutter, first, left int
	visible                    image.Rectangle
}

// firstRow returns zero for another width, which wraps the text into other rows.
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

// At returns the text position under a point of the editor, as scrolled at the moment.
// width includes the gutter, in which there is no position.
func (e *Editor) At(x, y, width int) (text.Position, bool) {
	gutter := e.gutterWidth()
	if x < gutter {
		return text.Position{}, false
	}
	return e.hit(image.Pt(x-gutter, y), layout.Remaining(width, gutter), e.presentation.Value())
}

func (e *Editor) hit(point image.Point, width int, shown editorPresentation) (text.Position, bool) {
	if width <= 0 || point.X < 0 || point.Y < 0 {
		return text.Position{}, false
	}
	if e.oneLine() {
		return e.caretAtColumn(point.X, shown.left), true
	}
	point.Y = layout.Sum(shown.firstRow(width), point.Y)
	return e.visualHit(e.layoutFor(width), point, text.Forward), true
}

// handleMouse gets ev in the coordinates of the text as it was drawn.
func (e *Editor) handleMouse(event scene.Event, ev input.Mouse) bool {
	shown, _ := event.Read(&e.presentation)
	if ev.Action == input.WheelUp || ev.Action == input.WheelDown {
		return e.handleWheel(ev, shown)
	}
	e.beginViewUpdate()
	defer e.endViewUpdate()
	switch ev.Action {
	case input.MouseCancel:
		e.endDrag()
		return false
	case input.MouseUp:
		return ev.Releases(input.ButtonLeft) && e.endDrag()
	case input.MouseDown:
		e.endDrag()
		if ev.Button != input.ButtonLeft || !ev.Pos.In(shown.visible) || !e.pointAt(ev.Pos, shown) {
			return false
		}
		e.endTyping()
		e.anchor, e.selection = e.caret, editorDragging
		return true
	case input.MouseDrag:
		return e.selection == editorDragging && ev.Drags(input.ButtonLeft) && e.pointAt(ev.Pos, shown)
	default:
		return false
	}
}

// pointAt ignores a point if the text has changed since it was on the screen.
func (e *Editor) pointAt(point image.Point, shown editorPresentation) bool {
	if shown.content != e.projectionKey() {
		return false
	}
	point, ok := shown.textPoint(point)
	if !ok {
		return false
	}
	position, ok := e.hit(point, shown.width, shown)
	if !ok {
		return false
	}
	e.caret, e.desiredColumn = position, editorColumn{}
	e.revealCursor()
	return true
}

// handleWheel leaves the wheel to the surrounding control if all text is visible.
func (e *Editor) handleWheel(ev input.Mouse, shown editorPresentation) bool {
	if e.oneLine() || !ev.Pos.In(shown.visible) {
		return false
	}
	if geometry := e.scroll.resolved(); geometry.max() == 0 {
		return false
	}
	return e.scroll.HandleWheel(ev)
}
