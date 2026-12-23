package base

import (
	"hash/maphash"
	"iter"
	"sort"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/persistent"
	"github.com/Tangerg/oolong/ui/core/text"
)

type placed struct {
	revision    uint64
	mapping     *transcriptTextMap
	block       grid.Drawable
	height, top int
}

// TranscriptLayout is immutable geometry and text mapping for one complete scene candidate.
type TranscriptLayout struct {
	key         transcriptLayoutKey
	blocks      persistent.Sequence[placed]
	rows, start int
	first       BlockID
}

// from yields the blocks from id on in display order.
func (l TranscriptLayout) from(id BlockID) iter.Seq2[BlockID, placed] {
	return func(yield func(BlockID, placed) bool) {
		for i, block := range l.blocks.From(int(id - l.first)) { //nolint:gosec // G115: callers pass a placed identity.
			if !yield(l.first+BlockID(i), block) { //nolint:gosec // G115: an index is never negative.
				return
			}
		}
	}
}

// interior identifies the content between two blocks, without retaining it.
// Zero means that there is none.
func (l TranscriptLayout) interior(first, last BlockID) uint64 {
	if last-first <= 1 {
		return 0
	}
	var h maphash.Hash
	h.SetSeed(projectionSeed)
	for id, block := range l.from(first + 1) {
		if id == last {
			break
		}
		identity := struct{ revision, text uint64 }{revision: block.revision}
		if block.mapping != nil {
			identity.text = block.mapping.fingerprint()
		}
		maphash.WriteComparable(&h, identity)
	}
	return h.Sum64()
}

type transcriptLayoutKey struct {
	owner    *byte
	revision uint64
	width    int
}

// Only a committed placement at the same width can lend its measured body and
// text mapping. Its absolute top belongs to the new frame.
func (l TranscriptLayout) measure(item *TranscriptItem, width int) placed {
	change := item.content()
	revision := uint64(change.BodyRevision)
	if l.Width() == width {
		if previous, ok := l.placed(item.id); ok && previous.revision == revision {
			return previous
		}
	}
	body := change.Body
	if prepared, ready := grid.PreparedLayout(body, width); ready {
		body = prepared
	}
	var height int
	if body != nil && width > 0 {
		height = max(body.HeightForWidth(width), 0)
	}
	return placed{revision: revision, block: body, height: height}
}

// retained is the committed layout without the rows retirement has removed since. Its
// coordinates are unchanged, and it starts where scroll offsets count from.
func (t *Transcript) retained() TranscriptLayout {
	l := t.geometry.Value()
	retired := min(t.startRow-l.start, l.rows)
	l.start, l.rows = l.start+retired, l.rows-retired
	return l
}

// SameProjection reports whether physical row coordinates refer to the same
// transcript, content revision and width.
func (l TranscriptLayout) SameProjection(other TranscriptLayout) bool { return l.key == other.key }

// Width is the column count used by every placement in this projection.
func (l TranscriptLayout) Width() int { return l.key.width }

// Height is the total retained row span in this projection.
func (l TranscriptLayout) Height() int { return l.rows }

// StartRow is the inclusive origin shared by drawing, selection and hit testing.
func (l TranscriptLayout) StartRow() int { return l.start }

// EndRow is the exclusive end of the checked row span.
func (l TranscriptLayout) EndRow() int { return l.start + l.rows }

// FirstBlock identifies the first retained content at preparation time.
func (l TranscriptLayout) FirstBlock() BlockID { return l.first }

// Block resolves the passive content held by this immutable layout, including earlier committed frames.
func (l TranscriptLayout) Block(id BlockID) grid.Drawable {
	b, _ := l.placed(id)
	return b.block
}

// Extent reads the placement in this immutable frame.
func (l TranscriptLayout) Extent(id BlockID) (top, height int, ok bool) {
	b, ok := l.placed(id)
	return b.top, b.height, ok
}

func (l TranscriptLayout) window(from, count int) (int, int, bool) {
	if count <= 0 || l.rows == 0 {
		return 0, 0, false
	}
	end := min(layout.Translate(from, count), l.EndRow())
	from = max(from, l.start)
	return from, max(end-from, 0), end > from
}

// visible is the half-open index span of the blocks touching a row window.
func (l TranscriptLayout) visible(from, rows int) (first, last int) {
	n := l.blocks.Len()
	from, rows, ok := l.window(from, rows)
	if !ok {
		return n, n
	}
	first = sort.Search(n, func(i int) bool { b := l.blocks.At(i); return b.top+b.height > from })
	return first, first + sort.Search(n-first, func(i int) bool { return l.blocks.At(first+i).top >= from+rows })
}

// At resolves a row to its content identity and local row offset, skipping empty placements.
func (l TranscriptLayout) At(row int) (BlockID, int, bool) {
	first, last := l.visible(row, 1)
	if first == last {
		return 0, 0, false
	}
	return l.first + BlockID(first), row - l.blocks.At(first).top, true //nolint:gosec // G115: an index is never negative.
}

// Draw clips the committed rows to view without reflowing their bodies.
func (l TranscriptLayout) Draw(view grid.View, from int) {
	visible := view.Visible()
	if visible.Empty() {
		return
	}
	first, last := l.visible(layout.Translate(from, visible.Min.Y), visible.Dy())
	for i, b := range l.blocks.From(first) {
		if i == last {
			break
		}
		if b.block != nil && b.height > 0 {
			b.block.Draw(view.Sub(grid.Area(0, b.top-from, l.Width(), b.height)))
		}
	}
}

// Rows returns a bounded physical row window, preserving empty slots for content without text.
func (l TranscriptLayout) Rows(from, count int) []text.Row {
	from, count, ok := l.window(from, count)
	if !ok {
		return nil
	}
	out := make([]text.Row, count)
	first, last := l.visible(from, count)
	for i, b := range l.blocks.From(first) {
		if i == last {
			break
		}
		if b.mapping == nil {
			continue
		}
		for i, row := range b.mapping.rows.From(max(from-b.top, 0)) {
			at := b.top + i - from
			if at >= len(out) {
				break
			}
			out[at] = row.Clone()
		}
	}
	return out
}

// Visible returns the half-open identity span touched by a row window.
func (l TranscriptLayout) Visible(from, rows int) (BlockID, BlockID) {
	a, b := l.visible(from, rows)
	return l.first + BlockID(a), l.first + BlockID(max(a, b)) //nolint:gosec // G115: indices are never negative.
}
