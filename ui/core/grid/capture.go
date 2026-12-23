package grid

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/Tangerg/oolong/ui/core/internal/grapheme"
)

// ErrCaptureLimit refuses content before a permanent-output owner accepts it.
var ErrCaptureLimit = errors.New("grid: captured content exceeds its budget")

var (
	errScrollbackPaint          = fmt.Errorf("grid: scrollback cannot retain native paint regions: %w", errors.ErrUnsupported)
	errOversizedScrollbackPaint = errors.Join(ErrCaptureLimit, errScrollbackPaint)
)

const defaultCaptureBytes = 16 << 20

// Each window holds at most this many cells or one wider terminal row.
const captureWindowCells = 1 << 16

const (
	frozenRowBytes = int64(unsafe.Sizeof(frozenRow{}))
	frozenRunBytes = int64(unsafe.Sizeof(frozenRun{}))
)

// CaptureConfig bounds what a capture keeps, its rows, text and link targets,
// together with the strings it allocates while drawing. The bound covers
// framework allocations, not allocations made inside user callbacks.
type CaptureConfig struct {
	Content  Drawable
	Width    int
	Ground   Ground
	MaxBytes int64
}

// Frozen contains only owned cell values. It retains no drawable, painter,
// borrowed view, or caller-owned slice, so accepted output cannot change later.
// Its zero value is empty and copies share immutable storage.
//
// A row is kept as runs of display atoms that share an appearance and a shape,
// so it costs about its text rather than a [Cell] per column.
type Frozen struct {
	// text is every atom's content, row after row.
	text string
	runs []frozenRun
	// rows are where each row ends in text and runs.
	rows  []frozenRow
	width int
	// widest is the widest atom, the narrowest width the rows reflow to.
	widest int
	bytes  int64
}

type frozenRow struct{ text, runs int }

// frozenRun is atoms consecutive display atoms with one appearance. Each takes
// size bytes of text and has span as its head's span; a blank has no text.
type frozenRun struct {
	link        string
	size, atoms int
	span        span
	style       Style
}

func (r *frozenRun) matches(head *Cell) bool {
	return r.style == head.Style && r.link == head.Link && r.size == len(head.content) && r.span == head.span
}

// Capture measures once. Content taller than the scratch it draws through is
// drawn once per window of rows, and each row is visible to exactly one drawing.
// Failure transfers nothing; the drawing view expires even if the callback exits
// abnormally. Native paint needs a live frame and cannot be made permanent by
// copying its cell rectangle. A single row must pass [ValidateTerminalSize]
// before measurement. Refusals from the same drawing are joined.
func Capture(cfg CaptureConfig) (Frozen, error) {
	var err error
	cfg, err = cfg.normalized()
	if err != nil {
		return Frozen{}, err
	}
	if IsNilDrawable(cfg.Content) {
		return Frozen{}, nil
	}
	height := cfg.Content.HeightForWidth(cfg.Width)
	if height <= 0 {
		return Frozen{}, nil
	}
	if int64(height) > cfg.MaxBytes/frozenRowBytes {
		return Frozen{}, ErrCaptureLimit
	}
	b, _ := captureBuilders.Get().(*frozenBuilder)
	if b == nil {
		b = &frozenBuilder{}
	}
	defer b.release()
	b.width, b.limit = cfg.Width, cfg.MaxBytes
	b.rows = make([]frozenRow, 0, height)
	b.bytes = int64(height) * frozenRowBytes
	window := min(height, max(captureWindowCells/cfg.Width, 1))
	n := cfg.Width * window
	b.cells = slices.Grow(b.cells[:0], n)[:n]
	for len(b.rows) < height {
		if err := b.draw(cfg, height); err != nil {
			return Frozen{}, err
		}
	}
	return b.finish(), nil
}

var captureBuilders sync.Pool

// A capture borrows text and owns its joined clusters and distinct links.
// Each of the two budgets uses MaxBytes. Overwritten strings count against
// scratch space even if they never reach the frozen rows.
type frozenBuilder struct {
	Frozen
	content                 []byte
	cells                   []Cell
	links                   map[string]capturedLink
	limit, scratchBytes     int64
	overBudget, nativePaint bool
}

// Pool at most one window of cells plus the same amount of encoding
// scratch. A large document must not set the cost of later small captures.
func (b *frozenBuilder) release() {
	const windowBytes = captureWindowCells * int64(unsafe.Sizeof(Cell{}))
	if cap(b.cells) > captureWindowCells || int64(cap(b.runs))*frozenRunBytes+int64(cap(b.content)) > windowBytes {
		return
	}
	clear(b.cells)
	clear(b.content)
	clear(b.runs)
	*b = frozenBuilder{cells: b.cells, content: b.content[:0], runs: b.runs[:0]}
	captureBuilders.Put(b)
}

func (b *frozenBuilder) draw(cfg CaptureConfig, height int) error {
	top := len(b.rows)
	rows := min(len(b.cells)/b.width, height-top)
	cells := b.cells[:b.width*rows]
	if top > 0 {
		clear(cells)
	}
	// A retained view must expire before another window sees these cells.
	surface := Surface{w: b.width, h: rows, cells: cells, ground: cfg.Ground, capture: b}
	defer surface.releaseScratch()
	cfg.Content.Draw(surface.borrow(nil).Sub(Area(0, -top, b.width, height)))
	switch {
	case b.overBudget && b.nativePaint:
		return errOversizedScrollbackPaint
	case b.overBudget:
		return ErrCaptureLimit
	case b.nativePaint:
		return errScrollbackPaint
	}
	for y := range rows {
		if err := b.freeze(surface.row(y)); err != nil {
			return err
		}
	}
	return nil
}

// capturedLink is a capture's copy of a link target, and whether a frozen row
// has already paid for it.
type capturedLink struct {
	owned   string
	charged bool
}

func (b *frozenBuilder) ownLink(target string) string {
	if target == "" {
		return ""
	}
	if link, ok := b.links[target]; ok {
		return link.owned
	}
	if !b.reserve(int64(len(target))) {
		return ""
	}
	if b.links == nil {
		b.links = make(map[string]capturedLink)
	}
	owned := strings.Clone(target)
	b.links[owned] = capturedLink{owned: owned}
	return owned
}

// reserve is the one budget rule for strings a capture allocates while drawing.
// Callers reserve before building a string, so an oversized one is refused
// without first being copied.
func (b *frozenBuilder) reserve(cost int64) bool {
	if b == nil {
		return true
	}
	if cost > b.limit-b.scratchBytes {
		b.overBudget = true
		return false
	}
	b.scratchBytes += cost
	return true
}

// Once a window's drawing ends, a frozen row charges only the first retained
// occurrence of each link. Overwritten data never counts against a published
// receipt.
func (b *frozenBuilder) retainedCost(target string) int64 {
	link, ok := b.links[target]
	if !ok || link.charged {
		return 0
	}
	link.charged = true
	b.links[target] = link
	return int64(len(target))
}

// freeze appends one drawn row within the limit. View keeps every row a
// sequence of complete atoms, so a head's span says how many cells it covers.
func (b *frozenBuilder) freeze(cells cellRow) error {
	cells = trimBlankTail(cells)
	first := len(b.runs)
	for x := 0; x < len(cells); {
		head := &cells[x]
		width := head.Width()
		x += width
		last := len(b.runs) - 1
		extend := last >= first && b.runs[last].matches(head)
		cost := int64(len(head.content))
		if !extend {
			cost += frozenRunBytes + b.retainedCost(head.Link)
		}
		if cost > b.limit-b.bytes {
			return ErrCaptureLimit
		}
		b.bytes += cost
		b.widest = max(b.widest, width)
		if extend {
			b.runs[last].atoms++
		} else {
			b.runs = append(b.runs, frozenRun{link: head.Link, size: len(head.content), atoms: 1, span: head.span, style: head.Style})
		}
		b.content = append(b.content, head.content...)
	}
	b.rows = append(b.rows, frozenRow{text: len(b.content), runs: len(b.runs)})
	return nil
}

// Only exact-sized, independently owned rows and runs leave the capture.
func (b *frozenBuilder) finish() Frozen {
	f := b.Frozen
	f.text = string(b.content)
	f.runs = make([]frozenRun, len(b.runs))
	copy(f.runs, b.runs)
	return f
}

func (cfg CaptureConfig) normalized() (CaptureConfig, error) {
	if err := ValidateTerminalSize(cfg.Width, 1); err != nil {
		return CaptureConfig{}, err
	}
	if cfg.MaxBytes < 0 {
		return CaptureConfig{}, errors.New("grid: negative capture budget")
	}
	cfg.MaxBytes = cmp.Or(cfg.MaxBytes, defaultCaptureBytes)
	return cfg, nil
}

// Width is the capture width; Rows can project these same atoms at another width.
func (f Frozen) Width() int { return f.width }

// RowCount includes intentional empty rows in the complete captured content.
func (f Frozen) RowCount() int { return len(f.rows) }

// StoredBytes counts owned row, run, text and link storage, excluding caller allocations and encoding.
func (f Frozen) StoredBytes() int64 { return f.bytes }

// Rows returns owned rows reflowed at width. A complete display atom is never
// split. An atom wider than the target refuses the whole projection, leaving
// accepted content available to the compositor at a representable width.
func (f Frozen) Rows(width int) ([][]Cell, error) {
	if err := f.fits(width); err != nil {
		return nil, err
	}
	rows := slices.Grow([][]Cell(nil), len(f.rows))
	f.reflow(width, func(parts []frozenPart, columns int) {
		row := make([]Cell, 0, columns)
		for _, part := range parts {
			row = part.appendCells(row)
		}
		rows = append(rows, row)
	})
	return rows, nil
}

func (f Frozen) fits(width int) error {
	if width <= 0 {
		return errors.New("grid: frozen rows require a positive width")
	}
	if f.widest > width {
		return fmt.Errorf("grid: captured atom width %d exceeds width %d: %w", f.widest, width, errors.ErrUnsupported)
	}
	return nil
}

// frozenPart is the first atoms of a run, whose content is text.
type frozenPart struct {
	run   *frozenRun
	text  string
	atoms int
}

// reflow yields each captured row in pieces no wider than width, which must fit
// f, filling each piece with whole atoms before starting the next. A piece is
// the parts of runs it holds and the columns they take; the parts are valid
// only until yield returns.
func (f Frozen) reflow(width int, yield func(parts []frozenPart, columns int)) {
	var parts []frozenPart
	text, runs := 0, 0
	for _, row := range f.rows {
		content := f.text[text:row.text]
		parts = parts[:0]
		columns := 0
		for i := runs; i < row.runs; i++ {
			run := &f.runs[i]
			cells := run.span.width()
			for atoms := run.atoms; atoms > 0; {
				fit := min(atoms, (width-columns)/cells)
				if fit == 0 {
					yield(parts, columns)
					parts, columns = parts[:0], 0
					continue
				}
				size := fit * run.size
				parts = append(parts, frozenPart{run: run, text: content[:size], atoms: fit})
				content = content[size:]
				atoms -= fit
				columns += fit * cells
			}
		}
		yield(parts, columns)
		text, runs = row.text, row.runs
	}
}

// One-byte cell content is printable ASCII. Other multi-atom runs can be
// written together only if the terminal will preserve every internal boundary.
func (part frozenPart) paint(p *painter) {
	run, text := part.run, part.text
	cells := run.span.width()
	if part.atoms == 1 || run.size <= 1 || grapheme.Separable(text) {
		p.run(text, run.size, cells*part.atoms, run.style, run.link)
		return
	}
	for len(text) > 0 {
		p.run(text[:run.size], run.size, cells, run.style, run.link)
		text = text[run.size:]
	}
}

func (part frozenPart) appendCells(dst []Cell) []Cell {
	run, text := part.run, part.text
	for range part.atoms {
		dst = append(dst, Cell{content: text[:run.size], Style: run.style, span: run.span, Link: run.link})
		text = text[run.size:]
		for offset := span(1); offset <= run.span; offset++ {
			dst = append(dst, Cell{Style: run.style, span: -offset, Link: run.link})
		}
	}
	return dst
}
