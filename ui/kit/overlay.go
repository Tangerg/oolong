package kit

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
)

// Overlay dims what is below and returns a view for a layer on top.
type Overlay struct {
	layout.Placement
	Theme Theme
}

// Draw panics for an invalid anchor, and then nothing has been drawn.
func (o Overlay) Draw(v grid.View) grid.View {
	area := o.Area(v)
	width, height := v.Size()
	if width <= 0 || height <= 0 {
		return v.Sub(image.Rectangle{})
	}
	o.Theme.Scrim.Over(v)
	return v.Sub(area)
}

// Area returns where the layer goes, for example for a hit test. It panics for an invalid
// anchor.
func (o Overlay) Area(v grid.View) image.Rectangle {
	return o.In(v.Bounds().Size())
}
