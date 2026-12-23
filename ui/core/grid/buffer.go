package grid

import "slices"

type frameBuffer struct {
	front, back *Surface
	depth       Depth
	target      NativeTarget
	placed      Cursor
	publication publication
}

func newFrameBuffer(w, h int, target NativeTarget) frameBuffer {
	front, back := NewSurface(w, h), NewSurface(w, h)
	// swap exchanges the two, so each has to know the other as the one on display.
	front.shown, back.shown = back, front
	return frameBuffer{target: target, front: front, back: back}
}

func (b *frameBuffer) Size() (w, h int) { return b.back.Size() }

func (b *frameBuffer) Ground() Ground { return b.back.Ground() }

// Cursor is the cursor the current frame asked for, in canvas coordinates.
func (b *frameBuffer) Cursor() Cursor { return b.placed }

// resize validates before it touches either surface: after a recovered panic both
// still have the same size. It reports whether the size changed.
func (b *frameBuffer) resize(w, h int) bool {
	b.publication.requireIdle()
	w, h, _ = surfaceSize(w, h)
	if cw, ch := b.back.Size(); cw == w && ch == h {
		return false
	}
	// The front regions are still on the terminal, and the next full repaint has to
	// erase them.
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

// SetGround sets the terminal's own colors for later drawing. It panics during a
// publication.
func (b *frameBuffer) SetGround(ground Ground) {
	b.publication.requireIdle()
	b.front.SetGround(ground)
	b.back.SetGround(ground)
}

// Frame clears the canvas and returns the view to draw the next frame into. The
// view expires at the next Frame, resize or publication, and writing through it
// then panics; so does calling Frame during a publication. The view of an Inline
// covers the whole viewport, and the rows drawn decide the block's height.
func (b *frameBuffer) Frame() View {
	b.publication.requireIdle()
	b.back.Reset()
	b.placed = Cursor{}
	view := b.back.borrow(&b.publication)
	view.cursor = &b.placed
	return view
}

// prepareOutput ends drawing. If encode fails or panics, the canvas is free again
// and its baseline has not moved.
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

// An opaque painter can change cells that neither surface records, so any change
// to the cells or regions repaints both.
func (b *frameBuffer) regionsNeedRepaint() bool {
	was, now := b.front.regions(), b.back.regions()
	if len(was) == 0 && len(now) == 0 {
		return false
	}
	return !sameRegions(was, now) || !slices.Equal(b.front.cells, b.back.cells)
}

// Unchanged regions are checked too: another terminal may have issued the same
// painter ID for the same rectangle.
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
