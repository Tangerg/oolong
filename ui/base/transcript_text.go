package base

import (
	"crypto/sha256"
	"encoding/binary"
	"image"
	"sort"
	"strings"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// transcriptTextMap projects a renderer's meaningful rows. Renderer-supplied
// Joined/Gap own whitespace semantics; core/text owns every grapheme boundary
// and column conversion. Fingerprints refuse incompatible width projections.
type transcriptTextMap struct {
	rows        []text.Row
	starts      []text.Position
	logical     *text.Layout
	fingerprint projectionDigest
}

func newTranscriptTextMap(rows []text.Row) *transcriptTextMap {
	if len(rows) == 0 {
		return nil
	}
	m := &transcriptTextMap{rows: make([]text.Row, len(rows)), starts: make([]text.Position, len(rows))}
	var lines []text.Line
	lineBytes := 0
	for i, row := range rows {
		row = row.Display().Clone()
		m.rows[i] = row
		if i == 0 || !row.Joined {
			lines = append(lines, nil)
			lineBytes = 0
		} else {
			lines[len(lines)-1] = append(lines[len(lines)-1], text.Span{Text: row.Gap, BreakBefore: true})
			lineBytes += len(row.Gap)
		}
		line := len(lines) - 1
		m.starts[i] = text.Position{Line: line, Byte: lineBytes}
		first := len(lines[line])
		lines[line] = append(lines[line], row.Content...)
		if first < len(lines[line]) {
			// A physical row begins independently. Rejoining its copy text cannot
			// let an earlier row or consumed gap absorb its first display atom.
			lines[line][first].BreakBefore = true
		}
		lineBytes += row.Content.ByteLen()
	}
	m.logical = text.NewLayout(text.LayoutConfig{Lines: lines, Wrap: text.WrapNone})
	m.fingerprint = textFingerprint(lines)
	return m
}

// Equal copied bytes can describe different cells when an explicit boundary
// separates a joining grapheme. Length framing retains those boundaries without
// making appearance or an otherwise redundant span split part of text identity.
func textFingerprint(lines []text.Line) projectionDigest {
	var encoded []byte
	for _, line := range lines {
		for cluster := range line.Clusters() {
			encoded = binary.AppendVarint(encoded, int64(len(cluster.Text)))
			encoded = append(encoded, cluster.Text...)
		}
		encoded = binary.AppendVarint(encoded, 0)
	}
	return sha256.Sum256(encoded)
}

func (m *transcriptTextMap) end() text.Position {
	last, _ := m.logical.RowRange(m.logical.Len() - 1)
	return last.End
}

func (m *transcriptTextMap) hit(row, col int, nearest bool) (text.Range, bool) {
	if m == nil || row < 0 || row >= len(m.rows) {
		return text.Range{}, false
	}
	content := m.rows[row]
	col = layout.Relative(col, content.Offset)
	if !nearest && (col < 0 || col >= content.Content.Width()) {
		return text.Range{}, false
	}
	at := content.Content.OffsetAt(col)
	start := m.starts[row]
	end := start
	start.Byte += at
	end.Byte += content.Content.NextCluster(at)
	end.Affinity = text.Backward
	return text.Range{Start: start, End: end}, true
}

func (m *transcriptTextMap) caret(position text.Position) image.Point {
	position = m.logical.Normalize(position)
	i := sort.Search(len(m.rows), func(i int) bool {
		start := m.starts[i]
		if start.Line != position.Line {
			return start.Line > position.Line
		}
		end := start.Byte + m.rows[i].Content.ByteLen()
		if end != position.Byte || position.Affinity == text.Backward {
			return end >= position.Byte
		}
		// A forward caret belongs to the last row sharing this boundary.
		return i+1 == len(m.rows) || m.starts[i+1].Line != start.Line || m.starts[i+1].Byte != end
	})
	if position.Byte < m.starts[i].Byte && position.Affinity == text.Backward {
		// Whitespace consumed by reflow has two visible neighbors.
		i--
	}
	row := m.rows[i]
	column := row.Content.ColumnOf(position.Byte - m.starts[i].Byte)
	return image.Pt(layout.Translate(row.Offset, column), i)
}

func (b placed) appendRects(out []image.Rectangle, selected text.Range, from, to int) []image.Rectangle {
	m := b.mapping
	selected.Start = m.logical.Normalize(selected.Start)
	selected.End = m.logical.Normalize(selected.End)
	first := max(from, b.top) - b.top
	last := min(to-b.top, len(m.rows))
	for i := first; i < last; i++ {
		row := m.rows[i]
		start := m.starts[i]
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
	return block.mapping.logical.Text(TextRange{}.in(block)), true
}

func logicalText(blocks []placed, selected TextRange) string {
	var out strings.Builder
	wrote := false
	for _, block := range blocks {
		if block.mapping == nil {
			continue
		}
		if wrote {
			out.WriteByte('\n')
		}
		wrote = true
		out.WriteString(block.mapping.logical.Text(selected.in(block)))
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
	return TextPoint{Content: block.id, identity: l.key.owner, Revision: block.revision, Position: position, projection: block.mapping.fingerprint}
}

func (l TranscriptLayout) resolve(point TextPoint) (placed, bool) {
	block, ok := l.placed(point.Content)
	return block, ok && block.mapping != nil && l.key.owner == point.identity && block.revision == point.Revision && block.mapping.fingerprint == point.projection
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
	line, ok := block.mapping.logical.Row(selected.Start.Position.Line)
	if !ok {
		return TextRange{}, false
	}
	start, end, ok := line.Content.WordAt(selected.Start.Position.Byte)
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
	start := block.mapping.starts[row]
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
		_, ok := t.retained(anchor.Point.Content)
		return anchor, ok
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
	if block.mapping == nil || row >= len(block.mapping.starts) {
		return ReadingAnchor{}, false
	}
	return ReadingAnchor{Point: current.point(block, block.mapping.starts[row]), ViewportOffset: window.pinned.Rows}, true
}
