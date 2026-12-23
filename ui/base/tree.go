package base

import (
	"context"
	"slices"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/retention"
)

// Tree shows a hierarchy one item to a row. It owns which branches are open, the
// cursor and scrolling. The items are a flat list in the order a fully open tree shows
// them, and [TreeConfig.Depth] says how deep each one is.
// Construct it with [NewTree]. A Tree must not be copied after first use.
type Tree[T any] struct {
	rows[T]
	depth  func(T) int
	indent int
	// nodes hold the place of each item in the hierarchy. The rows' order lists the
	// items that no closed branch hides, so it always ascends.
	nodes []treeNode
}

type treeNode struct {
	// depth counts the items this one is under.
	depth int
	// end is the first item after everything under this one.
	end  int
	open bool
}

// treeIndent is the columns to a level when TreeConfig leaves the indent zero.
const treeIndent = 2

type TreeConfig[T any] struct {
	RowsConfig[T]
	// Depth says how deep an item is. An item is under the nearest one before it with
	// a smaller depth, so only the comparison matters: any numbers describe a tree. Nil
	// puts every item at the top. It must be observationally pure.
	Depth func(item T) int
	// Indent is the columns a level moves the default row. Zero means two.
	Indent int
}

// NewTree panics for a negative Indent or two items that share a key.
func NewTree[T any](config TreeConfig[T]) *Tree[T] {
	requireNonNegative("tree Indent", config.Indent)
	t := &Tree[T]{depth: config.Depth, indent: config.Indent}
	if t.indent == 0 {
		t.indent = treeIndent
	}
	t.configure(config.RowsConfig, rowsPolicy[T]{
		describe: t.describeNode, paint: t.paintNode, own: t.turn, click: Activate,
	})
	t.present(config.RowsConfig, treeKeys, func() scene.Semantic {
		return scene.Semantic{Role: scene.RoleTree}
	}, t.branchAction(true), t.branchAction(false))
	t.SetItems(config.Items)
	return t
}

// SetItems replaces the hierarchy. The cursor and every open branch stay with their
// items; a cursor whose item is hidden moves to the branch that hides it, and one
// whose item is gone keeps its row. The slice is copied. A panic from a callback, or
// for two items that share a key, leaves the tree as it was.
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
			cursor = successor(t.source(t.cursor))
		}
	})
	t.publish(func() ([]int, int) {
		t.items, t.nodes = own(t.items, items), nodes
		order := visible(nil, nodes, 0, len(nodes))
		if cursor < 0 {
			return order, t.cursor
		}
		return order, covering(order, cursor)
	})
}

// hierarchy finds what each item is under. Only the items around the current one can
// still gain anything, and each leaves that chain once.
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

// branch reports whether anything is under the item at a place in the source.
func (n treeNode) branch(at int) bool { return n.end > at+1 }

// visible appends the items from first to end that no closed branch among them hides.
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

// covering is the row of an item, or of the closed branch that hides it: everything
// between the two is hidden as well.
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

// Open shows what is directly under the branch on a row and reports whether that
// changed anything. The cursor stays on its item.
func (t *Tree[T]) Open(row int) bool { return t.set(row, true) }

// Close hides everything under the branch on a row and reports whether that changed
// anything. A cursor inside it moves to the branch.
func (t *Tree[T]) Close(row int) bool { return t.set(row, false) }

func (t *Tree[T]) set(row int, open bool) bool {
	requireMutable(t.element)
	at, ok := t.branchAt(row)
	if !ok || t.nodes[at].open == open {
		return false
	}
	t.publish(func() ([]int, int) {
		node, cursor, order := &t.nodes[at], t.source(t.cursor), t.order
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

// branchAt is the place among the items of the branch on a row, if there is one there.
func (t *Tree[T]) branchAt(row int) (at int, ok bool) {
	if row < 0 || row >= t.Shown() {
		return 0, false
	}
	at = t.source(row)
	return at, t.nodes[at].branch(at)
}

// turn opens and closes branches, and moves over the two edges that make a tree feel
// like one: going into a branch that is already open reaches the first item in it, and
// leaving something with nothing to close goes up to whatever it is under.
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
	depth := t.nodes[t.source(row)].depth
	for above := row - 1; above >= 0; above-- {
		if t.nodes[t.source(above)].depth < depth {
			t.Select(above)
			return true
		}
	}
	return false
}

// paintNode indents a row by its depth and lets the mark of a branch open and close it.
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
