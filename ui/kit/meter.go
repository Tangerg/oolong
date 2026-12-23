package kit

import (
	"image"
	"math"

	"github.com/Tangerg/oolong/ui/core/grid"
)

// meterLayout divides a row between a label, a bar and a value. A value that does not fit
// in full is left out, because a clipped number can look like another one.
type meterLayout struct {
	label image.Rectangle
	track image.Rectangle
	value image.Rectangle
}

const meterLabelWidthDivisor = 2

func layoutMeter(width, labelWidth, valueWidth int) meterLayout {
	width = max(width, 0)
	valueWidth = max(valueWidth, 0)
	if valueWidth > width {
		valueWidth = 0
	}
	value := grid.Area(width-valueWidth, 0, valueWidth, 1)

	trackEnd := value.Min.X
	if valueWidth > 0 && trackEnd > 0 {
		trackEnd--
	}
	labelWidth = min(max(labelWidth, 0), min(width/meterLabelWidthDivisor, trackEnd))
	label := grid.Area(0, 0, labelWidth, 1)
	trackStart := label.Max.X
	if labelWidth > 0 && trackStart < trackEnd {
		trackStart++
	}
	return meterLayout{
		label: label,
		track: image.Rect(trackStart, 0, max(trackStart, trackEnd), 1),
		value: value,
	}
}

// bar fills a fraction of its cells. With glyphs for partial cells it moves in eighths, and
// otherwise by whole cells.
type bar struct {
	theme    *Theme
	fraction float64
}

func (b bar) Draw(v grid.View) {
	w, _ := v.Size()
	if w <= 0 {
		return
	}
	fraction := b.fraction
	switch {
	case math.IsNaN(fraction), fraction <= 0:
		fraction = 0
	case fraction >= 1:
		fraction = 1
	}
	filled := fraction * float64(w)
	whole := w
	if filled < float64(w) {
		whole = int(filled)
	}
	glyphs := &b.theme.Glyphs
	var partial CellGlyph
	if step := int((filled - float64(whole)) * float64(len(glyphs.BarSteps)+1)); step > 0 {
		partial = glyphs.BarSteps[min(step, len(glyphs.BarSteps))-1]
	}
	visible := v.Visible()
	if visible.Min.Y != 0 || visible.Empty() {
		return
	}
	for x := visible.Min.X; x < visible.Max.X; x++ {
		switch {
		case x < whole:
			v.Text(x, 0, glyphs.BarFull.value, b.theme.Accent)
		case x == whole && partial != (CellGlyph{}):
			v.Text(x, 0, partial.value, b.theme.Accent)
		default:
			v.Text(x, 0, glyphs.BarEmpty.value, b.theme.Subtle)
		}
	}
}
