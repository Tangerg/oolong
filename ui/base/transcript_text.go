package base

import (
	"crypto/sha256"
	"encoding/binary"
	"image"
	"iter"
	"sort"
	"strings"
	"sync"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// transcriptTextMap projects a renderer's meaningful rows. Renderer-supplied
// Joined/Gap own whitespace semantics; core/text owns every grapheme boundary
// and column conversion. Fingerprints refuse incompatible width projections.
type transcriptTextMap struct {
	rows       []*transcriptRow
	lines      []text.Line
	bodyOnce   sync.Once
	body       string
	digestOnce sync.Once
	digest     projectionDigest
}

// A row and its logical start are immutable together. A revision copies
// only the index of shared rows, without retaining an earlier layout.
type transcriptRow struct {
	text.Row
	line, byteStart int
}

func (r *transcriptRow) start() text.Position {
	return text.Position{Line: r.line, Byte: r.byteStart}
}

func (l TranscriptLayout) projectRows(id BlockID, width int, projector text.Projector) (*transcriptTextMap, int, []text.Row) {
	current, ok := projector.(text.IncrementalProjector)
	if ok && l.Width() == width {
		if old, found := l.placed(id); found && old.mapping != nil {
			earlier, _ := old.block.(text.Projector)
			kept, tail := current.RowsSince(width, earlier)
			return old.mapping, kept, tail
		}
	}
	return nil, 0, projector.Rows(width)
}

// A shared row can belong to a different logical line in each revision.
// Rebuild the entire line if either suffix continues it, even on deletion.
func (m *transcriptTextMap) retain(prior *transcriptTextMap, kept int, tail []text.Row) int {
	oldWrap := kept < len(prior.rows) && prior.rows[kept].Joined
	newWrap := len(tail) > 0 && tail[0].Joined
	if oldWrap || newWrap {
		kept--
		for kept > 0 && prior.rows[kept].Joined {
			kept--
		}
	}
	if kept == 0 {
		return 0
	}
	copy(m.rows, prior.rows[:kept])
	count := prior.rows[kept-1].line + 1
	m.lines = prior.lines[:count:count]
	return kept
}

func newTranscriptTextMap(prior *transcriptTextMap, kept int, tail []text.Row) *transcriptTextMap {
	n := kept + len(tail)
	if n == 0 {
		return nil
	}
	if len(tail) == 0 && kept == len(prior.rows) {
		return prior
	}
	m := &transcriptTextMap{rows: make([]*transcriptRow, n)}
	first := 0
	// Rows packed together keep each other alive. Repack on shrink
	// so a short revision cannot hold the discarded suffix.
	if kept > 0 && n >= len(prior.rows) {
		first = m.retain(prior, kept, tail)
	}
	m.admit(first, prior, kept, tail)
	return m
}

// Both views slice the same owned spans. Their strings come from the
// logical text, never from a potentially much larger producer allocation.
func (m *transcriptTextMap) admit(first int, prior *transcriptTextMap, kept int, tail []text.Row) {
	fresh := make([]transcriptRow, len(m.rows)-first)
	var lines, spans, size, links int
	for i := range fresh {
		var row text.Row
		at := first + i
		if at < kept {
			row = prior.rows[at].Row
		} else {
			row = tail[at-kept].Display()
		}
		// A block or a suffix cut at a logical boundary starts its own line.
		if i == 0 || !row.Joined {
			row.Joined, row.Gap = false, ""
			lines++
		}
		fresh[i].Row = row
		m.rows[at] = &fresh[i]
		if row.Gap != "" {
			spans++
		}
		spans += len(row.Content)
		size += len(row.Gap)
		for _, span := range row.Content {
			size += len(span.Text)
			links += len(span.Link)
		}
	}
	prefix := m.lines
	m.lines = make([]text.Line, len(prefix), len(prefix)+lines)
	copy(m.lines, prefix)
	m.packRows(fresh, make(text.Line, 0, spans), size+lines-1, links)
}

func (m *transcriptTextMap) packRows(fresh []transcriptRow, storage text.Line, size, links int) {
	var body, targets strings.Builder
	body.Grow(size)
	targets.Grow(links)
	var start, offset int
	for i := range fresh {
		row := &fresh[i]
		if !row.Joined {
			if i > 0 {
				body.WriteByte('\n')
			}
			start, offset = len(storage), body.Len()
			m.lines = append(m.lines, nil)
		} else if row.Gap != "" {
			row.Gap = writePart(&body, row.Gap)
			storage = append(storage, text.Span{Text: row.Gap, BreakBefore: true})
		}
		line := len(m.lines) - 1
		row.line, row.byteStart = line, body.Len()-offset
		first := len(storage)
		for j, span := range row.Content {
			span.Text = writePart(&body, span.Text)
			span.Link = writePart(&targets, span.Link)
			span.BreakBefore = span.BreakBefore || j == 0 && row.Joined
			storage = append(storage, span)
		}
		row.Content = storage[first:len(storage):len(storage)]
		m.lines[line] = storage[start:len(storage):len(storage)]
	}
	if len(fresh) == len(m.rows) {
		m.body = body.String()
	}
}

func writePart(out *strings.Builder, part string) string {
	if part == "" {
		return ""
	}
	start := out.Len()
	out.WriteString(part)
	return out.String()[start:]
}

// A full rebuild already packed the text. A shared prefix is materialized
// only when a reader needs contiguous bytes for this revision.
func (m *transcriptTextMap) text() string {
	m.bodyOnce.Do(func() {
		if m.body != "" {
			return
		}
		size := len(m.lines) - 1
		for _, line := range m.lines {
			size += line.ByteLen()
		}
		var out strings.Builder
		out.Grow(size)
		text.Range{End: m.end()}.AppendText(&out, m.lines)
		m.body = out.String()
	})
	return m.body
}

// Only positions that can outlive a layout need a compatibility check.
func (m *transcriptTextMap) fingerprint() projectionDigest {
	m.digestOnce.Do(func() { m.digest = textFingerprint(m.text(), m.lines) })
	return m.digest
}

// The displayed bytes already determine all natural grapheme boundaries.
// Only an explicit break cutting through a cluster adds information. Record
// those cuts, ignoring style changes and redundant breaks from wrapping.
// Display removes NUL, so it unambiguously separates the text from offsets.
func textFingerprint(body string, lines []text.Line) projectionDigest {
	h := sha256.New()
	h.Write([]byte(body))
	cuts := []byte{0}
	at := 0
	for _, line := range lines {
		start := at
		for _, span := range line {
			if span.BreakBefore {
				if !text.IsClusterBoundary(body[start:], at-start) {
					cuts = binary.AppendUvarint(cuts, uint64(at))
				}
				start = at
			}
			at += len(span.Text)
		}
		at++
	}
	h.Write(cuts)
	var digest projectionDigest
	h.Sum(digest[:0])
	return digest
}

func (m *transcriptTextMap) end() text.Position {
	i := len(m.rows) - 1
	end := m.rows[i].start()
	end.Byte += m.rows[i].Content.ByteLen()
	end.Affinity = text.Backward
	return end
}

// Display rows and consumed gaps are separate grapheme runs. Locate the
// containing run before segmenting so a caret near the end of a long wrapped
// paragraph need not traverse all preceding text.
func (m *transcriptTextMap) normalize(p text.Position) text.Position {
	if p.Line < 0 {
		return text.Position{}
	}
	p.Byte = max(0, p.Byte)
	i := sort.Search(len(m.rows), func(i int) bool { return m.rows[i].start().Compare(p) > 0 }) - 1
	row := m.rows[i]
	start := row.start()
	end := start.Byte + row.Content.ByteLen()
	switch {
	case p.Line != start.Line:
		p.Line, p.Byte = start.Line, end
	case p.Byte <= end && len(row.Content) == 1:
		// Display already removed hidden bytes. With no span break a
		// single string has exactly the same boundaries as this row.
		p.Byte = start.Byte + text.NormalizeOffset(row.Content[0].Text, p.Byte-start.Byte, p.Affinity)
	case p.Byte <= end:
		p.Byte = start.Byte + row.Content.NormalizeOffset(p.Byte-start.Byte, p.Affinity)
	case i+1 < len(m.rows) && m.rows[i+1].line == p.Line:
		p.Byte = end + text.NormalizeOffset(m.rows[i+1].Gap, p.Byte-end, p.Affinity)
	default:
		p.Byte = end
	}
	return p
}

func (m *transcriptTextMap) hit(row, col int, nearest bool) (text.Range, bool) {
	if m == nil || row < 0 || row >= len(m.rows) {
		return text.Range{}, false
	}
	r := m.rows[row]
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
	i := sort.Search(len(m.rows), func(i int) bool {
		start := m.rows[i].start()
		if start.Line != position.Line {
			return start.Line > position.Line
		}
		end := start.Byte + m.rows[i].Content.ByteLen()
		if end != position.Byte || position.Affinity == text.Backward {
			return end >= position.Byte
		}
		// A forward caret belongs to the last row sharing this boundary.
		return i+1 == len(m.rows) || m.rows[i+1].line != start.Line || m.rows[i+1].byteStart != end
	})
	if position.Byte < m.rows[i].byteStart && position.Affinity == text.Backward {
		// Whitespace consumed by reflow has two visible neighbors.
		i--
	}
	row := m.rows[i]
	column := row.Content.ColumnOf(position.Byte - row.byteStart)
	return image.Pt(layout.Translate(row.Offset, column), i)
}

func (b placed) appendRects(out []image.Rectangle, selected text.Range, from, to int) []image.Rectangle {
	m := b.mapping
	first := max(from, b.top) - b.top
	last := min(to-b.top, len(m.rows))
	for i := first; i < last; i++ {
		row := m.rows[i]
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
func (l TranscriptLayout) Text() string {
	if len(l.blocks) == 1 && l.blocks[0].mapping != nil {
		return l.blocks[0].mapping.text()
	}
	return logicalText(l.blocks, TextRange{})
}

// BlockText is the logical text of one item, as a selection over all of it copies
// it, and whether this layout holds the item. Content that projects no text reads
// as empty. It is what copying the current item takes.
func (l TranscriptLayout) BlockText(id BlockID) (string, bool) {
	block, ok := l.placed(id)
	if !ok || block.mapping == nil {
		return "", ok
	}
	return block.mapping.text(), true
}

// Empty text blocks contribute a line. Drawables without a text projection
// contribute neither text nor separators, regardless of their height.
func textBlocks(blocks []placed) iter.Seq2[string, placed] {
	return func(yield func(string, placed) bool) {
		separator := ""
		for _, block := range blocks {
			if block.mapping == nil {
				continue
			}
			if !yield(separator, block) {
				return
			}
			separator = "\n"
		}
	}
}

// Compare the actual copy text before allocating a new contiguous string.
func (l TranscriptLayout) sameText(body string) bool {
	for separator, block := range textBlocks(l.blocks) {
		var ok bool
		if body, ok = strings.CutPrefix(body, separator); !ok {
			return false
		}
		if body, ok = strings.CutPrefix(body, block.mapping.text()); !ok {
			return false
		}
	}
	return body == ""
}

func logicalText(blocks []placed, selected TextRange) string {
	var out strings.Builder
	if selected == (TextRange{}) {
		size := 0
		for separator, block := range textBlocks(blocks) {
			size += len(separator) + len(block.mapping.text())
		}
		out.Grow(size)
	}
	for separator, block := range textBlocks(blocks) {
		out.WriteString(separator)
		if block.id == selected.Start.Content || block.id == selected.End.Content {
			selected.in(block).AppendText(&out, block.mapping.lines)
		} else {
			out.WriteString(block.mapping.text())
		}
	}
	return out.String()
}

func (r TextRange) in(b placed) text.Range {
	var span text.Range
	if r.Start.Content == b.id {
		span.Start = r.Start.Position
	}
	if r.End.Content == b.id {
		span.End = r.End.Position
	} else {
		span.End = b.mapping.end()
	}
	return span
}

func (l TranscriptLayout) placed(id BlockID) (placed, bool) {
	// IDs are allocated consecutively and retirement removes only a prefix.
	if id < l.first || id-l.first >= BlockID(len(l.blocks)) {
		return placed{}, false
	}
	return l.blocks[id-l.first], true
}

func (l TranscriptLayout) point(block placed, position text.Position) TextPoint {
	return TextPoint{Content: block.id, identity: l.key.owner, Revision: block.revision, Position: position, projection: block.mapping.fingerprint()}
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
	return TextRange{Start: l.point(block, span.Start), End: l.point(block, span.End)}, true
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
	line := block.mapping.lines[selected.Start.Position.Line]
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
	if block.mapping == nil || row >= len(block.mapping.rows) {
		return TextRange{}, false
	}
	start := block.mapping.rows[row].start()
	end := start
	end.Byte += block.mapping.rows[row].Content.ByteLen()
	end.Affinity = text.Backward
	if end.Byte == start.Byte {
		return TextRange{}, false
	}
	return TextRange{Start: l.point(block, start), End: l.point(block, end)}, true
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
	if t.scroll.revealPending(t.restore.request) {
		anchor := t.restore.anchor
		return anchor, t.Item(anchor.Point.Content) != nil
	}
	current := t.geometry.Value()
	scroll := t.scroll.resolved()
	// The offset counts from the current row origin, which retirement may have moved
	// past the committed layout's origin; read it in that layout's coordinates.
	window := t.viewport(current, layout.Sum(scroll.offset, t.startRow-current.StartRow()), scroll.window)
	id, row, ok := current.At(window.bodyFrom())
	if !ok {
		return ReadingAnchor{}, false
	}
	block, _ := current.placed(id)
	if block.mapping == nil || row >= len(block.mapping.rows) {
		return ReadingAnchor{}, false
	}
	return ReadingAnchor{Point: current.point(block, block.mapping.rows[row].start()), ViewportOffset: window.pinned.Rows}, true
}
