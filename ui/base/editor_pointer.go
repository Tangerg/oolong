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
func (e *Editor) At(x, y, width int) (text.Position, bool) {
	gutter := e.gutterWidth()
	if x < gutter {
		return text.Position{}, false
	}
	return e.hit(image.Pt(x-gutter, y), layout.Remaining(width, gutter), e.presentation.Value())
}

// hit is the caret at a point of the text laid out at width, scrolled as shown was.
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

// handleMouse settles ev, the event's report in the coordinates of the staged text.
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

// pointAt moves the caret under point. A point is aimed at what was on the screen, so
// an editor no frame has shown, or whose document changed since, stays where it is.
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

// handleWheel scrolls a field whose text overflows its rows, as any scrolled view
// does. A field showing all of its text leaves the wheel to what encloses it.
func (e *Editor) handleWheel(ev input.Mouse, shown editorPresentation) bool {
	if e.oneLine() || !ev.Pos.In(shown.visible) {
		return false
	}
	if geometry := e.scroll.resolved(); geometry.max() == 0 {
		return false
	}
	return e.scroll.HandleWheel(ev)
}
