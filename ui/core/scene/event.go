package scene

import (
	"image"
	"slices"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
)

// EventResult decides about propagation, focus and pointer capture. Consuming an event says
// nothing about a change of the model.
type EventResult struct {
	Consumed bool
	Capture  bool
	Focus    bool
}

// Event is input for one target, in the coordinates of that target.
type Event struct {
	input    input.Event
	target   Target
	route    inputRoute
	delivery *delivery
}

// inputRoute remembers where the input was aimed and who is receiving it.
type inputRoute struct {
	root      *Root
	origin    Target
	shown     shownFrames
	at        image.Point
	turn      *inputTurn
	focusTurn *focusTurn
	pointer   bool
	// crossesModal lets shortcuts reach the elements that contain the active modal layer.
	crossesModal bool
}

func (r *Root) route(n *node, event input.Event, shown shownFrames) inputRoute {
	mouse, pointer := event.(input.Mouse)
	return inputRoute{root: r, origin: n.target(), shown: shown, at: mouse.Pos, turn: r.inputTurn, focusTurn: r.focusTurn, pointer: pointer}
}

func (ir inputRoute) check(target Target) error {
	r := ir.root
	if r == nil {
		return ErrDetached
	}
	if err := r.mutable(); err != nil {
		return err
	}
	if ir.turn != r.inputTurn || !ir.pointer && ir.focusTurn != r.focusTurn {
		return ErrStale
	}
	if err := ir.checkTarget(ir.origin); err != nil {
		return err
	}
	if target != ir.origin {
		return ir.checkTarget(target)
	}
	return nil
}

func (ir inputRoute) checkTarget(target Target) error {
	n := ir.root.resolve(target)
	if n == nil {
		return ErrStale
	}
	if !ir.eligible(n) {
		return ErrUnavailable
	}
	if ir.pointer && !ir.root.currentGeometry(n, ir.shown) {
		return ErrStale
	}
	return nil
}

// A shortcut asks only that n be enabled, because it reaches elements around a modal layer.
func (ir inputRoute) eligible(n *node) bool {
	if ir.crossesModal {
		return ir.root.enabled(n)
	}
	return ir.root.allowed(n)
}

func (e Event) Input() input.Event { return e.input }

func (e Event) Target() Target { return e.target }

// Read asks about what the frame this input belongs to staged for snapshot. For a pointer
// that is the frame the pointer was aimed at, and otherwise the latest one. It reports false
// if the frame staged nothing.
//
// A pointer that arrives during a write may be aimed at the new frame or at the one before.
// Read then reports false unless ask has the same answer for both, so ask only for what
// decides, such as the row under the pointer. A captured pointer that has not moved since
// the press is still aimed at the frame of the press.
//
// After [Root.InvalidateGeometry] it also reports false for other input, until the next
// frame. Keys still follow focus then, so an action that needs no geometry must not take
// false for a refusal.
func (e Event) Read[T any, R comparable](snapshot *Snapshot[T], ask func(T) R) (R, bool) {
	var none R
	if snapshot == nil {
		return none, false
	}
	frames := e.route.shown
	if r := e.route.root; !e.route.pointer {
		if r == nil || !r.current(just(r.layout)) {
			return none, false
		}
		frames = just(r.layout)
	}
	return frames.agreed(func(frame *layoutSnapshot) (R, bool) {
		staged, ok := snapshot.in(frame)
		if !ok {
			return none, false
		}
		return ask(staged), true
	})
}

// CurrentLayout reports whether the input belongs to the latest frame and that frame is
// still valid. It is false for a pointer that may be aimed at the frame before.
func (e Event) CurrentLayout() bool {
	r := e.route.root
	if r == nil || !r.current(just(r.layout)) {
		return false
	}
	return !e.route.pointer || len(e.route.shown) == 1 && e.route.shown[0] == r.layout
}

func (e Event) checkDelivery() error {
	if e.route.root == nil {
		return ErrDetached
	}
	if e.delivery == nil || e.delivery != e.route.root.delivery {
		if err := e.route.root.mutable(); err != nil {
			return err
		}
		return ErrStale
	}
	return e.route.check(e.target)
}

// RequestFocus focuses the target.
func (e Event) RequestFocus() error {
	if err := e.checkDelivery(); err != nil {
		return err
	}
	return e.route.root.RequestFocus(e.target)
}

// FocusNext moves focus while this event is being delivered.
func (e Event) FocusNext() bool { return e.checkDelivery() == nil && e.route.root.FocusNext() }

// FocusPrev moves focus while this event is being delivered.
func (e Event) FocusPrev() bool { return e.checkDelivery() == nil && e.route.root.FocusPrev() }

// Result is the answer of a handler that only knows whether it consumed the input. A
// consumed press of the left button also takes focus and captures the pointer, so that the
// drag and the release come back even after the pointer left the target.
func (e Event) Result(consumed bool) EventResult {
	mouse, pointer := e.input.(input.Mouse)
	press := consumed && pointer && mouse.Presses(input.ButtonLeft)
	return EventResult{Consumed: consumed, Capture: press, Focus: press}
}

// Capture consumes this press and claims the pointer until its release.
func (e Event) Capture() error {
	if err := e.checkDelivery(); err != nil {
		return err
	}
	mouse, ok := e.input.(input.Mouse)
	if !ok || mouse.Action != input.MouseDown {
		return ErrInvalid
	}
	placed, _ := e.route.shown.lookup(e.target)
	e.route.root.capture = capture{
		target: e.target, button: mouse.Button, content: placed.content, press: e.route.turn,
		at: e.route.at, shown: e.route.shown,
	}
	return nil
}

// CapturedInput is input tied to the layout it was aimed at. A later layout cannot change
// its target.
type CapturedInput struct {
	bytes int
	input input.Event
	root  *Root
	aim   aim
}

func (c CapturedInput) Input() input.Event { return c.input }

// ByteSize is what the input costs in a queue.
func (c CapturedInput) ByteSize() int { return c.bytes }

// CaptureInput ties input from the terminal to the layout that was shown when it arrived: at
// Mouse.At, or now if that is zero. writtenAt tells how far the output had come at a time:
// every frame up to written was complete, and nothing after begun had been started. It must
// be pure and safe for concurrent use. Invalid input returns a zero capture.
//
// During a write either of two layouts may have been shown. The pointer reaches a control
// then only if both have it in the same place with the same content. It hits nothing if
// writtenAt reports false or the layout is no longer kept.
//
// CaptureInput and CapturePresentedInput may run on any goroutine.
func (r *Root) CaptureInput(event input.Event, writtenAt func(time.Time) (written, begun uint64, known bool)) CapturedInput {
	size, err := input.Validate(event)
	if err != nil {
		return CapturedInput{}
	}
	event = input.Stamp(event, time.Now())
	captured := CapturedInput{bytes: size, input: event, root: r}
	mouse, pointer := event.(input.Mouse)
	if !pointer || writtenAt == nil {
		return captured
	}
	// Ask the writer first. Whatever it has begun by then is in the history or pending.
	if written, begun, known := writtenAt(mouse.At); known {
		captured.aim = r.history().shownAt(mouse.At, written, begun)
	}
	return captured
}

// CapturePresentedInput ties synthetic pointer input to a layout that its source saw
// written, named by the sequence of this root's writer. The source must capture before it
// buffers. A layout that is no longer known returns a zero capture. Mouse.At only times the
// gesture.
func (r *Root) CapturePresentedInput(mouse input.Mouse, sequence uint64) CapturedInput {
	size, err := input.Validate(mouse)
	if err != nil {
		return CapturedInput{}
	}
	aimed, known := r.history().shownAs(sequence)
	if !known {
		return CapturedInput{}
	}
	return CapturedInput{bytes: size, input: input.Stamp(mouse, time.Now()), root: r, aim: aimed}
}

// Handle sends synthetic input to the last written layout. Input from the terminal needs
// [Root.CaptureInput], because its time alone does not say what had been written by then.
func (r *Root) Handle(event input.Event) bool {
	size, err := input.Validate(event)
	if err != nil {
		return false
	}
	return r.HandleInput(CapturedInput{bytes: size, input: event, root: r, aim: aim{frames: just(r.writtenGeometry())}})
}

// HandleInput sends captured input to targets that are still attached and eligible.
func (r *Root) HandleInput(event CapturedInput) bool {
	if r.mutable() != nil || event.root != r {
		return false
	}
	held := r.capture
	if held.endsOn(event.input) {
		// Callbacks can panic before the event is routed. The release must still end its own
		// gesture, and no newer one.
		defer r.finishCapture(held, r.resolve(held.target))
	}
	r.inputTurn = new(inputTurn)
	turn := r.inputTurn
	r.settleFocus()
	r.FlushNotifications()
	if r.inputTurn != turn || r.mutable() != nil {
		return true
	}
	var consumed bool
	if mouse, ok := event.input.(input.Mouse); ok {
		shown := event.aim.settled()
		if !r.current(shown) {
			shown = nil
		}
		consumed = r.mouse(mouse, shown)
	} else {
		consumed = r.keyboard(event.input)
	}
	return consumed || r.inputTurn != turn
}

// A repeat belongs to the press that started it. Only the key is kept, not the node or
// any text.
type repeatOrigin struct {
	target Target
	epoch  *keyboardEpoch
	chord  input.Chord
}

func (r *Root) foreignRepeat(origin *node, key input.Key) bool {
	stroke := repeatOrigin{origin.target(), origin.keyboardEpoch, key.Chord()}
	switch key.Transition {
	case input.Press:
		r.repeat = stroke
	case input.Release:
		if r.repeat.chord == stroke.chord {
			r.repeat = repeatOrigin{}
		}
	case input.Repeat:
		return r.repeat != stroke
	}
	return false
}

// keyboard routes input that follows focus. Shortcuts see a key first. A modal layer that
// has not been written as it is now gets nothing typed, which was meant for what the user
// could see. Terminal reports and focus notices still arrive.
func (r *Root) keyboard(event input.Event) bool {
	route := r.keyboardRoute(r.focus, r.modal())
	if len(route) == 0 {
		return false
	}
	origin := r.resolve(route[0])
	if key, ok := event.(input.Key); ok && r.foreignRepeat(origin, key) {
		return true
	}
	q := r.route(origin, event, nil)
	if q.shortcuts(event) {
		return true
	}
	if modal := r.modal(); modal != nil && typed(event) && !r.presented(modal) {
		return true
	}
	return q.bubble(event)
}

// typed reports whether a person entered event.
func typed(event input.Event) bool {
	switch event.(type) {
	case input.Key, input.Paste:
		return true
	default:
		return false
	}
}

// shortcuts offers a key to every node from the root down to the origin, including those
// around an active modal layer.
func (ir inputRoute) shortcuts(event input.Event) bool {
	if _, ok := event.(input.Key); !ok {
		return false
	}
	ir.crossesModal = true
	var path []*node
	for n := ir.root.resolve(ir.origin); n != nil; n = n.parent {
		path = append(path, n)
	}
	modal := ir.root.modal()
	for _, n := range slices.Backward(path) {
		if n == modal && !ir.root.presented(modal) {
			return true
		}
		if ir.offer(n, n.config.Shortcut, event).Consumed {
			return true
		}
	}
	return false
}

// A modal can reuse its children for a new decision, so both its content version and the
// attachments of the children must have been written.
func (r *Root) presented(modal *node) bool {
	if shown, ok := r.frames.written.lookup(modal.target()); !ok || shown.content != r.contentVersion(modal) {
		return false
	}
	for _, item := range modal.group.items {
		if _, ok := r.frames.written.lookup(item.Element.node.target()); !ok {
			return false
		}
	}
	return true
}

func (ir inputRoute) preview(start *node, event input.Event) bool {
	if ir.check(ir.origin) != nil {
		return true
	}
	var path []*node
	modal := ir.root.modal()
	if ir.pointer && modal != nil && !ir.root.currentGeometry(modal, ir.shown) {
		return true
	}
	for n := start; n != nil; n = n.parent {
		path = append(path, n)
		if n == modal {
			break
		}
	}
	for _, n := range slices.Backward(path) {
		if ir.offer(n, n.config.Preview, event).Consumed {
			return true
		}
	}
	return false
}

func (ir inputRoute) bubble(event input.Event) bool {
	n := ir.root.resolve(ir.origin)
	if n == nil || ir.preview(n, event) {
		return true
	}
	modal := ir.root.modal()
	for ; n != nil; n = n.parent {
		if ir.offer(n, n.config.Handle, event).Consumed {
			return true
		}
		if n == modal {
			break
		}
	}
	return false
}

func (ir inputRoute) offer(n *node, handle func(Event) EventResult, event input.Event) EventResult {
	if handle == nil {
		return EventResult{}
	}
	var placed placement
	if ir.pointer {
		var ok bool
		if placed, ok = ir.shown.lookup(n.target()); !ok {
			return EventResult{Consumed: true}
		}
	}
	return ir.dispatch(n, handle, event, placed.origin)
}

func (ir inputRoute) dispatch(n *node, handle func(Event) EventResult, event input.Event, origin image.Point) EventResult {
	target := n.target()
	if ir.check(target) != nil {
		return EventResult{Consumed: true}
	}
	if handle == nil {
		return EventResult{}
	}
	if mouse, ok := event.(input.Mouse); ok {
		mouse.Pos = mouse.Pos.Sub(origin)
		event = mouse
	}
	r := ir.root
	r.delivery = new(delivery)
	defer func() { r.delivery = nil }()
	delivered := Event{input: event, target: target, route: ir, delivery: r.delivery}
	result := handle(delivered)
	if delivered.checkDelivery() != nil {
		return EventResult{Consumed: true}
	}
	if result.Focus {
		_ = delivered.RequestFocus() // Not every element that uses a press can take focus.
		if !ir.pointer && ir.focusTurn != r.focusTurn {
			return EventResult{Consumed: true}
		}
	}
	if result.Capture {
		result.Consumed = true
		_ = delivered.Capture() // Other input than a press captures nothing.
	}
	if mouse, ok := event.(input.Mouse); ok && mouse.Action == input.MouseDown && r.capture.target == target && r.capture.phase == captureActive {
		result.Consumed = true
	}
	return result
}
