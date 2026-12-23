package kit

import (
	"math"
	"strconv"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// percentWidth fits "100%", so that the bar does not get shorter as the number grows.
const percentWidth = 4

// Progress is a one-row bar for work with a known total. Use [Spinner] for other work.
type Progress struct {
	Theme Theme

	// Done of Total is clamped to [0, 1]. A Total of zero or less draws an empty bar.
	Done, Total int
	// Label is drawn before the bar and truncated to fit.
	Label string
	// Percent adds the percentage, rounded down, so that 100% means finished. It is left
	// out if it does not fit in full.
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
		Label{Text: p.Label, Style: p.Theme.Muted, Ellipsis: p.Theme.Glyphs.Ellipsis}.
			Draw(v.Sub(boxes.label))
	}
	if p.Percent {
		percent := strconv.Itoa(int(math.Floor(p.Fraction()*100))) + "%"
		Label{Text: percent, Style: p.Theme.Muted, Align: layout.End}.
			Draw(v.Sub(boxes.value))
	}
	if !boxes.track.Empty() {
		bar{theme: &p.Theme, fraction: p.Fraction()}.Draw(v.Sub(boxes.track))
	}
}
