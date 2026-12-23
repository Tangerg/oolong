package grid

import (
	"errors"
	"image"
	"io"
)

// Painter writes output that the grid cannot see, such as an image. Paint starts at
// the region's top left. Both methods must leave the cursor, the terminal's modes and
// its soft-wrapped lines as they were. Colors, attributes and links are reset around
// each call. Native content goes on the context's Layer. Erase removes what
// redrawing the cells would leave behind.
type Painter interface {
	Paint(context PaintContext) error
	Erase(context PaintContext) error
}

// NativePainter is a [Painter] whose content belongs to one terminal. CheckTarget
// runs for every frame, even for an unchanged region.
type NativePainter interface {
	Painter
	CheckTarget(target NativeTarget) error
	SamePlacement(other Painter) bool
}

type painted struct {
	rect image.Rectangle
	id   uint64
	by   Painter
}

// An ID of zero never matches, so that region is painted in every frame.
func (p painted) same(other painted) bool {
	if p.id == 0 || p.id != other.id || p.rect != other.rect {
		return false
	}
	if n, ok := p.by.(NativePainter); ok {
		return n.SamePlacement(other.by)
	}
	_, native := other.by.(NativePainter)
	return !native
}

// NativeTarget identifies one terminal. The zero value accepts no native content.
type NativeTarget struct{ id *byte }

// NewNativeTarget returns a target that differs from all others.
func NewNativeTarget() NativeTarget { return NativeTarget{id: new(byte)} }

// Accepts reports whether context belongs to a callback now running for t.
func (t NativeTarget) Accepts(context PaintContext) bool {
	return context.scope != nil && context.scope.out != nil && t.id != nil && context.scope.target == t
}

// ErrForeignPaint reports a native resource that belongs to another terminal.
var ErrForeignPaint = errors.New("grid: native resource belongs to another destination")

// PaintContext is the output of one [Painter] call. Once the call returns, writes
// through any copy fail with [io.ErrClosedPipe].
type PaintContext struct{ scope *paintScope }

type paintScope struct {
	out    *[]byte
	target NativeTarget
	size   image.Point
	layer  int
}

func (c PaintContext) Write(p []byte) (int, error) {
	if c.scope == nil || c.scope.out == nil {
		return 0, io.ErrClosedPipe
	}
	*c.scope.out = append(*c.scope.out, p...)
	return len(p), nil
}

// Size is the region's size in cells. Native content must stay inside it, because
// the renderer cannot crop it.
func (c PaintContext) Size() image.Point {
	if c.scope == nil {
		return image.Point{}
	}
	return c.scope.size
}

// Layer is the z-index for native content. It is negative, below the text, and a
// later region has a higher one. An encoder must refuse a layer that its protocol
// cannot express.
func (c PaintContext) Layer() int {
	if c.scope == nil {
		return 0
	}
	return c.scope.layer
}

func withPaintContext(target NativeTarget, out *[]byte, region painted, layer int, call func(PaintContext) error) error {
	scope := &paintScope{out: out, target: target, size: region.rect.Size(), layer: layer}
	// A painter may leave any style behind.
	*out = append(*out, osc8Close...)
	*out = append(*out, sgrReset...)
	defer func() {
		scope.out = nil
		*out = append(*out, osc8Close...)
		*out = append(*out, sgrReset...)
	}()
	return call(PaintContext{scope: scope})
}

// eraseRegions comes before the cells are drawn, because erasing may change them.
func eraseRegions(target NativeTarget, out *[]byte, regions []painted) error {
	for index, region := range regions {
		if err := withPaintContext(target, out, region, index-len(regions), region.by.Erase); err != nil {
			return err
		}
	}
	return nil
}

func paintRegions(target NativeTarget, out *[]byte, regions []painted, move func(image.Point)) error {
	for index, region := range regions {
		move(region.rect.Min)
		if err := withPaintContext(target, out, region, index-len(regions), region.by.Paint); err != nil {
			return err
		}
	}
	return nil
}

func sameRegions(a, b []painted) bool {
	if len(a) != len(b) {
		return false
	}
	for i, region := range a {
		if !region.same(b[i]) {
			return false
		}
	}
	return true
}
