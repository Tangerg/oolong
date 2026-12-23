package grid

import (
	"image"
	"io"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Screen draws the whole terminal screen and writes only what changed. It belongs to
// one goroutine and must not be copied after first use. Changing the canvas, or
// writing to one of its views, from a callback of Prepare or Flush panics.
//
// The terminal must have autowrap on; Screen turns it off only while a glyph could
// cross the right margin. A terminal with an older width table may show only part of
// a compound glyph.
type Screen struct {
	_ identity.NoCopy
	frameBuffer

	cursor screenCursor

	// frame and scratch hold two encodings of one frame, a scroll and a plain diff. The
	// shorter one is sent.
	frame   painter
	scratch painter

	// full is set while the terminal's contents are unknown.
	full bool
}

func NewScreen(w, h int) *Screen { return (NativeTarget{}).Screen(w, h) }

// Screen returns a canvas that accepts native resources of target.
func (target NativeTarget) Screen(w, h int) *Screen {
	return &Screen{
		frameBuffer: newFrameBuffer(w, h, target),
		full:        true,
	}
}

// Resize makes the next frame repaint everything if the size changed.
func (s *Screen) Resize(w, h int) {
	if s.resize(w, h) {
		s.invalidate()
	}
}

// SetDepth sets the terminal's color depth. A change repaints everything, and an
// invalid depth panics.
func (s *Screen) SetDepth(d Depth) {
	if s.setDepth(d) {
		s.invalidate()
	}
}

// Invalidate makes the next frame repaint everything. Call it after another program
// has used the terminal.
func (s *Screen) Invalidate() {
	s.publication.requireIdle()
	s.invalidate()
}

func (s *Screen) invalidate() {
	s.full = true
	s.cursor.forget()
}

// Prepare encodes the frame. It does not count as shown until the [Output] is
// committed.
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

// Flush prepares, writes and commits one frame. A failed write ends the canvas. A
// host with its own write queue uses [Screen.Prepare].
func (s *Screen) Flush(w io.Writer) error {
	return s.publication.commit(w, s.Prepare)
}

func (s *Screen) paintRegions() error {
	if err := paintRegions(s.target, &s.frame.out, s.back.regions(), s.frame.moveToPoint); err != nil {
		return err
	}
	if len(s.back.regions()) > 0 {
		// The encoder cannot see where a painter left the cursor.
		s.frame.forcePos()
	}
	return nil
}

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

	// The plain diff has lost once it is as long as the best scroll.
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

type screenCursor struct {
	belief cursorBelief
	pos    image.Point
}

func (c *screenCursor) forget() { c.belief.forget() }

// emit positions the cursor absolutely after any output, because a terminal may
// advance differently from [ClusterWidth].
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
