package text

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"iter"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/retention"
)

// Affinity distinguishes the two visual caret locations at a soft wrap. It also
// chooses the side when an external byte offset falls inside a grapheme.
type Affinity uint8

const (
	Forward Affinity = iota
	Backward
)

var ErrInvalidAffinity = errors.New("text: invalid affinity")

func (a Affinity) Validate() error {
	if a > Backward {
		return fmt.Errorf("%w: %d", ErrInvalidAffinity, a)
	}
	return nil
}

// Position addresses a byte boundary in one logical line. Positions belong to
// the document revision carried by their enclosing Layout or model request; a
// line index alone is not a persistent identity across edits.
type Position struct {
	Line     int
	Byte     int
	Affinity Affinity
}

// Compare orders logical offsets within a document. The two sides of a soft
// break are the same offset, so changing affinity alone selects no text.
func (p Position) Compare(q Position) int {
	if p.Line != q.Line {
		return cmp.Compare(p.Line, q.Line)
	}
	return cmp.Compare(p.Byte, q.Byte)
}

// Range identifies two logical document positions; projection orders its endpoints.
type Range struct {
	Start Position
	End   Position
}

// WrapMode chooses wrapping while sharing one grapheme and terminal-column implementation.
type WrapMode uint8

const (
	// WrapWords preserves all logical characters, preferring breaks after spaces.
	// It is suitable for editable text. Paragraph-style whitespace consumption is
	// the distinct contract of Line.Wrap and is never silently applied to edits.
	WrapWords WrapMode = iota
	WrapGraphemes
	WrapNone
)

var ErrInvalidWrapMode = errors.New("text: invalid wrap mode")

func (m WrapMode) Validate() error {
	if m > WrapNone {
		return fmt.Errorf("%w: %d", ErrInvalidWrapMode, m)
	}
	return nil
}

// LayoutConfig supplies cleaned logical lines, target width and wrapping policy. Revision is caller-owned metadata.
type LayoutConfig struct {
	Lines    []Line
	Width    int
	Wrap     WrapMode
	Revision uint64
	// ReserveCaret keeps insertion positions inside wrapped rows, including the
	// continuation needed after a full logical line. Passive layouts leave it off.
	ReserveCaret bool
}

// Layout projects terminal-safe logical lines onto cells. Byte positions refer
// to the cleaned text. Rendering, hit testing, caret placement and selection
// share one wrap. Unknown position affinities panic, even on nil or empty layouts.
//
// A Layout must not be copied after first use. Readers may share it while no
// one calls ReplaceLines. Row and Rows return detached snapshots.
type Layout struct {
	_ identity.NoCopy
	// Keep logical spans contiguous for copying. Visual rows borrow from
	// this owned storage except at clipped boundaries.
	lines        []Line
	rows         []LayoutRow
	width        int
	wrap         WrapMode
	revision     uint64
	reserveCaret bool
}

// LayoutRow is one visual row with its logical byte interval and soft-break relationship.
type LayoutRow struct {
	Line    int
	From    int
	To      int
	Joined  bool
	Content Line
}

func (r LayoutRow) Width() int { return r.Content.Width() }

// NewLayout owns a copy of the printable lines. It panics for an unknown wrap mode.
func NewLayout(cfg LayoutConfig) *Layout {
	if err := cfg.Wrap.Validate(); err != nil {
		panic(err)
	}
	l := &Layout{
		width: max(0, cfg.Width), wrap: cfg.Wrap, revision: cfg.Revision,
		reserveCaret: cfg.ReserveCaret && cfg.Wrap != WrapNone && cfg.Width > 0,
	}
	l.lines = make([]Line, len(cfg.Lines))
	l.rows = make([]LayoutRow, 0, len(cfg.Lines))
	for i, line := range cfg.Lines {
		l.layLine(i, line)
	}
	return l
}

// ReplaceLines replaces count logical lines starting at first and sets the
// revision. Only the new lines are wrapped. It panics for an invalid range.
func (l *Layout) ReplaceLines(first, count int, lines []Line, revision uint64) {
	if first < 0 || count < 0 || first > len(l.lines)-count {
		panic("text: line replacement out of range")
	}
	head, tail := l.firstRowOfLine(first), l.firstRowOfLine(first+count)
	part := NewLayout(LayoutConfig{Lines: lines, Width: l.width, Wrap: l.wrap, ReserveCaret: l.reserveCaret})
	for i := range part.rows {
		part.rows[i].Line += first
	}
	l.lines = retention.Trim(slices.Replace(l.lines, first, first+count, part.lines...))
	l.rows = retention.Trim(slices.Replace(l.rows, head, tail, part.rows...))
	if shift := len(lines) - count; shift != 0 {
		for i := head + len(part.rows); i < len(l.rows); i++ {
			l.rows[i].Line += shift
		}
	}
	l.revision = revision
}

func (l *Layout) firstRowOfLine(line int) int {
	return sort.Search(len(l.rows), func(i int) bool { return l.rows[i].Line >= line })
}

func (l *Layout) Revision() uint64 {
	return l.revision
}

func (l *Layout) Width() int {
	return l.width
}

func (l *Layout) Len() int {
	return len(l.rows)
}

// RowRange returns the logical byte interval of a visual row. The start has
// forward affinity and the end has backward affinity.
func (l *Layout) RowRange(index int) (Range, bool) {
	if index < 0 || index >= len(l.rows) {
		return Range{}, false
	}
	row := l.rows[index]
	return Range{
		Start: Position{Line: row.Line, Byte: row.From},
		End:   Position{Line: row.Line, Byte: row.To, Affinity: Backward},
	}, true
}

func (l *Layout) Row(index int) (LayoutRow, bool) {
	if index < 0 || index >= len(l.rows) {
		return LayoutRow{}, false
	}
	row := l.rows[index]
	row.Content = row.Content.Clone()
	return row, true
}

// Rows returns a detached copy of the prepared row descriptors.
func (l *Layout) Rows() []LayoutRow {
	rows := make([]LayoutRow, len(l.rows))
	for i := range rows {
		rows[i], _ = l.Row(i)
	}
	return rows
}

// takeRow borrows complete spans from an owned line. A span crossing the
// break stays at the front of rest, so the next row starts at to-advanced.
// Clipping also handles which empty boundaries belong to the new row.
func (line Line) takeRow(from, to int) (row, rest Line, advanced int) {
	n := 0
	for advanced < to && len(line[n].Text) <= to-advanced {
		advanced += len(line[n].Text)
		n++
	}
	row = line[:n:n]
	if from != 0 || advanced != to || n > 0 && row[0].Text == "" {
		row = line.copySlice(from, to)
	}
	return row, line[n:], advanced
}

// An editing layout preserves all bytes, including spaces at soft breaks.
// Tabs advance from each row's origin, so the tail after a word break
// has to be measured again from column zero.
func (l *Layout) layLine(index int, source Line) {
	line := source.Display().Clone()
	l.lines[index] = line
	size := line.ByteLen()
	start, base := 0, 0
	rest := line
	appendRow := func(end int) {
		content, tail, advanced := rest.takeRow(start-base, end-base)
		l.rows = append(l.rows, LayoutRow{Line: index, From: start, To: end, Joined: start > 0, Content: content})
		rest, base, start = tail, base+advanced, end
	}
	if l.width <= 0 || l.wrap == WrapNone || size == 0 {
		appendRow(size)
		return
	}
	column, lastBreak := 0, -1
	for cluster := range line.Clusters() {
		at := cluster.From
		next := advanceCluster(cluster.Text, column)
		for next > l.width && at > start {
			end := at
			if l.wrap == WrapWords && lastBreak > start {
				end = lastBreak
			}
			appendRow(end)
			column = rest.copySlice(start-base, at-base).Width()
			next = advanceCluster(cluster.Text, column)
		}
		if cluster.Text == " " {
			lastBreak = cluster.To
		}
		column = next
	}
	appendRow(size)
	if l.reserveCaret && l.rows[len(l.rows)-1].Width() >= l.width {
		appendRow(size)
	}
}

// A soft break belongs to both rows. Start with the earlier row so the caller
// can choose the side by affinity. An offset beyond a line points at the
// first row of the next line or at len(l.rows).
func (l *Layout) firstRowAt(position Position) int {
	return sort.Search(len(l.rows), func(i int) bool {
		row := &l.rows[i]
		return (Position{Line: row.Line, Byte: row.To}).Compare(position) >= 0
	})
}

// Normalize clamps a logical position to a valid line and grapheme boundary.
// An unknown affinity panics before clamping, so it cannot acquire a visual interpretation.
func (l *Layout) Normalize(position Position) Position {
	if err := position.Affinity.Validate(); err != nil {
		panic(err)
	}
	if l == nil || len(l.rows) == 0 || position.Line < 0 {
		return Position{}
	}
	position.Byte = max(0, position.Byte)
	i := l.firstRowAt(position)
	if i == len(l.rows) || l.rows[i].Line > position.Line {
		last := &l.rows[i-1]
		return Position{Line: last.Line, Byte: last.To, Affinity: position.Affinity}
	}
	row := &l.rows[i]
	if position.Byte == row.From || position.Byte == row.To {
		return position
	}
	position.Byte = row.From + row.Content.NormalizeOffset(position.Byte-row.From, position.Affinity)
	return position
}

// Caret maps a normalized logical position and affinity to visual cell coordinates.
// An unknown affinity panics, including on a nil or empty layout.
func (l *Layout) Caret(position Position) image.Point {
	position = l.Normalize(position)
	if l == nil || len(l.rows) == 0 {
		return image.Point{}
	}
	i := l.firstRowAt(position)
	row := &l.rows[i]
	if position.Byte == row.To && i+1 < len(l.rows) && l.rows[i+1].Line == row.Line {
		if position.Affinity == Forward || l.reserveCaret && row.Width() >= l.width {
			return image.Pt(0, i+1)
		}
	}
	return image.Pt(row.Content.ColumnOf(position.Byte-row.From), i)
}

// Hit maps visual cell coordinates to a grapheme-aligned position. With
// ReserveCaret, even a column beyond the right edge stays on the requested row.
// A hit below the last row addresses the end of the document.
func (l *Layout) Hit(point image.Point) Position {
	if l == nil || len(l.rows) == 0 {
		return Position{}
	}
	if point.Y >= len(l.rows) {
		last := l.rows[len(l.rows)-1]
		return Position{Line: last.Line, Byte: last.To}
	}
	if l.reserveCaret {
		point.X = min(point.X, l.width-1)
	}
	index := max(0, point.Y)
	row := l.rows[index]
	position := Position{Line: row.Line, Byte: row.From + row.Content.OffsetAt(max(0, point.X))}
	if position.Byte == row.To && index+1 < len(l.rows) && l.rows[index+1].Line == row.Line {
		position.Affinity = Backward
	}
	return position
}

func (l *Layout) normalizeRange(selected Range) Range {
	selected.Start, selected.End = l.Normalize(selected.Start), l.Normalize(selected.End)
	if selected.End.Compare(selected.Start) < 0 {
		selected.Start, selected.End = selected.End, selected.Start
	}
	return selected
}

// Rects returns cell intervals for the selected logical characters. A selected
// newline has one marker cell after its line when the width leaves room for it.
// An unknown endpoint affinity panics, including on a nil or empty layout.
func (l *Layout) Rects(selected Range) []image.Rectangle {
	var rectangles []image.Rectangle
	for rect, newline := range l.selectedRows(selected, 0, math.MaxInt) {
		if newline {
			rect.Max.X++
		}
		if l.width > 0 {
			rect.Max.X = min(rect.Max.X, l.width)
		}
		if !rect.Empty() {
			rectangles = append(rectangles, rect)
		}
	}
	return rectangles
}

// TextRects yields the cells occupied by the selected text in visual rows
// [first, limit). Coordinates are absolute. The view clips columns and
// hard line breaks occupy no cells. Finish iteration before calling ReplaceLines.
func (l *Layout) TextRects(selected Range, first, limit int) iter.Seq[image.Rectangle] {
	rows := l.selectedRows(selected, first, limit)
	return func(yield func(image.Rectangle) bool) {
		for rect := range rows {
			if !rect.Empty() && !yield(rect) {
				return
			}
		}
	}
}

// A hard newline may be the only selected character on a row, even an empty
// insertion row. Keep it separate from the columns occupied by the text.
func (l *Layout) selectedRows(selected Range, first, limit int) iter.Seq2[image.Rectangle, bool] {
	selected = l.normalizeRange(selected)
	return func(yield func(image.Rectangle, bool) bool) {
		if selected.Start.Compare(selected.End) >= 0 {
			return
		}
		end := min(limit, l.firstRowAt(selected.End)+1)
		for i := max(first, l.firstRowAt(selected.Start)); i < end; i++ {
			row := &l.rows[i]
			left, right := row.columns(selected)
			newline := row.Line < selected.End.Line && (i+1 == len(l.rows) || l.rows[i+1].Line != row.Line)
			if !yield(image.Rect(left, i, right, i+1), newline) {
				return
			}
		}
	}
}

func (r LayoutRow) columns(selected Range) (left, right int) {
	if r.Line == selected.Start.Line && selected.Start.Byte > r.From {
		left = r.Content.ColumnOf(selected.Start.Byte - r.From)
	}
	if r.Line == selected.End.Line && selected.End.Byte < r.To {
		right = r.Content.ColumnOf(selected.End.Byte - r.From)
	} else {
		right = r.Width()
	}
	return left, right
}

// Text copies logical text, preserving hard newlines and omitting soft wraps.
// An unknown endpoint affinity panics, including on a nil or empty layout.
func (l *Layout) Text(selected Range) string {
	selected = l.normalizeRange(selected)
	if selected.Start.Compare(selected.End) == 0 {
		return ""
	}
	var out strings.Builder
	selected.AppendText(&out, l.lines)
	return out.String()
}

// AppendText appends the exact bytes of an ordered range, with a newline
// between logical lines. It ignores affinity and never rounds a byte offset.
// A reversed or out-of-bounds range panics before writing.
func (r Range) AppendText(out *strings.Builder, lines []Line) {
	if r.Start.Compare(r.End) > 0 {
		panic("text: reversed byte range")
	}
	for _, p := range [...]Position{r.Start, r.End} {
		if p.Line < 0 || p.Line >= len(lines) || p.Byte < 0 || p.Byte > lines[p.Line].ByteLen() {
			panic("text: position outside logical lines")
		}
	}
	if r.Start.Line == r.End.Line {
		out.Grow(r.End.Byte - r.Start.Byte)
	}
	for i := r.Start.Line; i <= r.End.Line; i++ {
		if i > r.Start.Line {
			out.WriteByte('\n')
		}
		from, to := 0, math.MaxInt
		if i == r.Start.Line {
			from = r.Start.Byte
		}
		if i == r.End.Line {
			to = r.End.Byte
		}
		for span := range lines[i].spans(from, to) {
			out.WriteString(span.Text)
		}
	}
}

// Draw paints the same prepared rows used by hit testing, carets and selection.
func (l *Layout) Draw(view grid.View, style grid.Style) {
	visible := view.Visible()
	for y := max(0, visible.Min.Y); y < min(len(l.rows), visible.Max.Y); y++ {
		d := lineDrawing{view: view, base: style, y: y}
		d.draw(l.rows[y].Content)
	}
}
