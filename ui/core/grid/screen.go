package grid

import (
	"image"
	"io"
)

// Screen owns double-buffered cells and the terminal publication model. Unchanged
// frames write nothing so cursor blinking is undisturbed. A Screen must not be copied
// after first use and belongs to one goroutine. Flush callbacks may read the canvas
// but cannot mutate it or retained frame views; reentrant mutations panic.
type Screen struct {
	noCopy noCopy
	frameBuffer

	cursor screenCursor

	// frame and scratch are reused across flushes. scratch measures a scroll
	// candidate before committing to it.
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
	if !s.setDepth(d) {
		return
	}
	s.frame.adoptDepth(d)
	s.scratch.adoptDepth(d)
	s.invalidate()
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
func (s *Screen) Prepare() (output *Output, err error) {
	s.beginPublication()
	beforeCursor := s.cursor
	defer func() {
		s.cursor = beforeCursor
		if output == nil {
			s.publication.end()
		}
	}()
	if s.publication.failure != nil {
		return nil, s.publication.failure
	}
	if err = s.checkTargets(); err != nil {
		return nil, err
	}
	full := s.full || s.regionsNeedRepaint()
	s.frame.restart()
	if full {
		if err := eraseRegions(s.target, &s.frame.out, s.front.regions()); err != nil {
			return nil, err
		}
	}
	s.paintCells(full)
	s.frame.end()
	if full {
		if err := s.paintRegions(); err != nil {
			return nil, err
		}
	}
	s.cursor.emit(&s.frame, s.placed, len(s.frame.out) > 0)
	afterCursor := s.cursor
	output = newOutput(synchronized(s.frame.out), func(commit bool) {
		if commit {
			s.cursor, s.full = afterCursor, false
			s.swap()
		}
		s.publication.end()
	})
	return output, nil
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

func (s *Screen) paintCells(full bool) {
	if full {
		s.frame.paint(s.back, 0, s.back.h, everything)
		return
	}
	if s.paintScroll() {
		return
	}
	s.frame.paint(s.back, 0, s.back.h, changedAgainst(s.front, s.back))
}

// Compare scroll candidates against a lower bound on ordinary diff cost.
// A winning candidate is shorter without encoding the rejected diff twice.
func (s *Screen) paintScroll() bool {
	// Terminal scrolling moves placements too; use ordinary diff while images exist.
	if len(s.front.paints) > 0 || len(s.back.paints) > 0 {
		return false
	}
	shifts := detectShifts(s.front, s.back)
	if len(shifts) == 0 {
		return false
	}
	floor := diffCostFloor(s.front, s.back)
	if floor == 0 {
		return false
	}

	best := -1
	bestLen := 0
	for i, shift := range shifts {
		s.scratch.restart()
		s.scratch.scroll(s.back, shift)
		n := len(s.scratch.out)
		if n < floor && (best < 0 || n < bestLen) {
			best, bestLen = i, n
		}
	}
	if best < 0 {
		return false
	}
	s.scratch.restart()
	s.scratch.scroll(s.back, shifts[best])
	s.frame.out = append(s.frame.out, s.scratch.out...)
	// The scratch painter established the style and cursor state that the frame
	// painter must now continue from.
	s.frame.adopt(&s.scratch)
	return true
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
