package base

import (
	"crypto/sha256"
	"encoding/binary"
	"sort"
	"sync"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// XOR of two prefix digests covers the blocks in their half-open interval.
// Each text digest includes its block ID and revision, so equal or exchanged
// bodies in different blocks cannot cancel one another. Points retain no bodies.
type projectionDigest [sha256.Size]byte

func (a projectionDigest) xor(b projectionDigest) projectionDigest {
	for i := range a {
		a[i] ^= b[i]
	}
	return a
}

type placed struct {
	revision    uint64
	mapping     *transcriptTextMap
	id          BlockID
	block       grid.Drawable
	height, top int
}

// TranscriptLayout is immutable geometry and text mapping for one complete scene candidate.
type TranscriptLayout struct {
	key         transcriptLayoutKey
	blocks      []placed
	ranges      *transcriptRangeIndex
	rows, start int
	first       BlockID
}

// Only selections with interior blocks need this immutable index. A point or
// range holds its digest alone, so a selection cannot pin historical renderers.
type transcriptRangeIndex struct {
	once     sync.Once
	prefixes []projectionDigest
}

func (l TranscriptLayout) interior(first, last BlockID) projectionDigest {
	if last-first <= 1 {
		return projectionDigest{}
	}
	index := l.ranges
	index.once.Do(func() {
		prefixes := make([]projectionDigest, len(l.blocks)+1)
		for i, block := range l.blocks {
			var data [16 + sha256.Size]byte
			binary.LittleEndian.PutUint64(data[:8], uint64(block.id))
			binary.LittleEndian.PutUint64(data[8:16], block.revision)
			if block.mapping != nil {
				digest := block.mapping.fingerprint()
				copy(data[16:], digest[:])
			}
			prefixes[i+1] = prefixes[i].xor(sha256.Sum256(data[:]))
		}
		index.prefixes = prefixes
	})
	return index.prefixes[first+1].xor(index.prefixes[last])
}

type transcriptLayoutKey struct {
	owner    *byte
	revision uint64
	width    int
}

// Only a committed placement at the same width can lend its measured body and
// text mapping. Its absolute top belongs to the new frame.
func (l TranscriptLayout) measure(item *TranscriptItem, width int) (placed, bool) {
	change := item.content()
	revision := uint64(change.BodyRevision)
	if l.Width() == width {
		if previous, ok := l.placed(item.id); ok && previous.revision == revision {
			return previous, true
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
	return placed{id: item.id, revision: revision, block: body, height: height}, false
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

func (l TranscriptLayout) visible(from, rows int) (first, last int) {
	from, rows, ok := l.window(from, rows)
	if !ok {
		return len(l.blocks), len(l.blocks)
	}
	return rowIndices(l.blocks, from, from+rows)
}

func rowIndices(blocks []placed, from, to int) (first, last int) {
	first = sort.Search(len(blocks), func(i int) bool { return blocks[i].top+blocks[i].height > from })
	last = first + sort.Search(len(blocks)-first, func(i int) bool { return blocks[first+i].top >= to })
	return first, last
}

// At resolves a row to its content identity and local row offset, skipping empty placements.
func (l TranscriptLayout) At(row int) (BlockID, int, bool) {
	first, last := l.visible(row, 1)
	if first == last {
		return 0, 0, false
	}
	b := l.blocks[first]
	return b.id, row - b.top, true
}

// Draw clips the committed rows to view without reflowing their bodies.
func (l TranscriptLayout) Draw(view grid.View, from int) {
	visible := view.Visible()
	if visible.Empty() {
		return
	}
	first, last := l.visible(layout.Translate(from, visible.Min.Y), visible.Dy())
	for _, b := range l.blocks[first:last] {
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
	for _, b := range l.blocks[first:last] {
		if b.mapping == nil {
			continue
		}
		source := min(max(from-b.top, 0), len(b.mapping.rows))
		destination := max(b.top-from, 0)
		n := min(len(out)-destination, len(b.mapping.rows)-source)
		for i, row := range b.mapping.rows[source : source+n] {
			out[destination+i] = row.Clone()
		}
	}
	return out
}

// Visible returns the half-open identity span touched by a row window.
func (l TranscriptLayout) Visible(from, rows int) (BlockID, BlockID) {
	a, b := l.visible(from, rows)
	first := l.first + BlockID(len(l.blocks))
	if a < len(l.blocks) {
		first = l.blocks[a].id
	}
	last := first
	if b > a {
		last = l.blocks[b-1].id + 1
	}
	return first, last
}
