package base

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Pointer owns hover, capture and completed clicks for one control. Committed
// presentation identities keep moved controls capturable without reviving controls
// that disappeared. The zero value declines input until Stage commits. A Pointer
// must not be copied after first use.
type Pointer struct {
	presentation scene.Snapshot[pointerFrame]
	at           image.Point
	inside       bool
	held         *byte
	button       input.Button
	clicked      bool
}

// pointerFrame is the control as one frame showed it. Its track is the region before
// clipping, so a value dragged along it keeps its scale where the frame cuts it off.
type pointerFrame struct {
	area     image.Rectangle
	track    image.Rectangle
	identity *byte
}

// Stage publishes the control's local hit region, clipped to its frame. A gesture
// follows the same control when its region moves or resizes. An empty committed
// region ends that presentation lifetime, so showing it again cannot revive capture.
// It panics outside active Prepare or during the frame owner's read-only projection.
func (p *Pointer) Stage(frame scene.Frame, area image.Rectangle) {
	track := area
	area = area.Intersect(frame.Visible())
	id := p.presentation.Value().identity
	if area.Empty() {
		id = nil
	} else if id == nil {
		id = new(byte)
	}
	p.presentation.Stage(frame, pointerFrame{area: area, track: track, identity: id})
}

// Handle settles a pointer event against the region its own frame showed, which can
// be older than the region on screen when the event is handled. An accepted press
// owns dragging and release even outside the region. A new press supersedes it.
// The scene brings a drag and a release only to the element that captured the press,
// which [scene.Event.Result] does for the left button alone.
// Other events are delivered only while over the visible control.
// A release naming another button is declined without ending capture. ButtonNone
// on release means the button was unspecified and releases the captured press.
// MouseLeave invalidates hover while preserving capture and a completed click.
// MouseCancel ends capture without creating a click.
func (p *Pointer) Handle(event scene.Event) bool {
	mouse, ok := event.Input().(input.Mouse)
	return ok && p.handle(event, mouse)
}

// handle settles mouse, the event's report in the coordinates of the staged frame.
func (p *Pointer) handle(event scene.Event, mouse input.Mouse) bool {
	if mouse.Action == input.MouseLeave {
		p.inside = false
		return false
	}
	if mouse.Action == input.MouseCancel {
		p.Left()
		return false
	}
	shown, _ := event.Read(&p.presentation)
	over, pressing := mouse.Pos.In(shown.area), p.held != nil && p.held == shown.identity
	p.at, p.inside, p.clicked = mouse.Pos, true, false
	switch mouse.Action {
	case input.MouseDown:
		p.held, p.button = nil, input.ButtonNone
		if over {
			p.held, p.button = shown.identity, mouse.Button
		}
		return over
	case input.MouseDrag:
		return pressing && mouse.Drags(p.button)
	case input.MouseUp:
		if !mouse.Releases(p.button) {
			return false
		}
		p.held, p.clicked = nil, pressing && over
		return pressing
	default:
		return over
	}
}

// gesture settles mouse and reports whether it is part of a left-button press this
// control accepted, from the press to its release.
func (p *Pointer) gesture(event scene.Event, mouse input.Mouse) bool {
	if !p.handle(event, mouse) || p.button != input.ButtonLeft {
		return false
	}
	switch mouse.Action {
	case input.MouseDown, input.MouseDrag, input.MouseUp:
		return true
	default:
		return false
	}
}

// Left ends hover, capture and any unconsumed click, such as when focus is lost.
func (p *Pointer) Left() {
	p.inside, p.clicked = false, false
	p.held, p.button = nil, input.ButtonNone
}

// Position reports the last pointer coordinates and whether it is in the interface.
func (p *Pointer) Position() (image.Point, bool) { return p.at, p.inside }

// Over reports whether the pointer is over the control's committed region.
func (p *Pointer) Over() bool { return p.inside && p.at.In(p.presentation.Value().area) }

// Pressing reports a live captured press, even while the pointer is outside.
func (p *Pointer) Pressing() bool {
	return p.held != nil && p.held == p.presentation.Value().identity
}

// Clicked consumes a completed click of button. Call it after Handle in the event
// handler. Drawing observes Over and Pressing without consuming input.
func (p *Pointer) Clicked(button input.Button) bool {
	if !p.clicked || p.button != button {
		return false
	}
	p.clicked = false
	return true
}
