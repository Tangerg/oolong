package scene

import (
	"cmp"
	"sync/atomic"

	"github.com/Tangerg/oolong/ui/internal/fifo"
)

const (
	defaultInputHistory     = 8
	defaultMaxPendingFrames = 8
)

type RootConfig struct {
	Element Element
	// InputHistory is how many layouts are kept for mouse reports that arrive late. Input
	// that was already captured keeps its own.
	InputHistory int
	// MaxPendingFrames is how many committed frames may wait to be written. Zero means the
	// default. Beyond it Prepare fails with [ErrBusy] before painting.
	MaxPendingFrames int
}

// Root owns the attachments, the focus, the pointer capture and the geometry of one scene.
// Its methods belong to the UI goroutine, except CaptureInput and CapturePresentedInput. A
// Root must not be copied after first use.
type Root struct {
	content               Element
	nodes                 map[NodeID]*node
	nextID                uint64
	modelRevision         uint64
	focus                 Target
	repeat                repeatOrigin
	previousKeyboardRoute []Target
	capture               capture
	hover                 Target
	scopes                []focusScope
	changes               chan struct{}
	notifications         fifo.Queue[lifecycleCall]
	flushing              bool
	preparing             bool
	observing             int
	closed                bool
	pending               *Prepared
	layout                *layoutSnapshot
	frames                frameLedger
	maxPendingFrames      int
	published             atomic.Pointer[inputGeometry]
	inputHistory          int
	geometryEpoch         *geometryEpoch
	namespace             *namespace
	delivery              *delivery
	inputTurn             *inputTurn
	focusTurn             *focusTurn
}

// A mark says nothing but which one it is, by its address. Each kind has a type of its own,
// so that none can be compared with another.
type (
	// namespace tells the node IDs of this root from those of others.
	namespace struct{ _ byte }
	// geometryEpoch lasts until [Root.InvalidateGeometry].
	geometryEpoch struct{ _ byte }
	// inputTurn lasts until the root handles its next input.
	inputTurn struct{ _ byte }
	// delivery lasts as long as one call of a handler.
	delivery struct{ _ byte }
	// focusTurn lasts until the focus moves.
	focusTurn struct{ _ byte }
	// keyboardEpoch lasts as long as a node stays on the way of the keyboard.
	keyboardEpoch struct{ _ byte }
)

func NewRoot(cfg RootConfig) (*Root, error) {
	if cfg.InputHistory < 0 || cfg.MaxPendingFrames < 0 {
		return nil, ErrInvalid
	}
	r := &Root{
		nodes: make(map[NodeID]*node), namespace: &namespace{},
		maxPendingFrames: cmp.Or(cfg.MaxPendingFrames, defaultMaxPendingFrames),
		inputHistory:     cmp.Or(cfg.InputHistory, defaultInputHistory),
	}
	// A focus predicate can see the new attachment and then panic. Nobody else has the
	// root yet, so revoke it without lifecycle callbacks.
	mounted := false
	defer func() {
		if !mounted {
			r.revoke()
			for call := range r.notifications.Values() {
				call.release()
			}
			r.notifications.Clear()
		}
	}()
	if err := r.SetContent(cfg.Element); err != nil {
		return nil, err
	}
	mounted = true
	return r, nil
}

func (r *Root) mutable() error {
	if r.closed {
		return ErrClosed
	}
	if r.settling() {
		return ErrBusy
	}
	return nil
}

// projecting reports that a frame is being painted or the scene observed.
func (r *Root) projecting() bool { return r.preparing || r.observing != 0 }

// settling reports that the model must not change, because it is being projected or a
// prepared frame is unsettled.
func (r *Root) settling() bool { return r.projecting() || r.pending != nil }

func (r *Root) Content() Element { return r.content }

// SetContent replaces the whole composition, or changes nothing if it fails. Content whose
// earlier detach was not delivered yet fails with [ErrCleanupPending].
func (r *Root) SetContent(element Element) error {
	if err := r.mutable(); err != nil {
		return err
	}
	if r.content == element {
		return nil
	}
	if element.node != nil {
		if element.node.parent != nil {
			return ErrMounted
		}
		if err := r.checkAttachment(element.node); err != nil {
			return err
		}
	}
	old := r.content
	r.content = element
	if old.node != nil {
		r.detach(old.node)
	}
	if element.node != nil {
		r.attach(element.node)
	}
	r.Changed()
	return nil
}

func (r *Root) checkAttachment(n *node) error {
	if err := (Element{node: n}).CheckMutation(); err != nil {
		return err
	}
	if n.root != nil {
		return ErrMounted
	}
	if n.lifecycle != 0 {
		return ErrCleanupPending
	}
	if n.group != nil {
		for _, item := range n.group.items {
			if err := r.checkAttachment(item.Element.node); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Root) attach(n *node) {
	if n.identityRoot != r.namespace {
		r.nextID++
		n.id, n.identityRoot = NodeID(r.nextID), r.namespace
		n.generation = 0
	}
	n.generation++
	n.root = r
	n.done = make(chan struct{})
	r.nodes[n.id] = n
	if n.config.Attached != nil {
		r.notify(n, n.config.Attached)
	}
	if n.group != nil {
		for _, item := range n.group.items {
			r.attach(item.Element.node)
		}
	}
}

func (r *Root) detach(n *node) {
	previous := n.target()
	if r.focus == previous {
		r.setFocus(Target{}, nil)
	}
	delete(r.nodes, n.id)
	n.root = nil
	n.keyboardEpoch = new(keyboardEpoch)
	close(n.done)
	n.done = nil
	if r.capture.target == previous {
		held := r.capture
		r.capture.phase = captureRevoked
		if held.phase != captureRevoked && n.config.Handle != nil {
			r.notify(n, func() { held.cancel(n) })
		}
	}
	if r.hover == previous {
		r.revokeHover(n)
	}
	if n.group != nil {
		for _, item := range n.group.items {
			r.detach(item.Element.node)
		}
	}
	if n.config.Detached != nil {
		r.notify(n, n.config.Detached)
	}
}

func (r *Root) resolve(target Target) *node {
	if r.closed || target.root != r {
		return nil
	}
	n := r.nodes[target.node]
	if n == nil || n.generation != target.generation || n.config.Part != target.part {
		return nil
	}
	return n
}

// Owns reports whether target belongs to this root, attached or not.
func (r *Root) Owns(target Target) bool { return target.root == r }

func (r *Root) Valid(target Target) bool { return r.resolve(target) != nil }

// project keeps read from changing the scene, so a question about a target cannot detach
// it.
func (r *Root) project[T any](read func() T) T {
	if r.pending != nil {
		panic(ErrBusy)
	}
	return readOnly(&r.observing, read)
}

func readOnly[T any](depth *int, read func() T) T {
	*depth++
	defer func() { *depth-- }()
	return read()
}

const (
	eligible eligibility = iota
	// disabled means that the node or an ancestor is not enabled.
	disabled
	// outsideModal means that an active modal layer does not contain the node.
	outsideModal
)

// lifecycleCall keeps a detached controller from being attached again until its callback has
// returned or panicked.
type lifecycleCall struct {
	owner *node
	run   func()
}

func (r *Root) notify(n *node, run func()) {
	n.lifecycle++
	r.notifications.Push(lifecycleCall{owner: n, run: run})
}

func (c lifecycleCall) release() { c.owner.lifecycle-- }

func (c lifecycleCall) deliver() {
	defer c.release()
	c.run()
}

// FlushNotifications delivers what happened since the last call. Call it between turns,
// never while a frame is being prepared or committed. A notification may change the scene.
func (r *Root) FlushNotifications() {
	if r.flushing || r.settling() {
		return
	}
	r.flushing = true
	defer func() {
		r.flushing = false
		// A closed scene may never get another turn, so finish the cleanup even after a panic.
		if r.closed && r.notifications.Len() != 0 {
			r.FlushNotifications()
		}
	}()
	for remaining := r.notifications.Len(); r.notifications.Len() > 0 && (remaining > 0 || r.closed); remaining-- {
		// A callback may leave a prepared frame behind, and the model must not change until
		// that is settled.
		if r.pending != nil {
			return
		}
		// Take only this callback. A panic must not lose the ones after it, and a nested flush
		// must not overtake them.
		call, _ := r.notifications.Pop()
		call.deliver()
	}
}

// Changed reports a completed change of the model. It panics during a projection and while a
// prepared frame is unsettled.
func (r *Root) Changed() {
	if r.closed {
		return
	}
	if err := r.mutable(); err != nil {
		panic(err)
	}
	// Focus predicates can panic. Observers must know of the new model before they run.
	r.modelRevision++
	r.signal()
	r.settleFocus()
}

func (r *Root) signal() {
	if r.changes != nil {
		close(r.changes)
		r.changes = nil
	}
}

// Changes closes on the next change of the model, the layout or what was written. After Close
// it is always closed.
func (r *Root) Changes() <-chan struct{} {
	if r.closed {
		return closedSignal
	}
	if r.changes == nil {
		r.changes = make(chan struct{})
	}
	return r.changes
}

// Close detaches everything. Every cleanup runs even if one panics. Close itself panics during
// a projection and while a prepared frame is unsettled.
func (r *Root) Close() {
	if !r.closed {
		if err := r.mutable(); err != nil {
			panic(err)
		}
		r.revoke()
	}
	r.FlushNotifications()
}

func (r *Root) revoke() {
	if r.content.node != nil {
		r.detach(r.content.node)
	}
	r.content = Element{}
	r.closed = true
	r.nodes = nil
	r.capture = capture{}
	r.scopes = nil
	r.previousKeyboardRoute = nil
	r.layout = nil
	r.frames.inFlight, r.frames.written = nil, nil
	r.published.Store(nil)
	r.signal()
}
