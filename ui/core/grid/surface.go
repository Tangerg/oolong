package grid

import (
	"image"
	"math"
	"strings"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/mattn/go-runewidth"
)

// Surface is a rectangle of cells, drawn through a [View]. It must not be copied
// after first use.
type Surface struct {
	_       identity.NoCopy
	drawing *viewScope
	capture *frozenBuilder

	w, h   int
	cells  []Cell
	ground Ground
	paints []painted
	// shown is the surface on display. A cell that is redrawn unchanged takes its text
	// from there instead of copying it.
	shown *Surface
}

// NewSurface returns a blank surface. A negative size becomes zero, and one that
// overflows int panics.
func NewSurface(w, h int) *Surface {
	s := &Surface{}
	s.Resize(w, h)
	return s
}

// Resize changes the size and blanks every cell. A size that overflows int panics.
func (s *Surface) Resize(w, h int) {
	s.resizeCells(w, h)
	s.clearRegions()
}

// resizeCells keeps the painter regions.
func (s *Surface) resizeCells(w, h int) {
	w, h, n := surfaceSize(w, h)
	s.endDrawing()
	if cap(s.cells) >= n {
		// The collector also scans the cells past the new length, which would keep old
		// strings alive.
		cells := s.cells[:cap(s.cells)]
		clear(cells)
		s.cells = cells[:n]
	} else {
		s.cells = make([]Cell, n)
	}
	s.w, s.h = w, h
}

// surfaceSize panics before its caller changes anything, so that both surfaces of a
// canvas keep one size.
func surfaceSize(w, h int) (int, int, int) {
	w, h = max(w, 0), max(h, 0)
	if h > 0 && w > math.MaxInt/h {
		panic("grid: surface dimensions overflow")
	}
	return w, h, w * h
}

func (s *Surface) Reset() {
	s.endDrawing()
	clear(s.cells)
	s.clearRegions()
}

func (s *Surface) clearRegions() {
	clear(s.paints)
	s.paints = s.paints[:0]
}

// releaseScratch detaches the cells, so that a view kept by a callback cannot hold
// pooled storage.
func (s *Surface) releaseScratch() {
	s.endDrawing()
	s.cells, s.paints, s.capture = nil, nil, nil
	s.w, s.h = 0, 0
}

func (s *Surface) Size() (w, h int) { return s.w, s.h }

// SetGround sets what default colors stand for. Resize and Reset keep it.
func (s *Surface) SetGround(g Ground) { s.ground = g }

func (s *Surface) Ground() Ground { return s.ground }

func (s *Surface) Bounds() image.Rectangle { return Area(0, 0, s.w, s.h) }

func (s *Surface) View() View {
	return View{surface: s, size: image.Pt(s.w, s.h), clip: s.Bounds()}
}

// CellAt returns a copy of the cell at (x, y). ok is false outside the surface.
func (s *Surface) CellAt(x, y int) (Cell, bool) {
	row := s.row(y)
	if x < 0 || x >= len(row) {
		return Cell{}, false
	}
	return row.cell(x), true
}

// Row returns a copy of row y, or nil outside the surface.
func (s *Surface) Row(y int) []Cell {
	row := s.row(y)
	if row == nil {
		return nil
	}
	cells := make([]Cell, len(row))
	for x := range row {
		cells[x] = row.cell(x)
	}
	return cells
}

func (s *Surface) row(y int) cellRow {
	if y < 0 || y >= s.h {
		return nil
	}
	return s.cells[y*s.w : (y+1)*s.w]
}

// CopyRows copies n rows of src from srcTop to dstTop. Rows outside either surface
// are skipped, and overlapping rows are safe. It does nothing if the widths differ.
func (s *Surface) CopyRows(src *Surface, srcTop, dstTop, n int) {
	if src.w != s.w || s.w == 0 {
		return
	}
	first := max(0, layout.Relative(0, srcTop), layout.Relative(0, dstTop))
	end := min(n, layout.Relative(src.h, srcTop), layout.Relative(s.h, dstTop))
	if first >= end {
		return
	}
	copy(s.cells[(dstTop+first)*s.w:(dstTop+end)*s.w], src.cells[(srcTop+first)*s.w:(srcTop+end)*s.w])
}

// restyle changes only atoms whose head is inside area, so that two adjacent areas
// never change one atom twice.
func (s *Surface) restyle(area image.Rectangle, mutate func(*Style)) {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		row := s.row(y)
		for x := row.firstHead(area.Min.X, area.Max.X); x < area.Max.X; x += row[x].Width() {
			mutate(&row[x].Style)
		}
	}
}

// columns fixes the width of ambiguous characters. The server's locale may differ
// from the terminal's.
var columns = &runewidth.Condition{EastAsianWidth: false, StrictEmojiNeutral: false}

const (
	halfwidthKatakanaVoicedSoundMark     = '\uff9e'
	halfwidthKatakanaSemivoicedSoundMark = '\uff9f'
)

// Render draws once and returns the rows as plain text without trailing blanks. The
// view expires when draw returns.
func Render(w, h int, draw func(View)) []string {
	s := NewSurface(w, h)
	defer s.releaseScratch()
	if draw != nil {
		draw(s.borrow(nil))
	}
	return s.Rows()
}

func (s *Surface) Rows() []string {
	out := make([]string, 0, s.h)
	for y := range s.h {
		var b strings.Builder
		for _, c := range s.row(y) {
			switch {
			case c.span < 0:
			case c.content == "":
				b.WriteByte(' ')
			default:
				b.WriteString(c.content)
			}
		}
		out = append(out, strings.TrimRight(b.String(), " "))
	}
	return out
}

func (s *Surface) regions() []painted { return s.paints }
