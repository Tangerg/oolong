package kit

import (
	"image"
	"math"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Sparkline draws the newest samples that fit as bars in one row. They are scaled between
// the smallest and the largest visible value, and a constant series is measured from zero.
// NaN and infinite values leave their column blank.
type Sparkline struct {
	Theme  Theme
	Values []float64
	// Minimum and Maximum fix the scale if both are finite and Maximum is greater.
	// Otherwise the visible samples decide.
	Minimum, Maximum float64
}

// HeightForWidth returns one even without samples, so that the first one does not move the
// layout.
func (s Sparkline) HeightForWidth(int) int { return 1 }

func (s Sparkline) Draw(v grid.View) {
	w, h := v.Size()
	if w <= 0 || h <= 0 || len(s.Values) == 0 {
		return
	}
	values := s.Values[max(len(s.Values)-w, 0):]
	scale := (chartScale{minimum: s.Minimum, maximum: s.Maximum}).resolve(values)
	heights := &s.Theme.Glyphs.Sparkline
	for x, value := range values {
		fraction, ok := scale.Fraction(value)
		if !ok {
			continue
		}
		level := int(math.Round(fraction * float64(len(heights)-1)))
		v.Text(x, 0, heights[level].value, s.Theme.Accent)
	}
}

// Bar is one row of a [BarChart]. Text is the value as text. It is left out if it does not
// fit in full.
type Bar struct {
	Label string
	Value float64
	Text  string
}

// BarChart compares values as horizontal bars. A positive, finite Maximum is the full
// length, and otherwise the largest value is. A value that is not positive and finite draws
// an empty bar.
type BarChart struct {
	Theme   Theme
	Bars    []Bar
	Maximum float64
}

func (b BarChart) HeightForWidth(int) int { return len(b.Bars) }

func (b BarChart) Draw(v grid.View) {
	visible := v.Visible()
	if visible.Empty() || visible.Min.Y >= len(b.Bars) {
		return
	}
	w, _ := v.Size()
	labelWidth, valueWidth := 0, 0
	for _, item := range b.Bars {
		labelWidth = max(labelWidth, text.Width(item.Label))
		valueWidth = max(valueWidth, text.Width(item.Text))
	}
	boxes := layoutMeter(w, labelWidth, valueWidth)
	scale := chartScale{maximum: b.maximum()}
	for row := visible.Min.Y; row < min(visible.Max.Y, len(b.Bars)); row++ {
		item := b.Bars[row]
		fraction, _ := scale.Fraction(item.Value)
		offset := image.Pt(0, row)
		if item.Label != "" {
			Label{Text: item.Label, Style: b.Theme.Muted, Ellipsis: b.Theme.Glyphs.Ellipsis}.
				Draw(v.Sub(boxes.label.Add(offset)))
		}
		if item.Text != "" {
			Label{Text: item.Text, Style: b.Theme.Muted, Align: layout.End}.
				Draw(v.Sub(boxes.value.Add(offset)))
		}
		bar{theme: &b.Theme, fraction: fraction}.Draw(v.Sub(boxes.track.Add(offset)))
	}
}

func (b BarChart) maximum() float64 {
	if finite(b.Maximum) && b.Maximum > 0 {
		return b.Maximum
	}
	maximum := 0.0
	for _, item := range b.Bars {
		if finite(item.Value) {
			maximum = max(maximum, item.Value)
		}
	}
	if maximum > 0 {
		return maximum
	}
	return 1
}

type chartScale struct {
	minimum float64
	maximum float64
}

func (s chartScale) resolve(values []float64) chartScale {
	if s.valid() {
		return s
	}
	minimum, maximum := math.Inf(1), math.Inf(-1)
	for _, value := range values {
		if finite(value) {
			minimum, maximum = min(minimum, value), max(maximum, value)
		}
	}
	switch {
	case math.IsInf(minimum, 1):
		return chartScale{maximum: 1}
	case minimum < maximum:
		return chartScale{minimum: minimum, maximum: maximum}
	case minimum > 0:
		return chartScale{maximum: minimum}
	case minimum < 0:
		return chartScale{minimum: minimum}
	default:
		return chartScale{maximum: 1}
	}
}

func (s chartScale) Fraction(value float64) (float64, bool) {
	if !finite(value) || !s.valid() {
		return 0, false
	}
	if value <= s.minimum {
		return 0, true
	}
	if value >= s.maximum {
		return 1, true
	}
	if math.IsInf(s.maximum-s.minimum, 0) {
		return (value/2 - s.minimum/2) / (s.maximum/2 - s.minimum/2), true
	}
	return (value - s.minimum) / (s.maximum - s.minimum), true
}

func (s chartScale) valid() bool {
	return finite(s.minimum) && finite(s.maximum) && s.maximum > s.minimum
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }
