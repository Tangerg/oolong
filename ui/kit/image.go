package kit

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Image draws an uploaded picture, scaled to its cells. Without a picture, a cell size or a
// valid Source it draws Alt.
type Image struct {
	Of graphics.Resource
	// Placement tells several views of one picture apart. Zero means one.
	Placement uint32
	// Source selects a rectangle of the picture in pixels. Zero means all of it.
	Source image.Rectangle
	// Cell is the size of a cell in pixels, as reported by the host. Zero means that it is
	// unknown.
	Cell image.Point
	// MaxRows limits the height. Zero means eight.
	MaxRows int

	Alt string
	// Align places a picture that is narrower than its space.
	Align layout.Align
	Theme Theme
}

const defaultMaxRows = 8

func (i Image) HeightForWidth(width int) int {
	_, cells := i.fit(width, i.rowLimit())
	return max(1, cells.Y)
}

// Draw panics for an invalid Align, even if the picture is not shown.
func (i Image) Draw(v grid.View) {
	if err := i.Align.Validate(); err != nil {
		panic(err)
	}
	width, height := v.Size()
	if width <= 0 || height <= 0 {
		return
	}
	placement, cells := i.fit(width, min(height, i.rowLimit()))
	if cells.Y == 0 {
		Label{Text: i.Alt, Style: i.Theme.Muted, Align: i.Align, Ellipsis: i.Theme.Glyphs.Ellipsis}.Draw(v)
		return
	}
	at := i.Align.Offset(width, cells.X)
	placement.Draw(v, grid.Area(at, 0, cells.X, cells.Y))
}

func (i Image) fit(width, height int) (graphics.ResourcePlacement, image.Point) {
	if !i.Of.Live() || i.Cell.X <= 0 || i.Cell.Y <= 0 || width <= 0 {
		return graphics.ResourcePlacement{}, image.Point{}
	}
	placement := i.Of.Placement(max(i.Placement, 1))
	placement.Source = i.Source
	bounds := placement.SourceBounds()
	if bounds.Empty() {
		return graphics.ResourcePlacement{}, image.Point{}
	}
	return placement, graphics.Fit(bounds.Size(), i.Cell, image.Pt(width, height))
}

func (i Image) rowLimit() int {
	if i.MaxRows > 0 {
		return i.MaxRows
	}
	return defaultMaxRows
}

// Width returns the width of Alt.
func (i Image) Width() int { return text.Width(i.Alt) }
