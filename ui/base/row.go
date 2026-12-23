package base

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Row is an item as a collection shows it. What does not apply to the collection is zero.
type Row[T any] struct {
	Item T
	// Text is the result of Text in [RowsConfig], or the label of an option.
	Text string
	// Match is how Text matches the pattern of a [List]. Its offsets refer to Text.
	Match fuzzy.Match
	// At is the index among the rows shown.
	At int
	// Selected marks the row under the cursor.
	Selected bool
	// Depth is the level in a [Tree], from zero. Branch is true if the item has children,
	// and Open if they are shown.
	Depth        int
	Branch, Open bool
	// Taken marks an option in the answer, which need not be the one under the cursor.
	Taken bool
}

// RowPainter draws one row while a frame is prepared. It must be pure and must not keep
// view.
type RowPainter[T any] func(view RowView, row Row[T])

// RowView is what a [RowPainter] draws on. Moving the pointer draws the control again only
// if a painter has asked about the pointer.
type RowView struct {
	grid.View
	Look    Look
	pointer *rowPointer
}

// Band returns the style for the row's text. It fills a selected row with the selection
// style.
func (v RowView) Band(selected bool) grid.Style {
	if !selected {
		return v.Look.Text
	}
	style := v.Look.Text.Merge(v.Look.Selection)
	v.Fill(v.Bounds(), style)
	return style
}

func (v RowView) Hovered() bool { return v.pointer.ask() && v.pointer.over }

// Pressed reports whether the row is pressed and the pointer has not left it since.
func (v RowView) Pressed() bool { return v.pointer.ask() && v.pointer.pressed }

// Target gives an area of the row, in the row's coordinates, its own action, which a click
// there runs instead of the row's. Of overlapping areas the first one wins.
func (v RowView) Target(area image.Rectangle, action keymap.Action) RowTarget {
	p, area := v.pointer, area.Intersect(v.Bounds())
	if p == nil || area.Empty() {
		return RowTarget{}
	}
	p.targets = append(p.targets, rowTarget{area: area.Add(p.origin), action: action})
	target := RowTarget{
		pointer: p,
		hovered: p.over && !p.claimed && p.at.In(area),
		pressed: p.pressed && p.action == action,
	}
	p.claimed = p.claimed || target.hovered
	return target
}

// RowTarget is the state of a [RowView.Target].
type RowTarget struct {
	pointer          *rowPointer
	hovered, pressed bool
}

func (t RowTarget) Hovered() bool { return t.pointer.ask() && t.hovered }

// Pressed reports whether the area is pressed and the pointer has not left it since.
func (t RowTarget) Pressed() bool { return t.pointer.ask() && t.pressed }

// rowPointer describes the pointer to the row being painted, and collects what all painters
// of the frame declare.
type rowPointer struct {
	// origin is the position of the row in the control, and at that of the pointer in the
	// row.
	origin, at    image.Point
	over, pressed bool
	action        keymap.Action
	claimed       bool

	targets []rowTarget
	asked   bool
}

// ask records that the frame depends on the pointer. p is nil for a view that no collection
// has issued.
func (p *rowPointer) ask() bool {
	if p == nil {
		return false
	}
	p.asked = true
	return true
}

// rowTarget has its area in the coordinates of the control.
type rowTarget struct {
	area   image.Rectangle
	action keymap.Action
}

// label draws value from column x and returns its width.
func (v RowView) label(x int, value string, matched []int, style grid.Style) int {
	width, _ := v.Size()
	return text.Highlight(value, matched, style, style.Merge(v.Look.Accent)).
		Truncate(layout.Remaining(width, x), v.Look.Ellipsis).Draw(v.View, x, 0)
}

func paintLabel[T any](view RowView, row Row[T]) {
	view.label(0, row.Text, row.Match.At, view.Band(row.Selected))
}
