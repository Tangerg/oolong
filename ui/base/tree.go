package base

import (
	"context"
	"slices"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/retention"
)

// Tree shows items as a hierarchy, one per row, with branches that open and close. The
// items are a flat list in the order of the fully open tree, and Depth in [TreeConfig]
// gives the level of each. Create it with [NewTree]. A Tree must not be copied after first
// use.
type Tree[T any] struct {
	collection[T]
	depth  func(T) int
	indent int
	// nodes has an entry for each item. order lists the items that no closed branch hides,
	// so it always ascends.
	nodes []treeNode
}

type treeNode struct {
	depth int
	// end is the index of the next item that is not below this one.
	end  int
	open bool
}

const treeIndent = 2

type TreeConfig[T any] struct {
	RowsConfig[T]
	// Depth returns the level of an item. Its parent is the nearest item before it with a
	// smaller level, so levels may skip numbers. Nil puts all items at the top. It must be
	// pure.
	Depth func(item T) int
	// Indent is the number of columns per level. Zero means two.
	Indent int
}

// NewTree panics for a negative MaxRows or Indent and for two items with the same key.
func NewTree[T any](config TreeConfig[T]) *Tree[T] {
	requireNonNegative("tree Indent", config.Indent)
	t := &Tree[T]{depth: config.Depth, indent: config.Indent}
	if t.indent == 0 {
		t.indent = treeIndent
	}
	t.configure(config.RowsConfig, rowsPolicy[T, string]{describe: t.describeNode, paint: t.paintNode, handle: t.turn})
	t.present(config.RowsConfig, treeKeys, func() scene.Semantic {
		return scene.Semantic{Role: scene.RoleTree}
	}, t.branchAction(true), t.branchAction(false))
	t.SetItems(config.Items)
	return t
}

// SetItems replaces the items. The cursor and the open branches stay with their items. If
// the cursor's item is hidden, the cursor moves to the closed branch, and if it is gone,
// the row stays. Two items with the same key panic. After any panic the tree is unchanged.
func (t *Tree[T]) SetItems(items []T) {
	requireMutable(t.element)
	var nodes []treeNode
	cursor := -1
	t.element.ReadOnly(func() {
		successor := t.successors(items)
		nodes = hierarchy(items, t.depth)
		for at, node := range t.nodes {
			if !node.open {
				continue
			}
			if next := successor(at); next >= 0 {
				nodes[next].open = nodes[next].branch(next)
			}
		}
		if t.Shown() != 0 {
			cursor = successor(t.place(t.cursor))
		}
	})
	t.publish(func() ([]int, int) {
		t.adopt(own(t.items, items))
		t.nodes = nodes
		order := visible(nil, nodes, 0, len(nodes))
		if cursor < 0 {
			return order, t.cursor
		}
		return order, covering(order, cursor)
	})
}

// hierarchy finds the ancestors with a stack, which each item enters and leaves once.
func hierarchy[T any](items []T, depth func(T) int) []treeNode {
	type ancestor struct{ at, depth int }
	var around []ancestor
	nodes := make([]treeNode, len(items))
	for at, item := range items {
		level := 0
		if depth != nil {
			level = depth(item)
		}
		for len(around) > 0 && around[len(around)-1].depth >= level {
			nodes[around[len(around)-1].at].end = at
			around = around[:len(around)-1]
		}
		nodes[at] = treeNode{depth: len(around), end: len(items)}
		around = append(around, ancestor{at, level})
	}
	return nodes
}

func (n treeNode) branch(at int) bool { return n.end > at+1 }

// visible appends the items in [first, end) that no closed branch among them hides.
func visible(order []int, nodes []treeNode, first, end int) []int {
	for at := first; at < end; {
		order = append(order, at)
		if nodes[at].open {
			at++
		} else {
			at = nodes[at].end
		}
	}
	return order
}

// covering returns the row of an item or of the closed branch that hides it, which is the
// last row before it.
func covering(order []int, at int) int {
	row, shown := slices.BinarySearch(order, at)
	if !shown {
		row--
	}
	return row
}

func (t *Tree[T]) describeNode(at int, row Row[T]) Row[T] {
	node := t.nodes[at]
	row.Depth, row.Branch, row.Open = node.depth, node.branch(at), node.open
	return row
}

// Open opens the branch on a row and reports whether it was closed.
func (t *Tree[T]) Open(row int) bool { return t.set(row, true) }

// Close closes the branch on a row and reports whether it was open. A cursor inside moves
// to the branch.
func (t *Tree[T]) Close(row int) bool { return t.set(row, false) }

func (t *Tree[T]) set(row int, open bool) bool {
	requireMutable(t.element)
	at, ok := t.branchAt(row)
	if !ok || t.nodes[at].open == open {
		return false
	}
	t.publish(func() ([]int, int) {
		node, cursor, order := &t.nodes[at], t.place(t.cursor), t.order
		node.open = open
		if open {
			order = slices.Insert(order, row+1, visible(nil, t.nodes, at+1, node.end)...)
		} else {
			end, _ := slices.BinarySearch(order, node.end)
			order = retention.Trim(slices.Delete(order, row+1, end))
		}
		return order, covering(order, cursor)
	})
	return true
}

// branchAt returns the index of the item on a row, if it is a branch.
func (t *Tree[T]) branchAt(row int) (at int, ok bool) {
	if row < 0 || row >= t.Shown() {
		return 0, false
	}
	at = t.place(row)
	return at, t.nodes[at].branch(at)
}

// turn also moves the cursor: expanding an open branch enters it, and collapsing anything
// else goes to its parent.
func (t *Tree[T]) turn(row int, action keymap.Action) bool {
	switch action {
	case Expand:
		return t.Open(row) || t.into(row)
	case Collapse:
		return t.Close(row) || t.out(row)
	case Toggle:
		return t.Open(row) || t.Close(row)
	default:
		return false
	}
}

func (t *Tree[T]) into(row int) bool {
	if _, ok := t.branchAt(row); !ok {
		return false
	}
	t.Select(row + 1)
	return true
}

func (t *Tree[T]) out(row int) bool {
	if row < 0 || row >= t.Shown() {
		return false
	}
	depth := t.nodes[t.place(row)].depth
	for above := row - 1; above >= 0; above-- {
		if t.nodes[t.place(above)].depth < depth {
			t.Select(above)
			return true
		}
	}
	return false
}

func (t *Tree[T]) paintNode(view RowView, row Row[T]) {
	style := view.Band(row.Selected)
	width, _ := view.Size()
	if row.Depth > width/t.indent {
		return
	}
	x := row.Depth * t.indent
	mark, columns := view.Look.branchMark(row.Branch, row.Open)
	view.label(x, mark, nil, view.Look.Subtle.Merge(style))
	if row.Branch {
		view.Target(grid.Area(x, 0, columns, 1), Toggle)
	}
	view.label(x+columns, row.Text, row.Match.At, style)
}

func (t *Tree[T]) branchAction(open bool) scene.ActionBinding {
	id, label := scene.ActionCollapse, "Collapse branch"
	if open {
		id, label = scene.ActionExpand, "Expand branch"
	}
	return scene.NewAction(scene.ActionConfig[CollectionIndex, bool]{
		ID: id, Label: label,
		Availability: func(address CollectionIndex) scene.Availability {
			if availability := t.rowAvailability(address); availability.Disabled() {
				return availability
			}
			if _, ok := t.branchAt(address.Index); !ok {
				return scene.Unavailable("item is not a branch")
			}
			return scene.Availability{}
		},
		Run: func(_ context.Context, address CollectionIndex) (scene.ActionResult[bool], error) {
			state := scene.AppliedIf(t.set(address.Index, open))
			return scene.ActionResult[bool]{State: state, Value: open}, nil
		},
	}).Binding()
}
