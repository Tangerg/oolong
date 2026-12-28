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

// transcriptTextMap links the displayed rows of a block with its text, which exists only as
// these rows.
type transcriptTextMap struct {
	rows   persistent.Sequence[transcriptRow]
	once   sync.Once
	digest uint64
}

// transcriptRow has a position that depends only on the rows above it, so that a revision
// can share the rows before its first change.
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

// mapText shares the rows that a block has in common with its committed version at the same
// width.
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
			// A block starts a line of its own, even if its first row continues a
			// paragraph.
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

// fragments yields the text from row first on, each part with its position. A separator has
// the position where the row above it ends: the gap of a wrapped row counts as bytes of the
// line, and a line break is the end of its line.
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

// line joins the rows of one line of text. Rows and gaps are segmented separately, as they
// were drawn.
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

// projectionSeed may be random, because the digests never leave the process.
var projectionSeed = maphash.MakeSeed()

// fingerprint identifies the text together with its cluster boundaries. The text determines
// these itself, except where an explicit break cuts a cluster, so only such cuts are added.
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

// rowAt returns the last row that starts at or before p, or -1.
func (m *transcriptTextMap) rowAt(p text.Position) int {
	return sort.Search(m.rows.Len(), func(i int) bool { return m.rows.At(i).start().Compare(p) > 0 }) - 1
}

// normalize looks up the row first, because rows and gaps are segmented separately. That
// also avoids reading a long paragraph from its start.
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
		// The row is a single string without hidden bytes, so it can be segmented directly.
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
		// A forward caret belongs to the last row that shares this boundary.
		return i+1 == m.rows.Len() || m.rows.At(i+1).start().Compare(end) != 0
	})
	row := m.rows.At(i)
	if position.Byte < row.byteStart && position.Affinity == text.Backward {
		// In the gap of a soft wrap, a backward caret belongs to the row above.
		i--
		row = m.rows.At(i)
	}
	column := row.Content.ColumnOf(position.Byte - row.byteStart)
	return image.Pt(layout.Translate(row.Offset, column), i)
}

func (p placed) appendRects(out []image.Rectangle, selected text.Range, from, to int) []image.Rectangle {
	m := p.mapping
	first := max(from, p.top) - p.top
	last := min(to-p.top, m.rows.Len())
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
			out = append(out, image.Rect(left, p.top+i, right, p.top+i+1))
		}
	}
	return out
}

// Text returns the text of all blocks, as copying a selection of everything does.
func (l TranscriptLayout) Text() string { return joinPieces(l.pieces(TextRange{})) }

// BlockText returns the text of one block, as copying all of it does, or false if the block
// is not part of this layout.
func (l TranscriptLayout) BlockText(id BlockID) (string, bool) {
	block, ok := l.placed(id)
	if !ok || block.mapping == nil {
		return "", ok
	}
	return joinPieces(block.mapping.pieces(text.Range{End: block.mapping.end()})), true
}

// pieces yields the text of a range, or of all blocks for the zero range. An empty block
// adds a line, and one without a text projection adds nothing.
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

// sameText compares without joining the pieces.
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
	// IDs are consecutive, because blocks are only removed from the front.
	if id < l.first || id-l.first >= BlockID(l.blocks.Len()) { //nolint:gosec // G115: a length is never negative.
		return placed{}, false
	}
	return l.blocks.At(int(id - l.first)), true //nolint:gosec // G115: bounded by the number of placed blocks.
}

func (l TranscriptLayout) point(id BlockID, block placed, position text.Position) TextPoint {
	return TextPoint{Content: id, transcript: l.key.transcript, Revision: block.revision, Position: position, projection: block.mapping.fingerprint()}
}

func (l TranscriptLayout) resolve(point TextPoint) (placed, bool) {
	block, ok := l.placed(point.Content)
	if !ok || block.mapping == nil {
		return block, false
	}
	current := l.key.transcript == point.transcript && block.revision == point.Revision
	return block, current && block.mapping.fingerprint() == point.projection
}

// Hit returns the range of the cluster at a cell, or false beside the text.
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

// Caret returns the cell of a place in the text, or false if the text has changed since. It
// panics for an unknown affinity.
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

// Layout returns the layout of the last complete frame.
func (t *Transcript) Layout() TranscriptLayout { return t.geometry.Value() }

// SelectWord selects the word at a cell and reports whether there is one.
func (s *Selection) SelectWord(l TranscriptLayout, point Point) bool {
	selected, ok := l.wordAt(point)
	if ok {
		s.Set(l, selected)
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

// SelectLine selects the displayed row at a cell and reports whether it has text.
func (s *Selection) SelectLine(l TranscriptLayout, point Point) bool {
	selected, ok := l.lineAt(point)
	if ok {
		s.Set(l, selected)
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

// ReadingAnchor is a reading position in terms of the text instead of rows. ViewportOffset
// is the number of rows above Point that a pinned header covers.
type ReadingAnchor struct {
	Point          TextPoint
	ViewportOffset int
	FollowingEnd   bool
}

// ReadingAnchor returns the current reading position, for [Transcript.RestoreReading]. It
// returns false if there is no text at the top of the view.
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

// readingRow returns the block and its row at the top of the body, and how many rows the
// pinned header covers above it.
func (t *Transcript) readingRow(at scrollGeometry) (id BlockID, row, covered int, ok bool) {
	content := t.retained()
	window := t.viewport(content, at.offset, at.window)
	id, row, ok = content.At(window.bodyFrom())
	return id, row, window.pinned.Rows, ok
}

// shows reports whether the block is still there with this revision of its text.
func (t *Transcript) shows(id BlockID, revision uint64) bool {
	item := t.Item(id)
	return item != nil && uint64(item.observed) == revision
}

// rowOf accepts a point of another revision. A block that is not part of l counts as the
// start.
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

// rowFrom returns the row of l that continues a row of a block in an earlier layout. At the
// same width that is the same row, even if the block has grown. Another width wraps the
// text differently, so its position in the text decides.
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
