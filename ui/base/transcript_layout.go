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

// TranscriptLayout is where each block and its text stand in one frame. It never changes.
type TranscriptLayout struct {
	key         transcriptLayoutKey
	blocks      persistent.Sequence[placed]
	rows, start int
	first       BlockID
}

func (l TranscriptLayout) from(id BlockID) iter.Seq2[BlockID, placed] {
	return func(yield func(BlockID, placed) bool) {
		for i, block := range l.blocks.From(int(id - l.first)) { //nolint:gosec // G115: callers pass a placed identity.
			if !yield(l.first+BlockID(i), block) { //nolint:gosec // G115: an index is never negative.
				return
			}
		}
	}
}

// interior returns a digest of the blocks between two others, or zero if there are none.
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
	transcript *transcriptID
	revision   uint64
	width      int
}

// measure reuses the body and the text of a block that has not changed since l at the same
// width. The caller sets its top.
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

// retained returns the committed layout without the rows retired since. The rows keep their
// numbers, and scroll offsets count from its start.
func (t *Transcript) retained() TranscriptLayout {
	l := t.geometry.Value()
	retired := min(t.startRow-l.start, l.rows)
	l.start, l.rows = l.start+retired, l.rows-retired
	return l
}

// SameProjection reports whether row numbers mean the same in both layouts: the same
// transcript, revision and width.
func (l TranscriptLayout) SameProjection(other TranscriptLayout) bool { return l.key == other.key }

func (l TranscriptLayout) Width() int { return l.key.width }

func (l TranscriptLayout) Height() int { return l.rows }

// StartRow returns the number of the first row, which grows as blocks are retired.
func (l TranscriptLayout) StartRow() int { return l.start }

// EndRow returns the row after the last one.
func (l TranscriptLayout) EndRow() int { return l.start + l.rows }

func (l TranscriptLayout) FirstBlock() BlockID { return l.first }

// Block returns what the block shows in this layout, or nil if it is not part of it.
func (l TranscriptLayout) Block(id BlockID) grid.Drawable {
	b, _ := l.placed(id)
	return b.block
}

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

// visible returns the indexes of the blocks that touch a range of rows, last excluded.
func (l TranscriptLayout) visible(from, rows int) (first, last int) {
	n := l.blocks.Len()
	from, rows, ok := l.window(from, rows)
	if !ok {
		return n, n
	}
	first = sort.Search(n, func(i int) bool { b := l.blocks.At(i); return b.top+b.height > from })
	return first, first + sort.Search(n-first, func(i int) bool { return l.blocks.At(first+i).top >= from+rows })
}

// At returns the block at a row, and the row within the block.
func (l TranscriptLayout) At(row int) (BlockID, int, bool) {
	first, last := l.visible(row, 1)
	if first == last {
		return 0, 0, false
	}
	return l.first + BlockID(first), row - l.blocks.At(first).top, true //nolint:gosec // G115: an index is never negative.
}

// Draw draws the layout with row from at the top of view.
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

// Rows returns the text of a range of rows. A row without text is empty.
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

// Visible returns the blocks that touch a range of rows, the second one excluded.
func (l TranscriptLayout) Visible(from, rows int) (BlockID, BlockID) {
	a, b := l.visible(from, rows)
	return l.first + BlockID(a), l.first + BlockID(max(a, b)) //nolint:gosec // G115: indices are never negative.
}
