package grid

import (
	"image"
	"io"
	"slices"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

const eraseLine = ansi.CSI + string(ansi.EL)

// Inline keeps finished output in the terminal's scrollback and redraws a block below
// it. It belongs to one goroutine and must not be copied after first use. Changing
// the canvas, or writing to one of its views, from a callback of Prepare or Flush
// panics.
//
// The terminal must have autowrap on. On a resize it must either keep the wrapped
// line that holds the cursor together, as xterm.js does, or not reflow at all. Rows
// that a smaller height pushes into the scrollback cannot be redrawn.
type Inline struct {
	_ identity.NoCopy
	frameBuffer

	// anchor changes only as one value: Prepare encodes against it and Commit replaces
	// it. A failed write leaves it unknown, which ends the session.
	anchor inlineAnchor

	buf []byte
}

// NewInline takes the size of the viewport, which must pass [ValidateTerminalSize]
// before anything is published. The block takes only the rows a frame draws.
func NewInline(w, h int) *Inline { return (NativeTarget{}).Inline(w, h) }

// Inline returns a canvas that accepts native resources of target.
func (target NativeTarget) Inline(w, h int) *Inline {
	return &Inline{
		frameBuffer: newFrameBuffer(w, h, target),
		anchor:      inlineAnchor{full: true},
	}
}

// Resize takes the terminal's new viewport size. A block that grows or shrinks only
// needs a new frame.
func (i *Inline) Resize(w, h int) {
	if i.resize(w, h) {
		i.invalidate()
	}
}

// SetDepth sets the terminal's color depth. A change repaints everything, and an
// invalid depth panics.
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

// inlineAnchor is what the last committed output left on the terminal.
type inlineAnchor struct {
	rows   int
	at     image.Point
	cursor cursorBelief
	full   bool
	// left is set once the block is finished, so that both an exit and a handover may
	// finish it.
	left bool
}

// Prepare encodes contents and the current frame as one output. Neither counts as
// shown until the [Output] is committed. After an error the caller still owns
// contents.
func (i *Inline) Prepare(contents ...Frozen) (Output, error) {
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

// Flush prepares, writes and commits one output. A failed write ends the canvas. A
// host with its own write queue uses [Inline.Prepare].
func (i *Inline) Flush(w io.Writer, contents ...Frozen) error {
	return i.publication.commit(w, func() (Output, error) { return i.Prepare(contents...) })
}

// PrepareFinish encodes the output that leaves the block behind. It settles like any
// other [Output].
func (i *Inline) PrepareFinish() (Output, error) {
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
			// Hard line breaks end the wrapped line, so that later output cannot reflow the
			// block.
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

// Finish writes the output of [Inline.PrepareFinish].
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
	// A native region takes up rows even when it has no cells.
	for _, region := range i.back.regions() {
		last = max(last, region.rect.Max.Y-1)
	}
	return last + 1
}

// compose leaves the buffer empty if the terminal already shows this frame. It
// returns where the cursor ends up once the output is written.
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

	// Another program may have changed the terminal's style.
	i.buf = append(i.buf, osc8Close...)
	i.buf = append(i.buf, sgrReset...)

	i.buf = append(i.buf, '\r')
	if i.anchor.at.Y > 0 {
		i.csi(ansi.CUU, i.anchor.at.Y)
	}
	written := i.composePending(contribution)
	// A shorter viewport may have pushed the top of the old block into the scrollback.
	// Clearing more rows than fit would scroll the new block away.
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

// composePending writes the rows above the block and returns how many it wrote.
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
		i.buf = i.back.row(y).appendTo(i.buf, i.depth)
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

// composeRowGroup writes blanks through every right margin, so that autowrap joins
// the rows into one line; real text could combine across a margin. CR and CUD keep
// the joins, while LF or erasing a whole row would break them.
func (i *Inline) composeRowGroup(rows int) {
	if rows == 0 {
		return
	}
	// A row left by a height shrink must not stay joined to the rows in the scrollback.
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
	// Regions come after the cells, which would overwrite them.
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
	// used counts the cursor's row, so the cursor is never below the block.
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
