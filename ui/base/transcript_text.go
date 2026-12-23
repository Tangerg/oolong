package base

import (
	"hash/maphash"
	"image"
	"iter"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/persistent"
	"github.com/Tangerg/oolong/ui/core/text"
)

// transcriptTextMap places a block's displayed rows in its logical text. The rows
// are the only copy: copying, searching and fingerprints read them in order.
// Renderer-supplied Joined/Gap own whitespace semantics; core/text owns every
// grapheme boundary and column conversion.
type transcriptTextMap struct {
	rows   persistent.Sequence[transcriptRow]
	once   sync.Once
	digest uint64
}

// A row's position depends only on the rows above it, so a revision
// can share every row before the first one it changed.
type transcriptRow struct {
	text.Row
	line, byteStart int
}

func (r transcriptRow) start() text.Position {
	return text.Position{Line: r.line, Byte: r.byteStart}
}

func (r transcriptRow) end() text.Position {
	return text.Position{Line: r.line, Byte: r.byteStart + r.Content.ByteLen(), Affinity: text.Backward}
}

// mapText projects a newly measured block. Only a revision of the committed
// block at the same width can have rows in common with it.
func (l TranscriptLayout) mapText(id BlockID, block placed, width int) *transcriptTextMap {
	projector, ok := block.block.(text.Projector)
	if !ok || block.height == 0 {
		return nil
	}
	current, ok := projector.(text.SequenceProjector)
	if !ok {
		rows := projector.Rows(width)
		return newTranscriptTextMap(persistent.Sequence[transcriptRow]{}, 0, slices.Values(rows[:min(len(rows), block.height)]))
	}
	rows := current.RowSequence(width)
	count := min(rows.Len(), block.height)
	var prior persistent.Sequence[transcriptRow]
	shared := 0
	if old, found := l.placed(id); found && old.mapping != nil && l.Width() == width {
		if earlier, ok := old.block.(text.SequenceProjector); ok {
			prior = old.mapping.rows
			shared = min(text.SharedRows(rows, earlier.RowSequence(width)), prior.Len(), count)
			if shared == count && count == prior.Len() {
				return old.mapping
			}
		}
	}
	return newTranscriptTextMap(prior, shared, func(yield func(text.Row) bool) {
		for i, row := range rows.From(shared) {
			if i == count || !yield(row) {
				return
			}
		}
	})
}

func newTranscriptTextMap(prior persistent.Sequence[transcriptRow], kept int, tail iter.Seq[text.Row]) *transcriptTextMap {
	rows := prior.Keep(kept)
	var above transcriptRow
	if kept > 0 {
		above = prior.At(kept - 1)
	}
	for row := range tail {
		next := transcriptRow{Row: row.Display()}
		switch {
		case rows.Len() == 0:
			// A block starts its own line even in the middle of a paragraph.
			next.Joined, next.Gap = false, ""
		case next.Joined:
			next.line, next.byteStart = above.line, above.end().Byte+len(next.Gap)
		default:
			next.line = above.line + 1
		}
		rows.Append(next)
		above = next
	}
	if rows.Len() == 0 {
		return nil
	}
	return &transcriptTextMap{rows: rows.Sequence()}
}

// fragments yields the logical text from a row on, each part with its position.
// A separator starts where the row above it ends: the gap a wrapped row consumed
// takes up bytes of the line, and a line break is the end of its line.
func (m *transcriptTextMap) fragments(first int) iter.Seq2[text.Position, string] {
	return func(yield func(text.Position, string) bool) {
		var at text.Position
		for i, row := range m.rows.From(first) {
			if i > first && !yield(at, row.Separator()) {
				return
			}
			at = row.start()
			for _, span := range row.Content {
				if !yield(at, span.Text) {
					return
				}
				at.Byte += len(span.Text)
			}
		}
	}
}

// pieces yields the logical text of an ordered range in reading order.
func (m *transcriptTextMap) pieces(selected text.Range) iter.Seq[string] {
	return func(yield func(string) bool) {
		for at, part := range m.fragments(m.rowAt(selected.Start)) {
			if at.Compare(selected.End) >= 0 {
				return
			}
			from, to := 0, len(part)
			if at.Line == selected.Start.Line {
				from = min(max(selected.Start.Byte-at.Byte, 0), to)
			}
			if at.Line == selected.End.Line {
				to = min(selected.End.Byte-at.Byte, to)
			}
			if !yield(part[from:to]) {
				return
			}
		}
	}
}

// line joins the rows of one logical line. Each row and each gap stays a
// separate grapheme run, as it was drawn.
func (m *transcriptTextMap) line(number int) text.Line {
	var line text.Line
	for _, row := range m.rows.From(m.rowAt(text.Position{Line: number - 1, Byte: math.MaxInt}) + 1) {
		if row.line != number {
			break
		}
		if row.Joined && row.Gap != "" {
			line = append(line, text.Span{Text: row.Gap, BreakBefore: true})
		}
		for i, span := range row.Content {
			span.BreakBefore = span.BreakBefore || i == 0 && row.Joined
			line = append(line, span)
		}
	}
	return line
}

// Process-local identities never leave memory, so a seeded hash is enough.
var projectionSeed = maphash.MakeSeed()

// Only positions that can outlive a layout need a compatibility check.
//
// The displayed bytes already determine all natural grapheme boundaries.
// Only an explicit break cutting through a cluster adds information. Record
// those cuts, ignoring style changes and redundant breaks from wrapping.
func (m *transcriptTextMap) fingerprint() uint64 {
	m.once.Do(func() {
		body := joinPieces(m.pieces(text.Range{End: m.end()}))
		var h maphash.Hash
		h.SetSeed(projectionSeed)
		maphash.WriteComparable(&h, body)
		start, at := 0, 0
		cut := func() {
			if !text.IsClusterBoundary(body[start:], at-start) {
				maphash.WriteComparable(&h, at)
			}
			start = at
		}
		for i, row := range m.rows.From(0) {
			switch {
			case row.Joined:
				cut()
				at += len(row.Gap)
				cut()
			case i > 0:
				at++
				start = at
			}
			for _, span := range row.Content {
				if span.BreakBefore {
					cut()
				}
				at += len(span.Text)
			}
		}
		m.digest = h.Sum64()
	})
	return m.digest
}

func joinPieces(pieces iter.Seq[string]) string {
	size := 0
	for piece := range pieces {
		size += len(piece)
	}
	var out strings.Builder
	out.Grow(size)
	for piece := range pieces {
		out.WriteString(piece)
	}
	return out.String()
}

func (m *transcriptTextMap) end() text.Position { return m.rows.At(m.rows.Len() - 1).end() }

// rowAt is the last row starting at or before p, or -1 above the first row.
func (m *transcriptTextMap) rowAt(p text.Position) int {
	return sort.Search(m.rows.Len(), func(i int) bool { return m.rows.At(i).start().Compare(p) > 0 }) - 1
}

// Display rows and consumed gaps are separate grapheme runs. Locate the
// containing run before segmenting so a caret near the end of a long wrapped
// paragraph need not traverse all preceding text.
func (m *transcriptTextMap) normalize(p text.Position) text.Position {
	if p.Line < 0 {
		return text.Position{}
	}
	p.Byte = max(0, p.Byte)
	i := m.rowAt(p)
	row := m.rows.At(i)
	start, end := row.start(), row.end().Byte
	switch {
	case p.Line != start.Line:
		p.Line, p.Byte = start.Line, end
	case p.Byte <= end && len(row.Content) == 1:
		// Display already removed hidden bytes. With no span break a
		// single string has exactly the same boundaries as this row.
		p.Byte = start.Byte + text.NormalizeOffset(row.Content[0].Text, p.Byte-start.Byte, p.Affinity)
	case p.Byte <= end:
		p.Byte = start.Byte + row.Content.NormalizeOffset(p.Byte-start.Byte, p.Affinity)
	case i+1 < m.rows.Len() && m.rows.At(i+1).line == p.Line:
		p.Byte = end + text.NormalizeOffset(m.rows.At(i+1).Gap, p.Byte-end, p.Affinity)
	default:
		p.Byte = end
	}
	return p
}

func (m *transcriptTextMap) hit(row, col int, nearest bool) (text.Range, bool) {
	if m == nil || row < 0 || row >= m.rows.Len() {
		return text.Range{}, false
	}
	r := m.rows.At(row)
	col = layout.Relative(col, r.Offset)
	if !nearest && (col < 0 || col >= r.Content.Width()) {
		return text.Range{}, false
	}
	at := r.Content.OffsetAt(col)
	start := r.start()
	end := start
	start.Byte += at
	if len(r.Content) == 1 {
		// Display filtering is complete and no span boundary can split a cluster.
		end.Byte += text.NextCluster(r.Content[0].Text, at)
	} else {
		end.Byte += r.Content.NextCluster(at)
	}
	end.Affinity = text.Backward
	return text.Range{Start: start, End: end}, true
}

func (m *transcriptTextMap) caret(position text.Position) image.Point {
	position = m.normalize(position)
	i := sort.Search(m.rows.Len(), func(i int) bool {
		end := m.rows.At(i).end()
		if end.Line != position.Line {
			return end.Line > position.Line
		}
		if end.Byte != position.Byte || position.Affinity == text.Backward {
			return end.Byte >= position.Byte
		}
		// A forward caret belongs to the last row sharing this boundary.
		return i+1 == m.rows.Len() || m.rows.At(i+1).start().Compare(end) != 0
	})
	row := m.rows.At(i)
	if position.Byte < row.byteStart && position.Affinity == text.Backward {
		// Whitespace consumed by reflow has two visible neighbors.
		i--
		row = m.rows.At(i)
	}
	column := row.Content.ColumnOf(position.Byte - row.byteStart)
	return image.Pt(layout.Translate(row.Offset, column), i)
}

func (b placed) appendRects(out []image.Rectangle, selected text.Range, from, to int) []image.Rectangle {
	m := b.mapping
	first := max(from, b.top) - b.top
	last := min(to-b.top, m.rows.Len())
	for i := first; i < last; i++ {
		row := m.rows.At(i)
		start := row.start()
		if start.Line < selected.Start.Line || start.Line > selected.End.Line {
			continue
		}
		from, to := 0, row.Content.ByteLen()
		if start.Line == selected.Start.Line {
			from = max(from, selected.Start.Byte-start.Byte)
		}
		if start.Line == selected.End.Line {
			to = min(to, selected.End.Byte-start.Byte)
		}
		if to <= from {
			continue
		}
		left := layout.Translate(row.Offset, row.Content.ColumnOf(from))
		right := layout.Translate(row.Offset, row.Content.ColumnOf(to))
		if left < right {
			out = append(out, image.Rect(left, b.top+i, right, b.top+i+1))
		}
	}
	return out
}

// Text is the logical text of every block, joined as a selection over all of them
// copies it, so copying with nothing selected copies what selecting all would.
func (l TranscriptLayout) Text() string { return joinPieces(l.pieces(TextRange{})) }

// BlockText is the logical text of one item, as a selection over all of it copies
// it, and whether this layout holds the item. Content that projects no text reads
// as empty. It is what copying the current item takes.
func (l TranscriptLayout) BlockText(id BlockID) (string, bool) {
	block, ok := l.placed(id)
	if !ok || block.mapping == nil {
		return "", ok
	}
	return joinPieces(block.mapping.pieces(text.Range{End: block.mapping.end()})), true
}

// pieces yields the text of an ordered selection, or of every block for a zero
// range. Empty text blocks contribute a line. Drawables without a text projection
// contribute neither text nor separators, regardless of their height.
func (l TranscriptLayout) pieces(selected TextRange) iter.Seq[string] {
	return func(yield func(string) bool) {
		separator := ""
		for id, block := range l.from(max(selected.Start.Content, l.first)) {
			if selected.End.Content != 0 && id > selected.End.Content {
				return
			}
			if block.mapping == nil {
				continue
			}
			if separator != "" && !yield(separator) {
				return
			}
			separator = "\n"
			for piece := range block.mapping.pieces(selected.in(id, block.mapping)) {
				if !yield(piece) {
					return
				}
			}
		}
	}
}

// Compare the actual copy text without allocating a contiguous string.
func (l TranscriptLayout) sameText(body string) bool {
	for piece := range l.pieces(TextRange{}) {
		var ok bool
		if body, ok = strings.CutPrefix(body, piece); !ok {
			return false
		}
	}
	return body == ""
}

func (r TextRange) in(id BlockID, mapping *transcriptTextMap) text.Range {
	span := text.Range{End: mapping.end()}
	if r.Start.Content == id {
		span.Start = r.Start.Position
	}
	if r.End.Content == id {
		span.End = r.End.Position
	}
	return span
}

func (l TranscriptLayout) placed(id BlockID) (placed, bool) {
	// IDs are allocated consecutively and retirement removes only a prefix.
	if id < l.first || id-l.first >= BlockID(l.blocks.Len()) { //nolint:gosec // G115: a length is never negative.
		return placed{}, false
	}
	return l.blocks.At(int(id - l.first)), true //nolint:gosec // G115: bounded by the number of placed blocks.
}

func (l TranscriptLayout) point(id BlockID, block placed, position text.Position) TextPoint {
	return TextPoint{Content: id, identity: l.key.owner, Revision: block.revision, Position: position, projection: block.mapping.fingerprint()}
}

func (l TranscriptLayout) resolve(point TextPoint) (placed, bool) {
	block, ok := l.placed(point.Content)
	return block, ok && block.mapping != nil && l.key.owner == point.identity && block.revision == point.Revision && block.mapping.fingerprint() == point.projection
}

// Hit maps a visible cell to a half-open logical range in its content revision.
func (l TranscriptLayout) Hit(point Point) (TextRange, bool) { return l.hit(point, false) }

func (l TranscriptLayout) hit(point Point, nearest bool) (TextRange, bool) {
	id, row, ok := l.At(point.Row)
	if !ok {
		return TextRange{}, false
	}
	block, _ := l.placed(id)
	span, ok := block.mapping.hit(row, point.Col, nearest)
	if !ok {
		return TextRange{}, false
	}
	return TextRange{Start: l.point(id, block, span.Start), End: l.point(id, block, span.End)}, true
}

// Caret maps a valid logical endpoint into this layout, refusing a changed text projection.
// An unknown affinity panics even when the endpoint's projection is stale.
func (l TranscriptLayout) Caret(point TextPoint) (Point, bool) {
	if err := point.Position.Affinity.Validate(); err != nil {
		panic(err)
	}
	block, valid := l.resolve(point)
	if !valid {
		return Point{}, false
	}
	at := block.mapping.caret(point.Position)
	return Point{Row: block.top + at.Y, Col: at.X}, true
}

// Layout returns the last committed immutable geometry and logical-text mapping.
func (t *Transcript) Layout() TranscriptLayout { return t.geometry.Value() }

// SelectWord selects the logical word at a projected cell using the shared text layout.
func (s *Selection) SelectWord(layout TranscriptLayout, point Point) bool {
	selected, ok := layout.wordAt(point)
	if ok {
		s.Set(layout, selected)
	}
	return ok
}

func (l TranscriptLayout) wordAt(point Point) (TextRange, bool) {
	selected, ok := l.Hit(point)
	if !ok {
		return TextRange{}, false
	}
	block, _ := l.placed(selected.Start.Content)
	line := block.mapping.line(selected.Start.Position.Line)
	start, end, ok := line.WordAt(selected.Start.Position.Byte)
	if !ok {
		return TextRange{}, false
	}
	selected.Start.Position.Byte, selected.End.Position.Byte = start, end
	return selected, true
}

// SelectLine selects the displayed row as logical endpoints, preserving the source revision.
func (s *Selection) SelectLine(layout TranscriptLayout, point Point) bool {
	selected, ok := layout.lineAt(point)
	if ok {
		s.Set(layout, selected)
	}
	return ok
}

func (l TranscriptLayout) lineAt(point Point) (TextRange, bool) {
	id, row, ok := l.At(point.Row)
	if !ok {
		return TextRange{}, false
	}
	block, _ := l.placed(id)
	if block.mapping == nil || row >= block.mapping.rows.Len() {
		return TextRange{}, false
	}
	shown := block.mapping.rows.At(row)
	start, end := shown.start(), shown.end()
	if start.Compare(end) == 0 {
		return TextRange{}, false
	}
	return TextRange{Start: l.point(id, block, start), End: l.point(id, block, end)}, true
}

// ReadingAnchor is a projection of reading intent into content coordinates, not another scroll owner.
type ReadingAnchor struct {
	Point          TextPoint
	ViewportOffset int
	FollowingEnd   bool
}

// ReadingAnchor is a projection of the scroll owner's current reading intent.
// Before the first restored frame, it carries the target block and logical
// position for another restore, without claiming a committed cell mapping.
// It can be retained by a caller but cannot move the live viewport on its own.
func (t *Transcript) ReadingAnchor() (ReadingAnchor, bool) {
	if t.scroll.FollowingEnd() {
		return ReadingAnchor{FollowingEnd: true}, true
	}
	if anchor, ok := t.scroll.standing().target.(ReadingAnchor); ok {
		return anchor, t.Item(anchor.Point.Content) != nil
	}
	id, row, covered, ok := t.readingRow(t.scroll.resolved())
	if !ok {
		return ReadingAnchor{}, false
	}
	current := t.geometry.Value()
	block, _ := current.placed(id)
	if block.mapping == nil || row >= block.mapping.rows.Len() {
		return ReadingAnchor{}, false
	}
	return ReadingAnchor{Point: current.point(id, block, block.mapping.rows.At(row).start()), ViewportOffset: covered}, true
}

// readingRow is the block row at the top of the body at a position in the committed
// layout, and how many rows a sticky header covers above it.
func (t *Transcript) readingRow(at scrollGeometry) (id BlockID, row, covered int, ok bool) {
	content := t.retained()
	window := t.viewport(content, at.offset, at.window)
	id, row, ok = content.At(window.bodyFrom())
	return id, row, window.pinned.Rows, ok
}

// currentText reports whether point names text its item still shows.
func (t *Transcript) currentText(point TextPoint) bool {
	item := t.Item(point.Content)
	return item != nil && uint64(item.observed) == point.Revision
}

// rowOf is where a point falls without requiring its projection to be unchanged. A
// block this layout does not hold reads as the start.
func (l TranscriptLayout) rowOf(point TextPoint) int {
	block, ok := l.placed(point.Content)
	if !ok {
		return l.StartRow()
	}
	if block.mapping == nil {
		return block.top
	}
	return block.top + block.mapping.caret(point.Position).Y
}

// rowFrom finds the row of l that continues a block row of an earlier layout.
// At one width that is the same row, even while the block itself grows. Another
// width can move the text, so its logical position decides.
func (l TranscriptLayout) rowFrom(earlier TranscriptLayout, id BlockID, row int) (int, bool) {
	now, ok := l.placed(id)
	if !ok {
		return 0, false
	}
	old, _ := earlier.placed(id)
	if l.Width() != earlier.Width() && now.mapping != nil && old.mapping != nil && row < old.mapping.rows.Len() {
		row = now.mapping.caret(old.mapping.rows.At(row).start()).Y
	}
	return now.top + min(row, max(now.height-1, 0)), true
}
