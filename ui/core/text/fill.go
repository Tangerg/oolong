package text

import (
	"slices"
	"strings"
)

// Fill repeats the line up to width and pads the rest with spaces of default appearance. A
// line without width gives only padding. The result is independent of l.
func (l Line) Fill(width int) Line {
	if width <= 0 {
		return nil
	}
	pattern := l.ExpandTabs()
	columns := pattern.Width()
	if columns == 0 || columns > width {
		return Line{{Text: strings.Repeat(" ", width), BreakBefore: true}}
	}
	pattern[0].BreakBefore = true
	out := slices.Repeat(pattern, width/columns)
	if remaining := width % columns; remaining > 0 {
		out = append(out, Span{Text: strings.Repeat(" ", remaining), BreakBefore: true})
	}
	return out
}
