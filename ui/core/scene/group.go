package scene

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

type Item struct {
	Key     string
	Size    layout.Sizing
	Element Element
	// Paint supplies this child's appearance while in this relation. Nil uses
	// the element's own painter. Descendants are traversed in either case.
	Paint func(Frame)
	// Describe supplies this child's semantics while in this relation from the
	// element's own, such as the name a label beside it gives. The child is then
	// observable even when it declares nothing itself. Nil leaves its own semantics.
	Describe func(Semantic) Semantic
}

// Space is the room a group has for its items in the frame being painted, in the
// group's own coordinates.
type Space struct {
	image.Point
	origin image.Point
	frame  *layoutSnapshot
}

// Area is where element shows in this frame, so that a popup can stand beside what it
// belongs to. A frame paints a group before its items and the items in order: an
// element is found once it has been painted, and not if nothing of it is visible.
func (s Space) Area(element Element) (image.Rectangle, bool) {
	placed, ok := s.frame.lookup(element.Target())
	if !ok || placed.clip.Empty() {
		return image.Rectangle{}, false
	}
	return placed.clip.Sub(s.origin), true
}

// GroupConfig arranges children in two independent respects. Placement is
// Layout when set, otherwise full overlapping bounds for an overlay, otherwise a
// flow along Axis with Gap. Layout is pure and returns exactly one rectangle per
// item in the group's coordinates. Measurement, unless Element.Measure overrides
// it, is the largest child for an overlay, the flow's wanted extent for a flow,
// and for a custom Layout that is not an overlay, the children's extents summed
// along Axis with Gap between them.
type GroupConfig struct {
	Element ElementConfig
	Axis    layout.Axis
	Gap     int
	Items   []Item
	Overlay bool
	Modal   bool
	Layout  func(Space, []Item) []image.Rectangle
}

// validateArrangement refuses a gap that no arrangement would use, rather than
// letting a measurement silently ignore it.
func (cfg GroupConfig) validateArrangement() error {
	switch {
	case cfg.Gap < 0:
		return fmt.Errorf("%w: negative group gap %d", ErrInvalid, cfg.Gap)
	case cfg.Overlay && cfg.Gap != 0:
		return fmt.Errorf("%w: an overlay group has no gap", ErrInvalid)
	default:
		return nil
	}
}

// Group owns one ordered child relation. A Group must not be copied after first use.
type Group struct {
	_       identity.NoCopy
	element Element
	arrange arrangement
	items   []Item
}

// arrangement is the part of a GroupConfig a Group keeps; its element and items
// have owners of their own.
type arrangement struct {
	axis    layout.Axis
	gap     int
	overlay bool
	modal   bool
	layout  func(Space, []Item) []image.Rectangle
}

// NewGroup creates an ordered composition. It panics for an invalid axis or
// initial child relation, a negative gap, or a gap on an overlay.
func NewGroup(cfg GroupConfig) *Group {
	if err := cfg.Axis.Validate(); err != nil {
		panic(err)
	}
	if err := cfg.validateArrangement(); err != nil {
		panic(err)
	}
	g := &Group{arrange: arrangement{axis: cfg.Axis, gap: cfg.Gap, overlay: cfg.Overlay, modal: cfg.Modal, layout: cfg.Layout}}
	g.element = NewElement(cfg.Element)
	g.element.node.group = g
	if err := g.Set(cfg.Items...); err != nil {
		panic(err)
	}
	return g
}

func (g *Group) Element() Element { return g.element }

// Items returns a detached copy of the ordered child relation.
func (g *Group) Items() []Item { return slices.Clone(g.items) }

// At reads one current child relation without copying the collection. An
// out-of-range index returns a zero Item and false.
func (g *Group) At(index int) (Item, bool) {
	if index < 0 || index >= len(g.items) {
		return Item{}, false
	}
	return g.items[index], true
}

func (g *Group) checkSet(items []Item) (map[*node]bool, error) {
	if g.element.IsZero() {
		return nil, ErrInvalid
	}
	n := g.element.node
	if err := g.element.CheckMutation(); err != nil {
		return nil, err
	}
	keys := make(map[string]bool)
	children := make(map[*node]bool, len(items))
	for _, item := range items {
		child := item.Element.node
		if child == nil {
			return nil, fmt.Errorf("%w: empty child", ErrInvalid)
		}
		if children[child] || item.Key != "" && keys[item.Key] {
			return nil, ErrDuplicate
		}
		children[child] = true
		if item.Key != "" {
			keys[item.Key] = true
		}
		if err := checkChild(n, child); err != nil {
			return nil, err
		}
	}
	return children, nil
}

func checkChild(parent, child *node) error {
	if err := (Element{node: child}).CheckMutation(); err != nil {
		return err
	}
	for ancestor := parent; ancestor != nil; ancestor = ancestor.parent {
		if ancestor == child {
			return ErrCycle
		}
	}
	if child.parent != nil && child.parent != parent || child.root != nil && child.parent != parent {
		return ErrMounted
	}
	if parent.root != nil && child.root == nil {
		return parent.root.checkAttachment(child)
	}
	return nil
}

// Set validates the complete relation before changing it. Reordering retained
// children keeps their attachment; removal immediately revokes its generation.
// Attaching a child whose previous callbacks have not settled returns [ErrCleanupPending].
func (g *Group) Set(items ...Item) error {
	return g.Replace(nil, GroupItems{Group: g, Items: items})
}

func (g *Group) install(items []Item, children map[*node]bool) {
	n := g.element.node
	previous := g.items
	g.items = slices.Clone(items)
	for i := range g.items {
		g.items[i].Key = strings.Clone(g.items[i].Key)
	}
	for _, item := range previous {
		child := item.Element.node
		if !children[child] {
			if n.root != nil {
				n.root.detach(child)
			}
			child.parent = nil
		}
	}
	for _, item := range g.items {
		child := item.Element.node
		child.parent = n
		if n.root != nil && child.root == nil {
			n.root.attach(child)
		}
	}
}

type GroupItems struct {
	Group *Group
	Items []Item
}

// Replace installs either this group's relation or several of its direct child
// groups' relations together. Rejection changes nothing and never calls settle.
// Groups and children must be unique. A cross-parent move requires detaching first.
// An empty update list is a no-op.
//
// With the complete tree installed, settle may assign its controller's model.
// Further scene mutation and frame preparation are refused until notification.
// Scene observation runs on return, including during panic unwinding. Call notify
// inside settle to publish the completed model before running reentrant effects
// such as resolver cancellation. Repeated notifications have no effect. Like all
// scene mutation, settle and notify run synchronously on the owner goroutine.
// Calling notify inside a nested read-only projection panics with ErrBusy.
func (g *Group) Replace(settle func(notify func()), updates ...GroupItems) error {
	if err := g.replaceRelations(updates); err != nil || len(updates) == 0 {
		return err
	}
	r := g.element.node.root
	if settle == nil {
		if r != nil {
			r.Changed()
		}
		return nil
	}
	var depth *int
	if r != nil {
		depth = &r.observing
	} else {
		depth = &g.element.detachedOwner().observing
	}
	*depth++
	notify := func() {
		if depth == nil {
			return
		}
		if *depth != 1 {
			panic(ErrBusy)
		}
		*depth = 0
		depth = nil
		if owner := r; owner != nil {
			r = nil
			owner.Changed()
		}
	}
	defer notify()
	settle(notify)
	return nil
}

func (g *Group) replaceRelations(updates []GroupItems) error {
	if len(updates) == 1 && updates[0].Group == g {
		items := updates[0].Items
		children, err := g.checkSet(items)
		if err != nil {
			return err
		}
		g.install(items, children)
		return nil
	}
	children, err := g.checkChildItems(updates)
	if err != nil {
		return err
	}
	for i, update := range updates {
		update.Group.install(update.Items, children[i])
	}
	return nil
}

func (g *Group) checkChildItems(updates []GroupItems) ([]map[*node]bool, error) {
	if g.element.IsZero() {
		return nil, ErrInvalid
	}
	if err := g.element.CheckMutation(); err != nil {
		return nil, err
	}
	parent := g.element.node
	groups := make(map[*Group]bool, len(updates))
	claimed := make(map[*node]bool)
	children := make([]map[*node]bool, len(updates))
	for i, update := range updates {
		target := update.Group
		if target == nil || target.element.IsZero() || target.element.node.parent != parent {
			return nil, ErrInvalid
		}
		if groups[target] {
			return nil, ErrDuplicate
		}
		groups[target] = true
		relation, err := target.checkSet(update.Items)
		if err != nil {
			return nil, err
		}
		for child := range relation {
			if claimed[child] {
				return nil, ErrDuplicate
			}
			claimed[child] = true
		}
		children[i] = relation
	}
	return children, nil
}

// Move changes a retained child's position without unmounting it.
func (g *Group) Move(from, to int) error {
	if from < 0 || to < 0 || from >= len(g.items) || to >= len(g.items) {
		return ErrInvalid
	}
	items := g.Items()
	item := items[from]
	return g.Set(slices.Insert(slices.Delete(items, from, from+1), to, item)...)
}

func (g *Group) measure(axis layout.Axis, across int) int {
	if !g.arrange.overlay && g.arrange.layout == nil {
		flow, slots := g.flow()
		if axis == flow.Axis {
			return flow.Wanted(across, slots)
		}
		return flow.CrossWanted(across, slots)
	}
	if g.arrange.overlay || axis != g.arrange.axis {
		extent := 0
		for _, item := range g.items {
			extent = max(extent, item.Element.Measure(axis, across))
		}
		return extent
	}
	extent := 0
	for i, item := range g.items {
		if i != 0 {
			extent = layout.Sum(extent, g.arrange.gap)
		}
		extent = layout.Sum(extent, item.Element.Measure(axis, across))
	}
	return extent
}

func (g *Group) rectangles(space Space) []image.Rectangle {
	if g.arrange.layout != nil {
		rects := g.arrange.layout(space, g.Items())
		if len(rects) != len(g.items) {
			panic("scene: layout returned a different number of child rectangles")
		}
		// Nested layouts can reuse the same scratch slice during this traversal.
		return slices.Clone(rects)
	}
	if g.arrange.overlay {
		rects := make([]image.Rectangle, len(g.items))
		for i := range rects {
			rects[i] = image.Rectangle{Max: space.Point}
		}
		return rects
	}
	flow, slots := g.flow()
	return flow.Rects(space.Point, slots)
}

func (g *Group) flow() (layout.Flow, []layout.Slot) {
	slots := make([]layout.Slot, len(g.items))
	for i, item := range g.items {
		slots[i] = layout.Slot{Size: item.Size, Of: item.Element}
	}
	return layout.Flow{Axis: g.arrange.axis, Gap: g.arrange.gap}, slots
}
