package grid

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"unsafe"

	"github.com/Tangerg/oolong/ui/core/internal/grapheme"
)

// ErrCaptureLimit refuses content before a permanent-output owner accepts it.
var ErrCaptureLimit = errors.New("grid: captured content exceeds its budget")

var errScrollbackPaint = fmt.Errorf("grid: scrollback cannot retain native paint regions: %w", errors.ErrUnsupported)

const defaultCaptureBytes = 16 << 20

// captureWindowCells bounds the scratch surface a capture draws through, so the
// scratch follows the capture's width rather than its content's height.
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
// copying its cell rectangle.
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
	b := frozenBuilder{
		rows:  make([]frozenRow, 0, height),
		width: cfg.Width,
		bytes: int64(height) * frozenRowBytes,
		limit: cfg.MaxBytes,
	}
	window := min(height, max(captureWindowCells/cfg.Width, 1))
	surface := NewSurface(cfg.Width, window)
	surface.SetGround(cfg.Ground)
	surface.capture = &captureStorage{limit: cfg.MaxBytes, links: make(map[string]capturedLink)}
	defer surface.releaseScratch()
	for top := 0; top < height; top += window {
		rows := min(window, height-top)
		if top > 0 {
			// Only the rows this window draws are frozen, so only they start blank.
			clear(surface.cells[:rows*cfg.Width])
		}
		cfg.Content.Draw(surface.borrow(nil).Sub(Area(0, -top, cfg.Width, height)))
		surface.endDrawing()
		if surface.capture.err != nil {
			return Frozen{}, surface.capture.err
		}
		for y := range rows {
			if err := b.freeze(surface.row(y), surface.capture); err != nil {
				return Frozen{}, err
			}
		}
	}
	return b.finish(), nil
}

// A capture's scratch borrows the text it draws, which Go keeps immutable, and
// its frozen rows copy what they keep. What it owns while drawing is one copy of
// each distinct link target, whichever window draws it, and the clusters a
// zero-width extension joins. Admission happens before copying caller data,
// including text that a later drawing operation overwrites.
type captureStorage struct {
	limit, used int64
	err         error
	links       map[string]capturedLink
}

// capturedLink is a capture's copy of a link target, and whether a frozen row
// has already paid for it.
type capturedLink struct {
	owned   string
	charged bool
}

func (p *captureStorage) ownLink(target string) string {
	if target == "" {
		return ""
	}
	if link, ok := p.links[target]; ok {
		return link.owned
	}
	if !p.reserve(int64(len(target))) {
		return ""
	}
	owned := ownedCluster(target)
	p.links[owned] = capturedLink{owned: owned}
	return owned
}

// reserve is the one budget rule for strings a capture allocates while drawing.
// Callers reserve before building a string, so an oversized one is refused
// without first being copied.
func (p *captureStorage) reserve(cost int64) bool {
	if p == nil {
		return true
	}
	if cost > p.limit-p.used {
		p.err = ErrCaptureLimit
		return false
	}
	p.used += cost
	return true
}

// Once a window's drawing ends, a frozen row charges only the first retained
// occurrence of each link. Overwritten data never counts against a published
// receipt.
func (p *captureStorage) retainedCost(target string) int64 {
	link, ok := p.links[target]
	if !ok || link.charged {
		return 0
	}
	link.charged = true
	p.links[target] = link
	return int64(len(target))
}

type frozenBuilder struct {
	Frozen
	content []byte
	limit   int64
}

// freeze appends one drawn row within the limit. View keeps every row a
// sequence of complete atoms, so a head's span says how many cells it covers.
func (b *frozenBuilder) freeze(cells cellRow, links *captureStorage) error {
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
			cost += frozenRunBytes + links.retainedCost(head.Link)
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

// finish copies what grew by appending, so the frozen rows keep no spare capacity.
func (b *frozenBuilder) finish() Frozen {
	f := b.Frozen
	f.text = string(b.content)
	f.runs = slices.Clone(f.runs)
	return f
}

func (cfg CaptureConfig) normalized() (CaptureConfig, error) {
	if cfg.Width <= 0 || cfg.MaxBytes < 0 {
		return CaptureConfig{}, errors.New("grid: invalid capture configuration")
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
	var rows [][]Cell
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
