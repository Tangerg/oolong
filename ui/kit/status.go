package kit

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Status is a [Spinner] with a time behind its label.
type Status struct {
	Spinner
	// Elapsed may be empty, which shows nothing.
	Elapsed string
}

func (s *Status) Draw(v grid.View) {
	Split{Start: s.line(), End: text.Of(s.Elapsed, s.Theme.Subtle), Ellipsis: s.Theme.Glyphs.Ellipsis}.Draw(v)
}

// Width returns the width that shows everything.
func (s *Status) Width() int {
	width := s.line().Width()
	if elapsed := text.Width(s.Elapsed); elapsed > 0 {
		return layout.Sum(max(width, 1), 1, elapsed)
	}
	return width
}
