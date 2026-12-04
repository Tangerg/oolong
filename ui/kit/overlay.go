package kit

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
)

// Overlay dims the background and returns a view for the caller to draw into.
// Its [layout.Placement] supplies the same rectangle for drawing and hit testing.
type Overlay struct {
	layout.Placement
	Theme Theme
}

// Draw panics for an invalid Anchor before shading any cells, even for an empty
// view, so rejected placement cannot leave a dimmed background behind.
func (o Overlay) Draw(v grid.View) grid.View {
	area := o.Area(v)
	width, height := v.Size()
	if width <= 0 || height <= 0 {
		return v.Sub(image.Rectangle{})
	}
	// Mixed rather than filled: what is behind stays legible and simply recedes,
	// which is what tells the reader it is still there and not gone.
	o.Theme.Scrim.Over(v)
	return v.Sub(area)
}

// Area is where the layer goes, in the space's own coordinates. It is separate from
// drawing so that a hit test a frame later asks the same question.
// Invalid Anchor values panic even for empty views, matching Draw's placement contract.
func (o Overlay) Area(v grid.View) image.Rectangle {
	return o.In(v.Bounds().Size())
}
