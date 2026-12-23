package base

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Look supplies semantic styles and marks to this package's default painters. Its
// zero value uses terminal colors and no marks. Custom row painters and completion
// renderers receive the same roles while owning their own row layout.
type Look struct {
	Text, Label, Subtle grid.Style
	Selection, Accent   grid.Style
	Danger              grid.Style
	// Taken and Free mark a choice, Expanded and Collapsed a branch of a tree. A row
	// reserves the wider mark of its pair, so changing an answer or opening a branch
	// cannot move a label.
	Taken, Free         string
	Expanded, Collapsed string
	// Ellipsis is the truncation marker. Empty clips without a marker.
	Ellipsis string
}

// choiceMark is the mark for a choice and the columns every row leaves for one.
func (l Look) choiceMark(taken bool) (mark string, width int) {
	mark = l.Free
	if taken {
		mark = l.Taken
	}
	return mark, markColumns(l.Taken, l.Free)
}

// branchMark is the mark for a row of a tree and the columns every row leaves for one,
// so an item with nothing under it lines up with the branches beside it.
func (l Look) branchMark(branch, open bool) (mark string, width int) {
	switch {
	case open:
		mark = l.Expanded
	case branch:
		mark = l.Collapsed
	}
	return mark, markColumns(l.Expanded, l.Collapsed)
}

// markGap separates a mark from the label after it.
const markGap = 1

func markColumns(one, other string) int {
	width := max(text.Width(one), text.Width(other))
	if width == 0 {
		return 0
	}
	return layout.Sum(width, markGap)
}
