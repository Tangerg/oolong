package kit

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Split is a row with Start on the left and End on the right. If both do not fit with Gap
// between them, End is left out and Start is truncated.
type Split struct {
	Start, End text.Line
	// Gap is the space between them. Zero means one column, and a negative one panics.
	Gap      int
	Ellipsis string
}

var _ text.Projector = Split{}

func (Split) HeightForWidth(int) int { return 1 }

// Draw panics for a negative Gap.
func (s Split) Draw(v grid.View) {
	gap := s.gap()
	width, height := v.Size()
	if width <= 0 || height <= 0 {
		return
	}
	room, end := s.layout(width, gap)
	s.Start.Truncate(room, s.Ellipsis).Draw(v, 0, 0)
	if end > 0 {
		s.End.Draw(v, width-end, 0)
	}
}

// Rows returns the whole Start even where Draw truncates it. It panics for a negative Gap.
func (s Split) Rows(width int) []text.Row {
	gap := s.gap()
	start := s.Start.Display()
	_, end := s.layout(max(width, 0), gap)
	if end == 0 {
		return []text.Row{{Content: slices.Clone(start)}}
	}
	padding := text.Of(strings.Repeat(" ", max(width-end-start.Width(), gap)), grid.Style{})
	return []text.Row{{Content: slices.Concat(start, padding, s.End.Display())}}
}

// layout returns the columns for Start and End. end is zero if End is left out.
func (s Split) layout(width, gap int) (room, end int) {
	end = s.End.Width()
	if end == 0 || layout.Sum(end, gap, 1) > width {
		return width, 0
	}
	return width - end - gap, end
}

func (s Split) gap() int {
	if s.Gap < 0 {
		panic("kit: Split Gap must be non-negative")
	}
	return max(s.Gap, 1)
}
