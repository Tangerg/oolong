package base

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Row is one row of a collection: an item and how it stands among the others. A fact
// its control does not have keeps its zero value.
type Row[T any] struct {
	Item T
	// Text is what the item reads as: [RowsConfig.Text] in a list or a tree, the label
	// of an option.
	Text string
	// Match is how Text answers the pattern a [List] is narrowed by. Its offsets are
	// into Text.
	Match fuzzy.Match
	// At is the row's place among the rows shown.
	At int
	// Selected marks the row under the cursor.
	Selected bool
	// Depth counts the items of a [Tree] this one is under. Branch reports whether
	// anything is under it, and Open whether that is shown.
	Depth        int
	Branch, Open bool
	// Taken marks an option that is part of the answer. The cursor may be on another
	// one: always in a [MultiSelect], and in a [Select] whose answer is not on offer.
	Taken bool
}

// RowPainter draws one row. It runs while a frame is prepared, must be observationally
// pure and may not keep view.
type RowPainter[T any] func(view RowView, row Row[T])

// RowView is what a [RowPainter] draws on: the row's cells, the look to draw them with
// and the pointer. Only a painter that asks about the pointer is drawn again as the
// pointer moves.
type RowView struct {
	grid.View
	Look    Look
	pointer *rowPointer
}

// Band returns the style the row's text is drawn with, and fills the row with it when
// the row is selected, so a selection reads the same way in every collection.
func (v RowView) Band(selected bool) grid.Style {
	if !selected {
		return v.Look.Text
	}
	style := v.Look.Text.Merge(v.Look.Selection)
	v.Fill(v.Bounds(), style)
	return style
}

// Hovered reports whether the pointer is on the row.
func (v RowView) Hovered() bool { return v.pointer.ask() && v.pointer.over }

// Pressed reports whether a press that began on the row is still held.
func (v RowView) Pressed() bool { return v.pointer.ask() && v.pointer.pressed }

// Target gives an area of the row, in the row's own coordinates, an action of its own:
// a press and release on it runs that action instead of the row's. Where areas overlap
// the first one declared takes the pointer.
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

// RowTarget is an area of a row as the pointer finds it.
type RowTarget struct {
	pointer          *rowPointer
	hovered, pressed bool
}

// Hovered reports whether the pointer is on the area.
func (t RowTarget) Hovered() bool { return t.pointer.ask() && t.hovered }

// Pressed reports whether a press that began on the area is still held.
func (t RowTarget) Pressed() bool { return t.pointer.ask() && t.pressed }

// rowPointer is what one frame's rows learn about the pointer and declare to it. The
// first fields describe the row being painted; the last two gather the frame's.
type rowPointer struct {
	// origin is where the row is in its control, and at the pointer from there.
	origin, at    image.Point
	over, pressed bool
	action        keymap.Action
	claimed       bool

	targets []rowTarget
	asked   bool
}

// ask records that the frame depends on the pointer. A view no collection issued has
// none.
func (p *rowPointer) ask() bool {
	if p == nil {
		return false
	}
	p.asked = true
	return true
}

// rowTarget is an area with an action of its own, in its control's coordinates.
type rowTarget struct {
	area   image.Rectangle
	action keymap.Action
}

// label draws what a row reads as from column x, picking out what matched, and returns
// the columns it took.
func (v RowView) label(x int, value string, matched []int, style grid.Style) int {
	width, _ := v.Size()
	return text.Highlight(value, matched, style, style.Merge(v.Look.Accent)).
		Truncate(layout.Remaining(width, x), v.Look.Ellipsis).Draw(v.View, x, 0)
}

// paintLabel is how a collection draws a row that is only what its item reads as.
func paintLabel[T any](view RowView, row Row[T]) {
	view.label(0, row.Text, row.Match.At, view.Band(row.Selected))
}
