package grid

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"unsafe"
)

// ErrCaptureLimit refuses content before a permanent-output owner accepts it.
var ErrCaptureLimit = errors.New("grid: captured content exceeds its budget")

var errScrollbackPaint = fmt.Errorf("grid: scrollback cannot retain native paint regions: %w", errors.ErrUnsupported)

const defaultCaptureBytes = 16 << 20

// captureWindowCells bounds the scratch surface a capture draws through, so the
// scratch follows the capture's width rather than its content's height.
const captureWindowCells = 1 << 16

// CaptureConfig bounds the cells and owned strings a drawable leaves in the
// capture. The bound covers framework allocations, not allocations made inside
// user callbacks.
type CaptureConfig struct {
	Content  Drawable
	Width    int
	Ground   Ground
	MaxBytes int64
}

// Frozen contains only owned cell values. It retains no drawable, painter,
// borrowed view, or caller-owned slice, so accepted output cannot change later.
// Its zero value is empty and copies share immutable storage.
type Frozen struct {
	rows  [][]Cell
	width int
	bytes int64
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
	rowCost := int64(unsafe.Sizeof([]Cell{}))
	if int64(height) > cfg.MaxBytes/rowCost {
		return Frozen{}, ErrCaptureLimit
	}
	frozen := Frozen{rows: make([][]Cell, 0, height), width: cfg.Width, bytes: int64(height) * rowCost}
	window := min(height, max(captureWindowCells/cfg.Width, 1))
	surface := NewSurface(cfg.Width, window)
	surface.SetGround(cfg.Ground)
	surface.capture = &captureStorage{limit: cfg.MaxBytes, values: make(map[string]capturedString)}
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
		if err := surface.freeze(&frozen, rows, cfg.MaxBytes); err != nil {
			return Frozen{}, err
		}
	}
	return frozen, nil
}

// A permanent capture owns a distinct string once, whichever window draws it.
// Admission happens before copying caller data, including text that a later
// drawing operation overwrites.
type captureStorage struct {
	limit, used int64
	err         error
	values      map[string]capturedString
}

// capturedString is a capture's copy of a string, and whether a frozen row has
// already paid for it.
type capturedString struct {
	owned   string
	charged bool
}

func (p *captureStorage) own(value string) string {
	if value == "" {
		return ""
	}
	if captured, ok := p.values[value]; ok {
		return captured.owned
	}
	cost := int64(len(value))
	if !p.admits(cost) {
		return ""
	}
	owned := ownedCluster(value)
	p.values[owned] = capturedString{owned: owned}
	p.used += cost
	return owned
}

// admits is the one budget rule for owned strings. Callers ask before building
// a string so an oversized cluster is refused without first being copied.
func (p *captureStorage) admits(cost int64) bool {
	if p == nil || cost <= p.limit-p.used {
		return true
	}
	p.err = ErrCaptureLimit
	return false
}

// Once a window's drawing ends, a frozen row charges only the first retained
// occurrence of each string. Overwritten data never counts against a published
// receipt.
func (p *captureStorage) retainedCost(value string) int64 {
	captured, ok := p.values[value]
	if !ok || captured.charged {
		return 0
	}
	captured.charged = true
	p.values[value] = captured
	return int64(len(value))
}

// freeze appends the surface's first rows to f within limit.
func (s *Surface) freeze(f *Frozen, rows int, limit int64) error {
	for y := range rows {
		row := trimBlankTail(s.row(y))
		cost := int64(len(row)) * int64(unsafe.Sizeof(Cell{}))
		for _, cell := range row {
			cost += s.capture.retainedCost(cell.content) + s.capture.retainedCost(cell.Link)
		}
		if cost > limit-f.bytes {
			return ErrCaptureLimit
		}
		f.bytes += cost
		f.rows = append(f.rows, append([]Cell(nil), row...))
	}
	return nil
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

// StoredBytes counts owned cell, row-header, text and link storage, excluding caller allocations and encoding.
func (f Frozen) StoredBytes() int64 { return f.bytes }

// Rows returns owned rows reflowed at width. A complete display atom is never
// split. An atom wider than the target refuses the whole projection, leaving
// accepted content available to the compositor at a representable width.
func (f Frozen) Rows(width int) ([][]Cell, error) {
	rows, err := f.appendRows(nil, width)
	if err != nil {
		return nil, err
	}
	for index, row := range rows {
		rows[index] = slices.Clone(row)
	}
	return rows, nil
}

// appendRows borrows the captured cells for package-internal encoding.
func (f Frozen) appendRows(rows [][]Cell, width int) ([][]Cell, error) {
	if width <= 0 {
		return nil, errors.New("grid: frozen rows require a positive width")
	}
	for _, source := range f.rows {
		for len(source) > width {
			end := 0
			for end < width {
				unit := paintUnitAt(source, end, len(source)-end)
				if unit.width > width-end {
					break
				}
				end += unit.width
			}
			if end == 0 {
				return nil, fmt.Errorf("grid: captured atom width %d exceeds width %d: %w", source[0].Width(), width, errors.ErrUnsupported)
			}
			rows = append(rows, source[:end])
			source = source[end:]
		}
		rows = append(rows, source)
	}
	return rows, nil
}
