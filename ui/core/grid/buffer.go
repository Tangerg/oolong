package grid

import "slices"

// frameBuffer owns the drawing lease, requested cursor and accepted raster.
// The encoders own the terminal positions that each publication establishes.
type frameBuffer struct {
	front, back *Surface
	depth       Depth
	target      NativeTarget
	placed      Cursor
	publication publication
}

func newFrameBuffer(w, h int, target NativeTarget) frameBuffer {
	front, back := NewSurface(w, h), NewSurface(w, h)
	// Whichever way the two have swapped, the one drawn is over the one shown.
	front.shown, back.shown = back, front
	return frameBuffer{target: target, front: front, back: back}
}

// Size returns the canvas dimensions in cells.
func (b *frameBuffer) Size() (w, h int) { return b.back.Size() }

// Ground returns the terminal colours used for drawing into this canvas.
func (b *frameBuffer) Ground() Ground { return b.back.Ground() }

// Cursor returns the drawing frame's requested cursor in canvas coordinates.
func (b *frameBuffer) Cursor() Cursor { return b.placed }

// resize changes both surfaces as one operation and reports whether they changed.
// Validation happens before either surface is touched, so recovering a dimension
// panic cannot leave a renderer with mismatched buffers.
func (b *frameBuffer) resize(w, h int) bool {
	b.publication.requireIdle()
	w, h, _ = surfaceSize(w, h)
	if cw, ch := b.back.Size(); cw == w && ch == h {
		return false
	}
	// Front regions describe native content still on the terminal; the next
	// full repaint must erase them, so only their cells are resized.
	b.front.resizeCells(w, h)
	b.back.Resize(w, h)
	return true
}

func (b *frameBuffer) setDepth(depth Depth) bool {
	b.publication.requireIdle()
	if err := depth.Validate(); err != nil {
		panic(err)
	}
	if b.depth == depth {
		return false
	}
	b.depth = depth
	return true
}

// SetGround supplies terminal colours for future drawing. Both surfaces keep
// those colours across swaps. It panics during a pending publication.
func (b *frameBuffer) SetGround(ground Ground) {
	b.publication.requireIdle()
	b.front.SetGround(ground)
	b.back.SetGround(ground)
}

// Frame clears the drawing surface and returns the next candidate's view.
// Resizing, opening another frame or starting publication ends the drawing
// lease. Writes through an expired view panic, as does a call during publication.
// An inline view covers the available viewport; the drawn content determines
// the live block's height.
func (b *frameBuffer) Frame() View {
	b.publication.requireIdle()
	b.back.Reset()
	b.placed = Cursor{}
	view := b.back.borrow(&b.publication)
	view.cursor = &b.placed
	return view
}

// prepareOutput transfers the drawing lease to an encoded candidate. If encoding
// unwinds, the canvas becomes available again without advancing its baseline.
func (b *frameBuffer) prepareOutput(encode func() ([]byte, func(), error)) (output Output, err error) {
	b.publication.begin()
	b.back.endDrawing()
	defer func() {
		if output.state == nil {
			b.publication.end()
		}
	}()
	if b.publication.failure != nil {
		return Output{}, b.publication.failure
	}
	payload, apply, err := encode()
	if err != nil {
		return Output{}, err
	}
	return Output{state: &outputState{payload: payload, owner: &b.publication, apply: apply}}, nil
}

func (b *frameBuffer) swap() { b.front, b.back = b.back, b.front }

// Opaque painters can replace cells without recording those changes in either
// surface. A changed composition must restore the base cells and then paint its
// ordered regions again, including regions whose own identity did not change.
func (b *frameBuffer) regionsNeedRepaint() bool {
	was, now := b.front.regions(), b.back.regions()
	if len(was) == 0 && len(now) == 0 {
		return false
	}
	return !sameRegions(was, now) || !slices.Equal(b.front.cells, b.back.cells)
}

// Validate even unchanged regions: a different terminal may have issued the
// same numeric painter ID for the same cell rectangle.
func (b *frameBuffer) checkTargets() error {
	for _, r := range b.back.regions() {
		if p, ok := r.by.(NativePainter); ok {
			if err := p.CheckTarget(b.target); err != nil {
				return err
			}
		}
	}
	return nil
}
