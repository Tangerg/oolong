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

// RootConfig supplies one scene and the bounded history used to resolve timestamped physical input.
type RootConfig struct {
	Element Element
	// InputHistory bounds admitted geometry retained for host-buffered mouse reports.
	// Already captured inputs retain their own immutable snapshot separately.
	InputHistory int
	// MaxPendingFrames bounds admitted frames awaiting writer confirmation,
	// including frames whose coordinates were invalidated before confirmation.
	// Zero selects the package default. Prepare returns ErrBusy at capacity,
	// before painting.
	MaxPendingFrames int
}

// Root is the sole owner of live attachment, actual focus, capture and geometry.
// Except CaptureInput and CapturePresentedInput, its operations run on the UI owner sequence.
// A Root must not be copied after first use.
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
	geometryEpoch         *byte
	namespace             *namespace
	delivery              *byte
	inputTurn             *byte
	focusTurn             *byte
}

type namespace struct{ _ byte }

func NewRoot(cfg RootConfig) (*Root, error) {
	if cfg.InputHistory < 0 || cfg.MaxPendingFrames < 0 {
		return nil, ErrInvalid
	}
	r := &Root{
		nodes: make(map[NodeID]*node), namespace: &namespace{},
		maxPendingFrames: cmp.Or(cfg.MaxPendingFrames, defaultMaxPendingFrames),
		inputHistory:     cmp.Or(cfg.InputHistory, defaultInputHistory),
	}
	// A focus predicate can observe a provisional attachment and then unwind
	// the constructor. Revoke its lease without publishing lifecycle callbacks
	// from a root that never became available to its owner.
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

// projecting reports a pure phase: a frame being painted or a read-only observation.
func (r *Root) projecting() bool { return r.preparing || r.observing != 0 }

// settling reports that the model is not the root's to change: it is being
// projected, or a prepared frame still awaits its commit or abort.
func (r *Root) settling() bool { return r.projecting() || r.pending != nil }

func (r *Root) Content() Element { return r.content }

// SetContent replaces the composition after validating its entire attachment relation.
// It returns [ErrCleanupPending] if a previous generation still has callbacks to deliver.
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
	n.keyboardEpoch = new(byte)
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

// Owns checks the target namespace without claiming that its attachment remains alive.
func (r *Root) Owns(target Target) bool { return target.root == r }

func (r *Root) Valid(target Target) bool { return r.resolve(target) != nil }

// project applies the same read barrier to eligibility and preconditions as to
// painting and observation. A query cannot detach the target it is authorizing.
func (r *Root) project[T any](read func() T) T {
	if r.pending != nil {
		panic(ErrBusy)
	}
	return readOnly(&r.observing, read)
}

// Nesting distinguishes the owner's settlement borrow from projections entered inside it.
func readOnly[T any](depth *int, read func() T) T {
	*depth++
	defer func() { *depth-- }()
	return read()
}

const (
	eligible eligibility = iota
	// disabled means the node's own or an ancestor's Enabled refuses it.
	disabled
	// outsideModal means an active modal layer does not contain the node.
	outsideModal
)

// A queued lifecycle callback still owns access to its controller even after
// detach revokes routing. Hold that generation through callback return, including
// reentrant mutation, panic and Goexit; other nodes have no such obligation.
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

// FlushNotifications runs settlement notifications after the operation that
// produced them has completed. Runtime owners call it between owner turns, never
// while a frame is prepared or admitted. Notifications may schedule new work.
func (r *Root) FlushNotifications() {
	if r.flushing || r.settling() {
		return
	}
	r.flushing = true
	defer func() {
		r.flushing = false
		// A closed runtime may never have another owner turn. Even while
		// unwinding a failed callback, finish every revoked generation's cleanup.
		if r.closed && r.notifications.Len() != 0 {
			r.FlushNotifications()
		}
	}()
	for remaining := r.notifications.Len(); r.notifications.Len() > 0 && (remaining > 0 || r.closed); remaining-- {
		// A callback may leave the next frame prepared. Its model must stay
		// unchanged until that candidate settles, including during this flush.
		if r.pending != nil {
			return
		}
		// Claim only this callback. A panic or Goexit must not discard its
		// successors, and a recursive flush must not overtake them.
		call, _ := r.notifications.Pop()
		call.deliver()
	}
}

// Changed registers one completed model transition and wakes observers.
// It panics when called during a pure phase or while a prepared candidate awaits settlement.
func (r *Root) Changed() {
	if r.closed {
		return
	}
	if err := r.mutable(); err != nil {
		panic(err)
	}
	// Focus predicates can exit abnormally; the installed model must already
	// have its new observation revision and wakeup before they run.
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

// Changes subscribes to the next model, layout or write transition. All
// current observers share one channel. After Close it is always closed.
func (r *Root) Changes() <-chan struct{} {
	if r.closed {
		return closedSignal
	}
	if r.changes == nil {
		r.changes = make(chan struct{})
	}
	return r.changes
}

// Close revokes every attachment and clears routing state. Every pending cleanup runs even if another callback exits abnormally.
// It panics during a pure phase or while a prepared candidate awaits settlement; abort that candidate first.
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
