package grid

import (
	"image"
	"io"
	"slices"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

const eraseLine = ansi.CSI + string(ansi.EL)

// Inline keeps finished output in terminal scrollback and draws the active block
// relative to its last cursor anchor. Autowrap must be enabled so live rows form
// one soft-wrapped logical line. Resizing requires the terminal to preserve the
// cursor's logical line, as xterm.js does by default, or to leave all rows
// un-reflowed. A full repaint restores truncated cells.
// Rows pushed into scrollback by a height smaller than the live block cannot be
// recovered without owning the terminal's history.
//
// An Inline belongs to one goroutine and must not be copied after first use.
// Prepare and synchronous publication callbacks may read the canvas but cannot
// mutate retained frame views or reenter mutating Inline methods; violations panic.
type Inline struct {
	_ identity.NoCopy
	frameBuffer

	// anchor changes only as one value: Prepare encodes against it and Commit
	// adopts the candidate. A failed synchronous write makes relative placement
	// unknowable and permanently ends the session.
	anchor inlineAnchor

	buf []byte
}

// NewInline uses the terminal's current viewport dimensions. The live block
// occupies only rows drawn by the frame. Publication requires dimensions accepted
// by [ValidateTerminalSize]; changing content height does not resize the viewport.
func NewInline(w, h int) *Inline { return (NativeTarget{}).Inline(w, h) }

// Inline creates a canvas fixed to the native destination for its lifetime.
func (target NativeTarget) Inline(w, h int) *Inline {
	return &Inline{
		frameBuffer: newFrameBuffer(w, h, target),
		anchor:      inlineAnchor{full: true},
	}
}

// Resize reports the terminal's current viewport dimensions because Inline cannot
// observe terminal reflow itself. Changing the live block's height only requires a
// new frame. Prepare projects caller-owned frozen contributions at the current width.
func (i *Inline) Resize(w, h int) {
	if i.resize(w, h) {
		i.invalidate()
	}
}

// SetDepth says how much colour the terminal can show. It forces a full repaint,
// because every row the terminal is holding was encoded at the old depth.
// An invalid depth is a programmer error and panics before changing the canvas.
func (i *Inline) SetDepth(d Depth) {
	if i.setDepth(d) {
		i.invalidate()
	}
}

func (i *Inline) Invalidate() {
	i.publication.requireIdle()
	i.invalidate()
}

func (i *Inline) invalidate() {
	i.anchor.full = true
	i.anchor.cursor.forget()
}

// inlineAnchor is everything a committed inline output establishes about the
// terminal: where the block starts relative to the cursor, what the cursor shows,
// and whether the block was already left behind.
type inlineAnchor struct {
	rows   int
	at     image.Point
	cursor cursorBelief
	// A full repaint restores cells and terminal-native regions as one composition.
	full bool
	// Completion belongs to Inline so exit and handover callers can finish the
	// same block without each retaining a competing completion flag.
	left bool
}

// Prepare composes immutable permanent contributions and the live frame together.
// Only Commit advances their shared terminal anchor and diff baseline. Refusal
// leaves the caller's publication queue untouched and the old display authoritative.
func (i *Inline) Prepare(contents ...Frozen) (*Output, error) {
	return i.prepareOutput(func() ([]byte, func(), error) { return i.encode(contents) })
}

func (i *Inline) encode(contents []Frozen) ([]byte, func(), error) {
	before := i.anchor
	defer func() { i.anchor = before }()
	width, height := i.Size()
	if err := ValidateTerminalSize(width, height); err != nil {
		return nil, nil, err
	}
	if err := i.checkTargets(); err != nil {
		return nil, nil, err
	}
	for _, content := range contents {
		if err := content.fits(width); err != nil {
			return nil, nil, err
		}
	}
	used := i.used()
	i.buf = i.buf[:0]
	at, err := i.compose(used, contents)
	if err != nil {
		return nil, nil, err
	}
	after := i.anchor
	after.rows, after.at, after.full = used, at, false
	if len(i.buf) > 0 {
		after.left = false
	}
	return synchronized(i.buf), func() {
		i.anchor = after
		i.swap()
	}, nil
}

// Flush writes and commits one synchronous transaction. A failed write poisons
// this canvas; asynchronous runtimes use Prepare and settle after admission.
func (i *Inline) Flush(w io.Writer, contents ...Frozen) error {
	return i.publication.commit(w, func() (*Output, error) { return i.Prepare(contents...) })
}

// PrepareFinish leaves the accepted live block behind. It uses the same writer
// admission transaction as ordinary output, so a refused cleanup does not move
// the remembered anchor.
func (i *Inline) PrepareFinish() (*Output, error) {
	return i.prepareOutput(i.encodeFinish)
}

func (i *Inline) encodeFinish() ([]byte, func(), error) {
	if err := ValidateTerminalSize(i.Size()); err != nil {
		return nil, nil, err
	}
	var payload []byte
	if !i.anchor.left {
		if i.anchor.rows > 0 {
			if i.anchor.at.Y > 0 {
				payload = ansi.AppendCSI(payload, ansi.CUU, i.anchor.at.Y)
			}
			// Hard line breaks detach accepted rows from the live reflow group
			// before a shell or foreground child moves the cursor elsewhere.
			_, height := i.Size()
			for range min(i.anchor.rows, height) {
				payload = append(payload, "\r\n"...)
			}
		}
		payload = append(payload, osc8Close...)
		payload = append(payload, sgrReset...)
		payload = append(payload, ansi.CursorReset.Sequence()...)
		payload = append(payload, showCursor...)
	}
	return payload, func() {
		i.anchor.rows, i.anchor.at = 0, image.Point{}
		i.anchor.left = true
		i.invalidate()
	}, nil
}

// Finish synchronously leaves the accepted block below the terminal cursor.
// It refuses reentry while another output is prepared but unsettled.
func (i *Inline) Finish(w io.Writer) error {
	return i.publication.commit(w, i.PrepareFinish)
}

func (i *Inline) used() int {
	_, h := i.Size()
	last := -1
	for y := h - 1; y >= 0; y-- {
		if len(trimBlankTail(i.back.row(y))) > 0 {
			last = y
			break
		}
	}
	if i.placed.Visible {
		last = max(last, i.placed.Pos.Y)
	}
	// Native regions contribute height even without cells, otherwise the
	// next relative frame could move above rows the live block still occupies.
	for _, region := range i.back.regions() {
		last = max(last, region.rect.Max.Y-1)
	}
	return last + 1
}

// compose builds this frame's payload, or leaves it empty when the terminal is
// already showing this frame. It returns where the payload would leave the cursor,
// which is the anchor only a completed write may adopt.
func (i *Inline) compose(used int, contribution []Frozen) (image.Point, error) {
	pending := slices.ContainsFunc(contribution, func(f Frozen) bool { return f.RowCount() > 0 })
	if !pending && !i.compositionNeeded(used) {
		return i.anchor.at, nil
	}
	full := i.anchor.full || used > i.anchor.rows || pending || i.regionsNeedRepaint()
	if full {
		if err := eraseRegions(i.target, &i.buf, i.front.regions()); err != nil {
			return i.anchor.at, err
		}
	}

	// The terminal's style at the start of a frame is not knowable — another program
	// may have written to it — so a frame that writes anything makes it knowable.
	i.buf = append(i.buf, osc8Close...)
	i.buf = append(i.buf, sgrReset...)

	i.buf = append(i.buf, '\r')
	if i.anchor.at.Y > 0 {
		i.csi(ansi.CUU, i.anchor.at.Y)
	}
	written := i.composePending(contribution)
	// A shorter viewport can strand a prefix in scrollback. Visiting more than
	// its height would scroll the replacement block out of reach as well.
	_, height := i.Size()
	extra := max(min(i.anchor.rows, height)-written-used, 0)
	total := i.composeRows(used, extra, full)
	return i.composeEnd(used, total, full)
}

func (i *Inline) compositionNeeded(used int) bool {
	if i.anchor.full || i.anchor.rows > used ||
		!sameRegions(i.front.regions(), i.back.regions()) || i.cursorPending() {
		return true
	}
	for y := range used {
		if i.rowChanged(y, false) {
			return true
		}
	}
	return false
}

// composePending writes each reflowed row before the live block, leaving the
// cursor at the start of the new block, and reports how many rows it wrote.
func (i *Inline) composePending(contents []Frozen) int {
	width, _ := i.Size()
	written := 0
	for _, content := range contents {
		content.reflow(width, func(parts []frozenPart, columns int) {
			p := painter{out: i.buf, depth: i.depth}
			for _, part := range parts {
				part.paint(&p)
			}
			i.buf = p.endRow()
			if columns < width {
				i.buf = append(i.buf, eraseLine...)
			}
			i.buf = append(i.buf, "\r\n"...)
			written++
		})
	}
	return written
}

func (i *Inline) composeRows(used, extra int, full bool) int {
	if full {
		i.composeRowGroup(used)
	}
	for y := range used {
		if y > 0 {
			i.csi(ansi.CUD, 1)
		}
		if !i.rowChanged(y, full) {
			continue
		}
		i.buf = appendCells(i.buf, i.back.row(y), i.depth)
		i.buf = append(i.buf, '\r')
	}
	for y := used; y < used+extra; y++ {
		if y > 0 {
			i.buf = append(i.buf, "\r\n"...)
		}
		i.buf = append(i.buf, eraseLine...)
	}
	return used + extra
}

// Blank rows establish delayed-autowrap links before painting independent atoms:
// adjacent real rows could otherwise combine at their shared margin. Subsequent
// CR/CUD movement preserves these links; LF or whole-row erasure would sever them.
func (i *Inline) composeRowGroup(rows int) {
	if rows == 0 {
		return
	}
	// A visible suffix left by a height shrink must not stay joined to the
	// old prefix that the terminal has already moved into history.
	i.buf = append(i.buf, eraseLine...)
	width, _ := i.Size()
	for range rows * width {
		i.buf = append(i.buf, ' ')
	}
	i.buf = append(i.buf, '\r')
	if rows > 1 {
		i.csi(ansi.CUU, rows-1)
	}
}

func (i *Inline) rowChanged(y int, full bool) bool {
	return full || !rowEqual(i.front, y, i.back, y)
}

func (i *Inline) composeEnd(used, total int, full bool) (image.Point, error) {
	// Opaque regions follow restored cells so those cells cannot overwrite
	// them. Cursor restoration follows every painter callback.
	cur, err := i.paintRegions(image.Pt(0, max(total-1, 0)), full)
	if err != nil {
		return i.anchor.at, err
	}

	at := image.Pt(0, max(used-1, 0))
	if up := cur.Y - at.Y; up > 0 {
		i.csi(ansi.CUU, up)
	}
	if down := at.Y - cur.Y; down > 0 {
		i.csi(ansi.CUD, down)
	}
	if cur.X > 0 {
		i.buf = append(i.buf, '\r')
	}
	return i.placeCursor(at), nil
}

// Paint the next ordered composition after its cells, using the same relative
// anchor as every other movement in an inline block.
func (i *Inline) paintRegions(cur image.Point, full bool) (image.Point, error) {
	if !full || len(i.back.regions()) == 0 {
		return cur, nil
	}
	out := &i.buf
	move := func(to image.Point) {
		if up := cur.Y - to.Y; up > 0 {
			i.csi(ansi.CUU, up)
		}
		if down := to.Y - cur.Y; down > 0 {
			i.csi(ansi.CUD, down)
		}
		i.buf = append(i.buf, '\r')
		if to.X > 0 {
			i.csi(ansi.CUF, to.X)
		}
		cur = to
	}
	if err := paintRegions(i.target, out, i.back.regions(), move); err != nil {
		return cur, err
	}
	return cur, nil
}

func (i *Inline) cursorPending() bool {
	return i.anchor.cursor.differs(i.placed) || i.placed.Visible && i.placed.Pos != i.anchor.at
}

func (i *Inline) placeCursor(at image.Point) image.Point {
	if !i.placed.Visible {
		i.buf = i.anchor.cursor.appendVisibility(i.buf, false)
		return at
	}
	i.buf = i.anchor.cursor.appendStyle(i.buf, i.placed.Style)
	// The cursor is never below the block: a frame that placed one counts its row as
	// drawn, which is what makes the block tall enough to hold it.
	if up := at.Y - i.placed.Pos.Y; up > 0 {
		i.csi(ansi.CUU, up)
	}
	if i.placed.Pos.X > 0 {
		i.csi(ansi.CUF, i.placed.Pos.X)
	}
	i.buf = i.anchor.cursor.appendVisibility(i.buf, true)
	return i.placed.Pos
}

func (i *Inline) csi(function ansi.Function, n int) {
	i.buf = ansi.AppendCSI(i.buf, function, n)
}
