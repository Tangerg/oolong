package scene

import (
	"errors"

	"github.com/Tangerg/oolong/ui/core/input"
)

type capture struct {
	target  Target
	button  input.Button
	content ContentVersion
	press   *byte
	phase   capturePhase
}

type capturePhase uint8

const (
	captureActive capturePhase = iota
	captureReleasing
	captureRevoked
)

func (c capture) endsOn(event input.Event) bool {
	mouse, ok := event.(input.Mouse)
	if !ok || c.target.IsZero() {
		return false
	}
	return mouse.Action == input.MouseDown || mouse.Action == input.MouseCancel || mouse.Releases(c.button)
}

func (c capture) cancel(n *node) {
	if n != nil && n.config.Handle != nil {
		n.config.Handle(Event{input: input.Mouse{Action: input.MouseCancel, Button: c.button}, target: c.target})
	}
}

func (r *Root) mouse(mouse input.Mouse, shown shownFrames) bool {
	turn := r.inputTurn
	if mouse.Action == input.MouseCancel || mouse.Action == input.MouseDown {
		previous := r.capture
		r.capture = capture{}
		if n := r.resolve(previous.target); n != nil && previous.phase != captureRevoked {
			previous.cancel(n)
		}
		if r.inputTurn != turn || r.mutable() != nil {
			return true
		}
		if mouse.Action == input.MouseCancel {
			return false
		}
	}
	if mouse.Action == input.MouseLeave {
		r.leave(mouse)
		return false
	}
	if consumed, routed := r.capturedMouse(mouse, shown); routed {
		return consumed
	}
	if mouse.Action == input.MouseDrag || mouse.Action == input.MouseUp {
		return false
	}
	return r.hitMouse(mouse, shown)
}

func (r *Root) capturedMouse(mouse input.Mouse, shown shownFrames) (consumed, routed bool) {
	held := r.capture
	if held.target.IsZero() || !mouse.Drags(held.button) && mouse.Action != input.MouseUp {
		return false, false
	}
	n := r.resolve(held.target)
	if held.phase == captureRevoked || !r.allowed(n) {
		r.revokeCapture(mouse, held, n)
		return true, true
	}
	if mouse.Action == input.MouseUp && !mouse.Releases(held.button) {
		return false, true
	}
	placed, ok := shown.lookup(held.target)
	if !ok && len(shown) != 1 && mouse.Action == input.MouseDrag {
		// Nobody knows where this report belongs, which says nothing about the gesture.
		return true, true
	}
	q := r.route(n, mouse, shown)
	if !ok || placed.content != held.content || q.check(held.target) != nil {
		r.revokeCapture(mouse, held, n)
		return true, true
	}
	if held.phase == captureReleasing {
		return true, true
	}
	handle := n.config.Handle
	if mouse.Releases(held.button) {
		r.capture.phase = captureReleasing
		if handle != nil {
			handle = func(e Event) EventResult {
				r.capture = capture{}
				return n.config.Handle(e)
			}
		}
	}
	if q.preview(n, mouse) {
		return true, true
	}
	return q.dispatch(n, handle, mouse, placed.origin).Consumed, true
}

// Routing can panic before the release reaches its handler, which then needs a cancellation.
// A newer press is a gesture of its own. If a frame was prepared meanwhile, the model must
// not change until it is settled, so the cancellation waits like any other notification.
func (r *Root) finishCapture(held capture, n *node) {
	if r.capture.press != held.press {
		return
	}
	cancel := r.capture.phase != captureRevoked
	r.capture = capture{}
	if !cancel {
		return
	}
	if errors.Is(r.mutable(), ErrBusy) && n != nil {
		r.notify(n, func() { held.cancel(n) })
		return
	}
	held.cancel(n)
}

func (r *Root) revokeCapture(mouse input.Mouse, held capture, n *node) {
	turn := r.inputTurn
	r.capture.phase = captureRevoked
	if held.phase != captureRevoked {
		held.cancel(n)
	}
	if r.inputTurn == turn && mouse.Releases(held.button) {
		r.capture = capture{}
	}
}

func (r *Root) hitMouse(mouse input.Mouse, shown shownFrames) bool {
	target, known := shown.hit(mouse.Pos)
	if !known {
		return false
	}
	if target.IsZero() {
		r.leave(mouse)
		return false
	}
	n := r.resolve(target)
	if n == nil {
		return false
	}
	if !r.allowed(n) {
		return r.modalPointer(mouse, shown)
	}
	q := r.route(n, mouse, shown)
	if q.check(target) != nil {
		return false
	}
	turn := r.inputTurn
	r.hoverTo(target, mouse, shown)
	if r.inputTurn != turn || r.resolve(target) == nil || r.hover != target {
		return true
	}
	return q.bubble(mouse)
}

// modalPointer gives a pointer that a modal layer blocks to that layer, so that what it
// covers is no longer hovered.
func (r *Root) modalPointer(mouse input.Mouse, shown shownFrames) bool {
	modal := r.modal()
	if modal == nil {
		return false
	}
	if _, ok := shown.lookup(modal.target()); !ok {
		return false
	}
	turn := r.inputTurn
	q := r.route(modal, mouse, shown)
	r.hoverTo(modal.target(), mouse, shown)
	if r.inputTurn != turn || r.hover != modal.target() {
		return true
	}
	return q.bubble(mouse)
}

func (r *Root) hoverTo(target Target, mouse input.Mouse, shown shownFrames) {
	if r.hover == target {
		return
	}
	previous := r.hover
	r.hover = target
	if n := r.resolve(previous); n != nil && n.config.Handle != nil {
		placed, _ := shown.lookup(previous)
		mouse.Action = input.MouseLeave
		mouse.Pos = mouse.Pos.Sub(placed.origin)
		n.config.Handle(Event{input: mouse, target: previous, route: inputRoute{shown: shown, pointer: true}})
	}
}

func (r *Root) leave(mouse input.Mouse) { r.hoverTo(Target{}, mouse, just(r.writtenGeometry())) }

// Revoke the hit before application code runs. A newer hit on the same attachment replaces
// the leave that is waiting.
func (r *Root) revokeHover(n *node) {
	previous := r.hover
	r.hover = Target{}
	if n.config.Handle != nil {
		r.notify(n, func() {
			if r.hover != previous {
				n.config.Handle(Event{input: input.Mouse{Action: input.MouseLeave}, target: previous})
			}
		})
	}
}
