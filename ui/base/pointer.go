package base

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Pointer tracks hover, presses and clicks for one control. It goes by the area that was
// last on the screen and does nothing before the first frame. A Pointer must not be copied
// after first use.
type Pointer struct {
	presentation scene.Snapshot[pointerFrame]
	at           image.Point
	inside       bool
	held         *appearance
	button       input.Button
	clicked      bool
}

// appearance lasts as long as the control is on the screen. A press ends with it.
type appearance struct{ _ byte }

// pointerFrame is the control as one frame showed it. track is not clipped, so that a
// dragged value keeps its scale.
type pointerFrame struct {
	area       image.Rectangle
	track      image.Rectangle
	appearance *appearance
}

// Stage sets the area of the control in this frame. A press goes on when the area moves,
// and ends when none of it is visible. It panics like [scene.Snapshot.Stage].
func (p *Pointer) Stage(frame scene.Frame, area image.Rectangle) {
	track := area
	area = area.Intersect(frame.Visible())
	current := p.presentation.Value().appearance
	if area.Empty() {
		current = nil
	} else if current == nil {
		current = new(appearance)
	}
	p.presentation.Stage(frame, pointerFrame{area: area, track: track, appearance: current})
}

// Handle updates the pointer with a mouse event and reports whether the control uses it. It
// goes by the area that was on the screen when the event was made. An accepted press also
// gets its drags and its release outside the area; the scene delivers them there only for
// the left button, see [scene.Event.Result]. A release that names no button counts for any.
// [input.MouseLeave] ends the hover, and [input.MouseCancel] also ends the press without a
// click.
func (p *Pointer) Handle(event scene.Event) bool {
	mouse, ok := event.Input().(input.Mouse)
	return ok && p.handle(event, mouse)
}

// handle expects mouse in the coordinates of the frame passed to Stage.
func (p *Pointer) handle(event scene.Event, mouse input.Mouse) bool {
	if mouse.Action == input.MouseLeave {
		p.inside = false
		return false
	}
	if mouse.Action == input.MouseCancel {
		p.Left()
		return false
	}
	under, _ := event.Read(&p.presentation, func(shown pointerFrame) *appearance {
		if !mouse.Pos.In(shown.area) {
			return nil
		}
		return shown.appearance
	})
	over := under != nil
	p.at, p.inside, p.clicked = mouse.Pos, true, false
	switch mouse.Action {
	case input.MouseDown:
		p.held, p.button = under, mouse.Button
		return over
	case input.MouseDrag:
		return p.Pressing() && mouse.Drags(p.button)
	case input.MouseUp:
		if !mouse.Releases(p.button) {
			return false
		}
		pressing := p.Pressing()
		p.held, p.clicked = nil, pressing && over
		return pressing
	default:
		return over
	}
}

// gesture reports whether mouse belongs to a press of the left button that the control
// accepted.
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

// Left ends the hover, the press and an unused click, for example when the focus is lost.
func (p *Pointer) Left() {
	p.inside, p.clicked = false, false
	p.held, p.button = nil, input.ButtonNone
}

// Position returns the last known position, and whether the pointer is still inside the
// interface.
func (p *Pointer) Position() (image.Point, bool) { return p.at, p.inside }

func (p *Pointer) Over() bool { return p.inside && p.at.In(p.presentation.Value().area) }

// Pressing reports whether a press is held, even outside the control.
func (p *Pointer) Pressing() bool {
	return p.held != nil && p.held == p.presentation.Value().appearance
}

// Clicked reports once whether the last event completed a click of button. Call it in the
// event handler after [Pointer.Handle], not while drawing.
func (p *Pointer) Clicked(button input.Button) bool {
	if !p.clicked || p.button != button {
		return false
	}
	p.clicked = false
	return true
}
