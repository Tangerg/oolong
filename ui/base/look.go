package base

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/setting"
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

// LookSource supplies the look a control draws with. A [Look] is a source that never
// changes. A control is one too, so that its parts can follow it. Whoever changes what
// a source supplies also wakes the scene that draws with it.
type LookSource interface{ Look() Look }

// Look makes a look its own [LookSource].
func (l Look) Look() Look { return l }

// Themed is a control that takes its look from outside. A [Field] supplies its own to a
// control without a source, and a [Form] to such a field.
type Themed interface {
	Element() scene.Element
	// LookSource is where the control takes its look from, or nil.
	LookSource() LookSource
	// SetLook replaces the source. Nil draws with the zero [Look].
	SetLook(source LookSource)
}

// dress is where one control takes its look from.
type dress struct {
	element scene.Element
	source  LookSource
}

// Look is what the control draws with at present.
func (d *dress) Look() Look {
	if d.source == nil {
		return Look{}
	}
	return d.source.Look()
}

// LookSource is where the control takes its look from, or nil.
func (d *dress) LookSource() LookSource { return d.source }

// SetLook replaces where the control takes its look from. Nil draws with the zero
// [Look]. It panics during scene presentation or observation.
func (d *dress) SetLook(source LookSource) { setting.Replace(d.element, &d.source, source) }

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
