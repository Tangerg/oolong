package text

import (
	"strings"

	"github.com/Tangerg/oolong/ui/core/layout"
)

// Field makes l independent of what stands beside it. Tabs count from its start, and a
// cluster that would join a neighboring space gets a space of its own, which can make the
// line wider. Measure and wrap the result, not l.
func (l Line) Field() Line {
	out := l.ExpandTabs()
	if len(out) > 0 {
		out[0].BreakBefore = true
		if Joins(" ", out[0].Text) {
			out[0].Text = " " + out[0].Text
		}
		if Joins(out[len(out)-1].Text, " ") {
			out[len(out)-1].Text += " "
		}
	}
	return out
}

// Pad widens the [Line.Field] of l to width with spaces of default appearance. A wider field
// stays whole. It panics for an invalid alignment.
func (l Line) Pad(width int, alignment layout.Align) Line {
	out := l.Field()
	padding := layout.Remaining(width, out.Width())
	left := alignment.Offset(padding, 0)
	if left > 0 {
		out = append(Line{{Text: strings.Repeat(" ", left), BreakBefore: true}}, out...)
	}
	if right := padding - left; right > 0 {
		out = append(out, Span{Text: strings.Repeat(" ", right), BreakBefore: true})
	}
	return out
}
