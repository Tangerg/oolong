package kit

import (
	"math"
	"strconv"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// percentWidth reserves room for "100%", so the bar keeps its length as the
// number grows instead of moving backwards while the work moves forwards.
const percentWidth = 4

// Progress is a one-row bar for work with a known total; work without one belongs
// to a [Spinner]. It keeps no counts of its own: Done and Total are the caller's,
// read on every frame.
type Progress struct {
	Theme  Theme
	Glyphs Glyphs

	// Done of Total is drawn as a fraction clamped to [0, 1]. A Total of zero or
	// less draws an empty bar: nothing to do is not the same as done.
	Done, Total int
	// Label precedes the bar and is truncated to fit.
	Label string
	// Percent appends the fraction as a whole number, rounded down as the bar is,
	// so it reads 100% only once the work is finished. It is omitted rather than
	// clipped when it does not fit, since a clipped percentage reads as another value.
	Percent bool
}

func (p Progress) Fraction() float64 {
	if p.Total <= 0 {
		return 0
	}
	return min(max(float64(p.Done)/float64(p.Total), 0), 1)
}

func (p Progress) Finished() bool { return p.Total > 0 && p.Done >= p.Total }

func (p Progress) HeightForWidth(int) int { return 1 }

func (p Progress) Draw(v grid.View) {
	w, h := v.Size()
	if w <= 0 || h <= 0 {
		return
	}
	valueWidth := 0
	if p.Percent {
		valueWidth = percentWidth
	}
	boxes := layoutMeter(w, text.Width(p.Label), valueWidth)
	if p.Label != "" {
		Label{Text: p.Label, Style: p.Theme.Muted, Ellipsis: p.Glyphs.Ellipsis}.
			Draw(v.Sub(boxes.label))
	}
	if p.Percent {
		percent := strconv.Itoa(int(math.Floor(p.Fraction()*100))) + "%"
		Label{Text: percent, Style: p.Theme.Muted, Align: layout.End}.
			Draw(v.Sub(boxes.value))
	}
	if !boxes.track.Empty() {
		bar{
			fraction: p.Fraction(),
			glyphs:   p.Glyphs,
			full:     p.Theme.Accent,
			empty:    p.Theme.Subtle,
		}.Draw(v.Sub(boxes.track))
	}
}
