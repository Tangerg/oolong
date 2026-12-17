package grid

import (
	"image"
	"io"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Screen owns double-buffered cells and the terminal publication model. Unchanged
// frames write nothing so cursor blinking is undisturbed. A Screen must not be copied
// after first use and belongs to one goroutine. Flush callbacks may read the canvas
// but cannot mutate it or retained frame views; reentrant mutations panic.
//
// Screen expects normal terminal autowrap. It suspends wrapping while a
// split glyph could cross the right margin, then restores it. Terminals
// with older width tables may display only part of a compound glyph.
type Screen struct {
	_ identity.NoCopy
	frameBuffer

	cursor screenCursor

	// The two buffers let a scroll compete with a plain repaint using their wire bytes.
	frame   painter
	scratch painter

	// full forces the next flush to repaint the composition, because the terminal's
	// contents are no longer known: after a resize, or after something else has
	// written to the terminal.
	full bool
}

func NewScreen(w, h int) *Screen { return (NativeTarget{}).Screen(w, h) }

// Screen creates a canvas fixed to the native destination for its lifetime.
func (target NativeTarget) Screen(w, h int) *Screen {
	return &Screen{
		frameBuffer: newFrameBuffer(w, h, target),
		full:        true,
	}
}

// Resize changes the screen's size. The next flush repaints everything: after a
// resize the terminal has reflowed its own contents, and nothing about what it is
// showing can be assumed.
func (s *Screen) Resize(w, h int) {
	if s.resize(w, h) {
		s.invalidate()
	}
}

// SetDepth says how much colour the terminal can show. It forces a full repaint,
// because every cell the terminal is holding was encoded at the old depth.
// An invalid depth is a programmer error and panics before changing the canvas.
func (s *Screen) SetDepth(d Depth) {
	if s.setDepth(d) {
		s.invalidate()
	}
}

// Invalidate forgets what the terminal is showing, so the next flush repaints in
// full. It is what to call after handing the terminal to another program.
func (s *Screen) Invalidate() {
	s.publication.requireIdle()
	s.invalidate()
}

func (s *Screen) invalidate() {
	s.full = true
	s.cursor.forget()
}

// Prepare encodes a candidate frame without changing the accepted display.
func (s *Screen) Prepare() (Output, error) {
	return s.prepareOutput(s.encode)
}

func (s *Screen) encode() ([]byte, func(), error) {
	beforeCursor := s.cursor
	defer func() { s.cursor = beforeCursor }()
	if err := s.checkTargets(); err != nil {
		return nil, nil, err
	}
	full := s.full || s.regionsNeedRepaint()
	s.frame.restart(s.depth)
	if full {
		if err := eraseRegions(s.target, &s.frame.out, s.front.regions()); err != nil {
			return nil, nil, err
		}
	}
	s.paintCells(full)
	if full {
		if err := s.paintRegions(); err != nil {
			return nil, nil, err
		}
	}
	s.cursor.emit(&s.frame, s.placed, len(s.frame.out) > 0)
	afterCursor := s.cursor
	return synchronized(s.frame.out), func() {
		s.cursor, s.full = afterCursor, false
		s.swap()
	}, nil
}

// Flush synchronously writes one prepared transaction. Any partial write makes
// this output session unusable; admission-based runtimes use Prepare instead.
func (s *Screen) Flush(w io.Writer) error {
	return s.publication.commit(w, s.Prepare)
}

// Opaque painters go after the restored cells, in their registered drawing order.
func (s *Screen) paintRegions() error {
	if err := paintRegions(s.target, &s.frame.out, s.back.regions(), s.frame.moveToPoint); err != nil {
		return err
	}
	if len(s.back.regions()) > 0 {
		// Opaque output cannot update the encoder's cursor cache, so later
		// cursor restoration must position explicitly.
		s.frame.forcePos()
	}
	return nil
}

// A diff looks only at the band of rows that changed, which is empty for a frame
// that changed nothing.
func (s *Screen) paintCells(full bool) {
	top, bottom, dirty := 0, s.back.h, everything
	if !full {
		top, bottom = changedBand(s.front, s.back)
		if shifts := detectShifts(s.front, s.back, top, bottom); len(shifts) > 0 {
			s.paintShiftOrDiff(shifts, top, bottom)
			return
		}
		dirty = changedAgainst(s.front, s.back)
	}
	s.frame.paint(s.back, top, bottom, dirty)
	s.frame.end()
}

func (s *Screen) paintShiftOrDiff(shifts []verticalShift, top, bottom int) {
	for _, shift := range shifts {
		s.scratch.restart(s.depth)
		s.scratch.scroll(s.back, shift)
		s.scratch.end()
		if len(s.frame.out) == 0 || len(s.scratch.out) < len(s.frame.out) {
			s.frame, s.scratch = s.scratch, s.frame
		}
	}

	// Past this length the plain diff cannot win, even before closing its last link.
	s.scratch.restart(s.depth)
	dirty := changedAgainst(s.front, s.back)
	for row := top; row < bottom; row++ {
		s.scratch.paint(s.back, row, row+1, dirty)
		if len(s.scratch.out) >= len(s.frame.out) {
			return
		}
	}
	s.scratch.end()
	if len(s.scratch.out) <= len(s.frame.out) {
		s.frame, s.scratch = s.scratch, s.frame
	}
}

// screenCursor adds the absolute position that a Screen re-anchors against.
type screenCursor struct {
	belief cursorBelief
	pos    image.Point
}

func (c *screenCursor) forget() { c.belief.forget() }

// emit re-anchors absolutely after any cell output: the terminal's advance over
// cells is only estimated by ClusterWidth, so the painter's cursor belief can
// differ from where the last glyph actually left the terminal cursor.
func (c *screenCursor) emit(p *painter, next Cursor, cellsChanged bool) {
	if !next.Visible {
		p.out = c.belief.appendVisibility(p.out, false)
		return
	}
	p.out = c.belief.appendStyle(p.out, next.Style)
	if cellsChanged || !c.belief.showing() || next.Pos != c.pos {
		p.forcePos()
		p.moveToPoint(next.Pos)
		c.pos = next.Pos
	}
	p.out = c.belief.appendVisibility(p.out, true)
}
