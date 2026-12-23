package base

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// Look holds the styles and marks that the controls of this package draw with. The zero
// value uses the terminal's colors and no marks.
type Look struct {
	Text, Label, Subtle grid.Style
	Selection, Accent   grid.Style
	Danger              grid.Style
	// Taken and Free mark an option, Expanded and Collapsed a branch of a tree. A row
	// leaves room for the wider mark of its pair, so that its label does not move.
	Taken, Free         string
	Expanded, Collapsed string
	// Ellipsis ends a truncated text. If it is empty, the text is cut off.
	Ellipsis string
}

// LookSource supplies the look to draw with. A [Look] is one that never changes, and a
// control is one that its parts can follow. Whoever changes the look of a source must
// invalidate the scene that draws with it.
type LookSource interface{ Look() Look }

func (l Look) Look() Look { return l }

// Themed is a control that takes its look from outside. A [Field] gives its own look to a
// control without one, and a [Form] to such a field.
type Themed interface {
	Element() scene.Element
	// LookSource may return nil.
	LookSource() LookSource
	// SetLook replaces the look. Nil uses the zero [Look].
	SetLook(source LookSource)
}

type dress struct {
	element scene.Element
	source  LookSource
}

func (d *dress) Look() Look {
	if d.source == nil {
		return Look{}
	}
	return d.source.Look()
}

func (d *dress) LookSource() LookSource { return d.source }

// SetLook replaces the look. Nil uses the zero [Look].
func (d *dress) SetLook(source LookSource) { setting.Replace(d.element, &d.source, source) }

// choiceMark returns the mark and the width that every row leaves for one.
func (l Look) choiceMark(taken bool) (mark string, width int) {
	mark = l.Free
	if taken {
		mark = l.Taken
	}
	return mark, markColumns(l.Taken, l.Free)
}

// branchMark returns no mark for a leaf, and the width that every row leaves for one.
func (l Look) branchMark(branch, open bool) (mark string, width int) {
	switch {
	case open:
		mark = l.Expanded
	case branch:
		mark = l.Collapsed
	}
	return mark, markColumns(l.Expanded, l.Collapsed)
}

const markGap = 1

func markColumns(one, other string) int {
	width := max(text.Width(one), text.Width(other))
	if width == 0 {
		return 0
	}
	return layout.Sum(width, markGap)
}
