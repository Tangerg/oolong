package kit

import (
	"image"
	"math"

	"github.com/Tangerg/oolong/ui/core/grid"
)

// meterLayout is the shared one-row geometry of a label, a changing visual extent,
// and a right-aligned value. Progress, Slider, and BarChart differ in behavior and
// appearance; they do not differ in how those three parts make room for one another.
// A value is atomic: when it cannot fit in full, its column disappears and gives the
// room back to the track. A clipped number can look like a different, valid number.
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

// bar is the one cell-precise horizontal extent shared by every kit meter. Progress
// and BarChart supply different data and surrounding labels; the terminal geometry
// of a filled fraction has one implementation. Partial-cell steps keep a narrow bar
// from moving in whole-column jumps; a glyph set without them deliberately degrades
// to whole cells.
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
