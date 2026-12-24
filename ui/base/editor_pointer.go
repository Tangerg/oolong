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

func (p editorPresentation) onText(point image.Point) bool {
	_, ok := p.textPoint(point)
	return ok && point.In(p.visible)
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
	if ev.Action == input.WheelUp || ev.Action == input.WheelDown {
		return e.handleWheel(ev)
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
		onText, _ := event.Read(&e.presentation, func(shown editorPresentation) bool { return shown.onText(ev.Pos) })
		if ev.Button != input.ButtonLeft || !onText {
			return false
		}
		pointed := e.pointAt(event, ev.Pos)
		e.endTyping()
		if pointed {
			e.selection = editorDragging
			e.place(e.caret, e.caret)
		}
		return true
	case input.MouseDrag:
		return e.selection == editorDragging && ev.Drags(input.ButtonLeft) && e.pointAt(event, ev.Pos)
	default:
		return false
	}
}

// pointAt ignores a point if the text has changed since it was on the screen.
func (e *Editor) pointAt(event scene.Event, point image.Point) bool {
	type place struct {
		at text.Position
		ok bool
	}
	hit, _ := event.Read(&e.presentation, func(shown editorPresentation) place {
		at, ok := shown.textPoint(point)
		if !ok || shown.content != e.projectionKey() {
			return place{}
		}
		position, ok := e.hit(at, shown.width, shown)
		return place{at: position, ok: ok}
	})
	if !hit.ok {
		return false
	}
	e.moveTo(hit.at)
	e.revealCursor()
	return true
}

// handleWheel leaves the wheel to the surrounding control if all text is visible.
func (e *Editor) handleWheel(ev input.Mouse) bool {
	if e.oneLine() {
		return false
	}
	if geometry := e.scroll.resolved(); geometry.max() == 0 {
		return false
	}
	return e.scroll.HandleWheel(ev)
}
