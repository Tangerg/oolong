// Package scene composes elements into a tree and owns what they share: attachment, geometry,
// focus, pointer capture and semantic actions. Application state stays with the controllers
// that supply the elements.
package scene

import (
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
)

var (
	ErrDetached = errors.New("scene: element is not attached")
	ErrMounted  = errors.New("scene: element is already attached")
	// ErrCleanupPending means that the element still has callbacks of its previous
	// attachment to deliver. Flush the notifications of that root and try again.
	ErrCleanupPending = errors.New("scene: previous attachment cleanup pending")
	ErrStale          = errors.New("scene: target attachment has expired")
	ErrBusy           = errors.New("scene: mutation during presentation or observation")
	ErrClosed         = errors.New("scene: root is closed")
	ErrUnavailable    = errors.New("scene: target is unavailable")
	ErrDuplicate      = errors.New("scene: duplicate child or key")
	ErrCycle          = errors.New("scene: attachment cycle")
	ErrInvalid        = errors.New("scene: invalid configuration")
)

// NodeID identifies a node within one scene.
type (
	NodeID uint64
	// Generation counts the attachments of a node.
	Generation uint64
	// PartID identifies a part of a component.
	PartID string
)

// Target is one attachment of an element. It ends with that attachment, and a later element
// with the same key is another target.
type Target struct {
	node       NodeID
	generation Generation
	part       PartID
	root       *Root
}

func (t Target) Node() NodeID { return t.node }

func (t Target) Generation() Generation { return t.generation }

func (t Target) Part() PartID { return t.part }

func (t Target) IsZero() bool { return t.root == nil || t.node == 0 }

// Valid reports whether the target is still attached. It must be called on the UI goroutine.
func (t Target) Valid() bool { return t.root != nil && t.root.resolve(t) != nil }

// Element is a handle to a node. Copies are the same element.
type Element struct{ node *node }

// ElementConfig describes an element. Every field is optional. Functions that only answer a
// question must be pure.
type ElementConfig struct {
	Key     string
	Part    PartID
	Measure layout.MeasureFunc
	Paint   func(Frame)
	// Shortcut sees every key for something inside this element first, before any Preview
	// and from the root down. It also runs while a modal layer inside this element has the
	// keyboard. It is for commands that must work behind a dialog, such as quitting.
	Shortcut  func(Event) EventResult
	Preview   func(Event) EventResult
	Handle    func(Event) EventResult
	Focusable func() bool
	// Autofocus makes the first focusable element in here the one where focus starts,
	// ahead of those outside. An editor below a scrolling log can start with the keys that
	// way.
	Autofocus bool
	Enabled   func() bool
	// Content tells apart what the element shows over time, so that a pointer aimed at the
	// old content does not hit the new. Without it the attachment alone counts. Any change
	// ends every hit and drag, so an element with several parts leaves it out and asks for
	// the part under the pointer with [Event.Read].
	Content func() ContentVersion
	// Semantics describes the element for observation, which then has a node even if the
	// description is empty. Leave it out for an element that is only structure.
	Semantics func() Semantic
	Actions   []ActionBinding
	// FocusChanged hears that focus came inside this element or left it. Moving from one
	// element inside to another is neither, and a focus that came back before the report is
	// not reported.
	FocusChanged func(within bool)
	// Attached and Detached run after the change that brought the element into a scene or
	// took it out. Every Attached is followed by its Detached, even if the element had left
	// before either was delivered. End work that nobody can see any more in Detached.
	Attached func()
	Detached func()
}

type node struct {
	config        ElementConfig
	group         *Group
	parent        *node
	root          *Root
	identityRoot  *namespace
	id            NodeID
	generation    Generation
	done          chan struct{}
	keyboardEpoch *keyboardEpoch
	observing     int
	// lifecycle counts callbacks queued or running for this attachment.
	lifecycle int
	// focusReported is what FocusChanged heard last.
	focusReported bool
}

// NewElement panics for an empty or duplicated action identifier.
func NewElement(cfg ElementConfig) Element {
	seen := make(map[ActionID]bool, len(cfg.Actions))
	for _, action := range cfg.Actions {
		if action.ID() == "" || seen[action.ID()] {
			panic("scene: empty or duplicate action identifier")
		}
		seen[action.ID()] = true
	}
	cfg.Key = strings.Clone(cfg.Key)
	cfg.Part = PartID(strings.Clone(string(cfg.Part)))
	cfg.Actions = slices.Clone(cfg.Actions)
	return Element{node: &node{config: cfg}}
}

// Passive configures an element that draws content and takes neither input nor focus. It
// panics without content.
func Passive(content grid.Drawable) ElementConfig {
	if grid.IsNilDrawable(content) {
		panic("scene: passive element requires content")
	}
	return ElementConfig{
		Measure: layout.MeasureRows(content.HeightForWidth),
		Paint:   func(frame Frame) { content.Draw(frame.View) },
	}
}

func (e Element) IsZero() bool { return e.node == nil }

func (e Element) Key() string {
	if e.node == nil {
		return ""
	}
	return e.node.config.Key
}

// Target returns the current attachment, or zero if there is none.
func (e Element) Target() Target {
	if e.node == nil || e.node.root == nil {
		return Target{}
	}
	return e.node.target()
}

func (e Element) Alive() bool { return !e.Target().IsZero() }

// HasBeenAttached tells an element whose attachment ended from one that never had any.
func (e Element) HasBeenAttached() bool { return e.node != nil && e.node.identityRoot != nil }

func (e Element) Focused() bool {
	return e.node != nil && e.node.root != nil && e.node.root.focus == e.node.target()
}

func (e Element) FocusedWithin() bool {
	if e.node == nil || e.node.root == nil {
		return false
	}
	return containsNode(e.node, e.node.root.resolve(e.node.root.focus))
}

// KeyboardLease lasts as long as its receiver is attached and focus stays inside the
// receiver. If the receiver is not an ancestor of the focused element, the lease follows that
// element instead. Without focus the active modal layer or the root content counts as
// focused. A lease that ended never comes back. For an element outside a scene the lease
// lasts until it is attached.
type KeyboardLease struct {
	element Element
	target  Target
	scope   Target
	epoch   *keyboardEpoch
}

func (e Element) KeyboardLease() KeyboardLease {
	if e.node == nil {
		return KeyboardLease{}
	}
	lease := KeyboardLease{element: e, target: e.Target(), epoch: e.node.keyboardEpoch}
	if r := e.node.root; r != nil {
		route := r.keyboardRoute(r.focus, r.modal())
		if len(route) == 0 {
			return KeyboardLease{}
		}
		lease.scope = lease.target
		if !slices.Contains(route, lease.scope) {
			lease.scope = route[0]
		}
		scope := r.resolve(lease.scope)
		if scope == nil {
			return KeyboardLease{}
		}
		lease.epoch = scope.keyboardEpoch
	}
	return lease
}

func (l KeyboardLease) Valid() bool {
	n := l.element.node
	if n == nil {
		return false
	}
	if l.target.IsZero() {
		return n.root == nil && n.keyboardEpoch == l.epoch
	}
	r := l.target.root
	scope := r.resolve(l.scope)
	if r.resolve(l.target) != n || scope == nil || scope.keyboardEpoch != l.epoch {
		return false
	}
	return slices.Contains(r.keyboardRoute(r.focus, r.modal()), l.scope)
}

// FocusNext lets a delayed key operation move focus while the lease lasts.
func (l KeyboardLease) FocusNext() bool {
	return l.target.root != nil && l.Valid() && l.target.root.FocusNext()
}

// FocusPrev is [KeyboardLease.FocusNext] in the other direction.
func (l KeyboardLease) FocusPrev() bool {
	return l.target.root != nil && l.Valid() && l.target.root.FocusPrev()
}

// RequestFocusFirst moves focus to the first target inside e that can take it. Without one
// it fails with [ErrUnavailable] and focus stays where it is.
func (e Element) RequestFocusFirst() error {
	if e.node == nil || e.node.root == nil {
		return ErrDetached
	}
	r := e.node.root
	if err := r.mutable(); err != nil {
		return err
	}
	var target Target
	active := r.modal()
	r.walk(e.node, func(n *node) bool {
		if r.focusableIn(n, active) {
			target = n.target()
			return false
		}
		return true
	})
	if target.IsZero() {
		return ErrUnavailable
	}
	return r.RequestFocus(target)
}

// Attachment is one attachment of an element that any goroutine can watch.
type Attachment struct {
	target Target
	done   <-chan struct{}
}

var closedSignal = func() <-chan struct{} { done := make(chan struct{}); close(done); return done }()

func (e Element) Attachment() Attachment {
	if e.node == nil || e.node.root == nil {
		return Attachment{}
	}
	return Attachment{target: e.node.target(), done: e.node.done}
}

func (a Attachment) Target() Target { return a.target }

// Done closes when the attachment ends, before any notification of it. For an empty
// Attachment it is closed.
func (a Attachment) Done() <-chan struct{} {
	if a.done == nil {
		return closedSignal
	}
	return a.done
}

func (e Element) RequestFocus() error {
	if e.node == nil || e.node.root == nil {
		return ErrDetached
	}
	return e.node.root.RequestFocus(e.node.target())
}

// Invalidate reports that the controller of e changed its model. It panics during a
// projection.
func (e Element) Invalidate() {
	if err := e.CheckMutation(); err != nil {
		panic(err)
	}
	if e.node != nil && e.node.root != nil {
		e.node.root.Changed()
	}
}

// CheckMutation reports why a controller must not change its model now. It also works before
// the element is attached.
func (e Element) CheckMutation() error {
	if e.node == nil {
		return nil
	}
	if e.node.root != nil {
		return e.node.root.mutable()
	}
	if e.detachedOwner().observing != 0 {
		return ErrBusy
	}
	return nil
}

// CheckProjection reports why a controller must not derive its presentation in frame. The
// element must be attached to the scene of frame. Preparing a frame may stage geometry; a
// read-only projection and an unsettled frame may not.
func (e Element) CheckProjection(frame Frame) error {
	if e.node == nil {
		return ErrDetached
	}
	if e.node.root == nil {
		if e.detachedOwner().observing != 0 {
			return ErrBusy
		}
		return ErrDetached
	}
	if e.node.root.observing != 0 || e.node.root.pending != nil {
		return ErrBusy
	}
	if err := frame.checkProjection(); err != nil {
		return err
	}
	if e.node.root != frame.lease.tx.root {
		return ErrInvalid
	}
	return nil
}

// ReadOnly runs read while the composition and its controllers must not change. Calls nest,
// and a panic ends the phase before it propagates. It panics for an empty element, a nil read
// and an unsettled frame.
func (e Element) ReadOnly(read func()) {
	if e.node == nil || read == nil {
		panic(ErrInvalid)
	}
	e.project(func() struct{} { read(); return struct{}{} })
}

func (e Element) project[T any](read func() T) T {
	if e.node.root != nil {
		return e.node.root.project(read)
	}
	return readOnly(&e.detachedOwner().observing, read)
}

func (e Element) detachedOwner() *node {
	owner := e.node
	for owner.parent != nil {
		owner = owner.parent
	}
	return owner
}

// SetPaint sets the painter of a part before it is attached. It panics for a zero or attached
// element and during a projection.
func (e Element) SetPaint(paint func(Frame)) {
	e.configure().Paint = paint
}

// configure is the rule for every setter of an unattached element. It panics with
// [ErrInvalid], [ErrMounted] or [ErrBusy].
func (e Element) configure() *ElementConfig {
	if e.node == nil {
		panic(ErrInvalid)
	}
	if err := e.CheckMutation(); err != nil {
		panic(err)
	}
	if e.node.root != nil {
		panic(ErrMounted)
	}
	return &e.node.config
}

// SetMeasure sets the measurement before the element is attached. measure must be pure. It
// panics as [Element.SetPaint] does.
func (e Element) SetMeasure(measure layout.MeasureFunc) {
	e.configure().Measure = measure
}

// SetAutofocus sets [ElementConfig.Autofocus]. It panics as [Element.SetPaint] does.
func (e Element) SetAutofocus(autofocus bool) {
	e.configure().Autofocus = autofocus
}

// SetFocusable sets when the element takes focus, or never if nil. A list beside an input
// can stay clickable that way while the input keeps the keys. focusable must be pure. It
// panics as [Element.SetPaint] does.
func (e Element) SetFocusable(focusable func() bool) {
	e.configure().Focusable = focusable
}

// Measure returns the extent the element asks for. A group without a measurement of its own
// measures its items. It panics for an invalid axis and while a prepared frame is unsettled.
func (e Element) Measure(axis layout.Axis, across int) int {
	if err := axis.Validate(); err != nil {
		panic(err)
	}
	if e.node == nil {
		return 0
	}
	return e.project(func() int {
		if measure := e.node.config.Measure; measure != nil {
			return max(0, measure(axis, max(0, across)))
		}
		if e.node.group != nil {
			return e.node.group.measure(axis, max(0, across))
		}
		return 0
	})
}

func (n *node) relation() Item {
	if n != nil && n.parent != nil {
		for _, item := range n.parent.group.items {
			if item.Element.node == n {
				return item
			}
		}
	}
	return Item{Element: Element{node: n}}
}

func (n *node) target() Target {
	return Target{node: n.id, generation: n.generation, part: n.config.Part, root: n.root}
}
