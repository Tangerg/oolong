package kit

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Entry is an item of a transcript: a label, an indented body below it and blank rows after
// it.
type Entry struct {
	Theme Theme
	// Label may be empty, and then the body is not indented.
	Label string
	// LabelStyle is merged over Muted of the theme.
	LabelStyle grid.Style
	// Body may be nil.
	Body grid.Drawable
	// Trailing is the number of blank rows that follow. Zero means one.
	Trailing int
}

var (
	_ grid.Drawable  = Entry{}
	_ text.Projector = Entry{}
)

func (e Entry) HeightForWidth(width int) int {
	return e.block().HeightForWidth(width)
}

func (e Entry) Draw(v grid.View) {
	e.block().Draw(v)
}

// Rows keeps the whole label even where it is clipped, so that a resize does not change
// what a selection covers.
func (e Entry) Rows(width int) []text.Row {
	return e.block().Rows(width)
}

func (e Entry) block() Stack {
	trailing := Gap(1)
	if e.Trailing > 0 {
		trailing = Gap(e.Trailing)
	}
	if e.Label == "" {
		return Stack{e.Body, trailing}
	}
	label := Label{Text: e.Label, Style: e.Theme.Muted.Merge(e.LabelStyle)}
	return Stack{label, Indent{Body: e.Body, Left: gutter}, trailing}
}

const gutter = 2
