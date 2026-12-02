package text

import (
	"strings"

	"github.com/Tangerg/oolong/ui/core/layout"
)

// Field prepares l as an independent field. Tabs expand from the field's origin,
// and a grapheme that would absorb a neighbouring space gains its own space base,
// so padding or a separator cannot take its width, style or link. That completion
// can increase the natural width: measure or wrap the field, not l.
func (l Line) Field() Line {
	out := line(l.units())
	if len(out) > 0 {
		out[0].BreakBefore = true
		value := out.String()
		if NextCluster(" "+value, 0) > 1 {
			out[0].Text = " " + out[0].Text
		}
		if PrevCluster(value+" ", len(value)+1) < len(value) {
			out[len(out)-1].Text += " "
		}
	}
	return out
}

// Pad pads l, prepared as a [Line.Field], to at least width columns.
// Padding has default appearance and no link. Wider fields remain whole.
// Invalid alignment panics even when no padding is needed, so an empty field
// cannot hide malformed configuration.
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
