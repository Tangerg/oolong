package text

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"iter"
	"math"
	"sort"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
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

// Layout is an immutable logical-text to cell projection. It owns terminal-safe
// lines, so byte positions refer to cleaned logical text, never unparsed format
// source. Rendering, hit testing, caret placement and selection use one wrap.
// Unknown position affinities panic, including on nil and empty layouts.
type Layout struct {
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

// NewLayout prepares immutable visual rows from owned printable text. It panics for an unknown wrap mode.
func NewLayout(cfg LayoutConfig) *Layout {
	if err := cfg.Wrap.Validate(); err != nil {
		panic(err)
	}
	l := &Layout{
		width: max(0, cfg.Width), wrap: cfg.Wrap, revision: cfg.Revision,
		reserveCaret: cfg.ReserveCaret && cfg.Wrap != WrapNone && cfg.Width > 0,
	}
	l.lines = make([]Line, len(cfg.Lines))
	for i, line := range cfg.Lines {
		l.layLine(i, line)
	}
	return l
}

// Splice returns this layout with count lines from first replaced by lines, at the
// same width and wrapping. Every other line keeps the rows it already has, so an
// edit costs what it changed rather than the whole document. It panics when the
// replaced range is outside this layout.
func (l *Layout) Splice(first, count int, lines []Line, revision uint64) *Layout {
	if first < 0 || count < 0 || first > len(l.lines)-count {
		panic("text: layout splice out of range")
	}
	head, tail := l.firstRowOfLine(first), l.firstRowOfLine(first+count)
	next := &Layout{width: l.width, wrap: l.wrap, revision: revision, reserveCaret: l.reserveCaret}
	next.lines = make([]Line, 0, len(l.lines)-count+len(lines))
	next.lines = append(next.lines, l.lines[:first]...)
	next.lines = next.lines[:first+len(lines)]
	next.lines = append(next.lines, l.lines[first+count:]...)
	next.rows = make([]LayoutRow, 0, head+len(lines)+len(l.rows)-tail)
	next.rows = append(next.rows, l.rows[:head]...)
	for i, line := range lines {
		next.layLine(first+i, line)
	}
	shift := len(lines) - count
	for _, row := range l.rows[tail:] {
		row.Line += shift
		next.rows = append(next.rows, row)
	}
	return next
}

// layLine takes ownership of line as logical line index and appends its rows.
func (l *Layout) layLine(index int, line Line) {
	l.lines[index] = line.Display().Clone()
	l.wrapLine(index, l.wrap)
	if l.reserveCaret && l.rows[len(l.rows)-1].Width() >= l.width {
		l.appendRow(index, l.lines[index].ByteLen(), l.lines[index].ByteLen())
	}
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

func (l *Layout) appendRow(line, from, to int) {
	content := l.lines[line].Slice(from, to)
	l.rows = append(l.rows, LayoutRow{Line: line, From: from, To: to, Joined: from > 0, Content: content})
}

// wrapLine differs from [Line.Wrap] on purpose: an editing layout keeps every
// byte on some row, the spaces at a break included, because each byte must stay
// addressable by a caret; and a tab advances to a stop measured from its row's
// origin, because each row is drawn from its own.
func (l *Layout) wrapLine(index int, policy WrapMode) {
	line := l.lines[index]
	if l.width <= 0 || policy == WrapNone || line.ByteLen() == 0 {
		l.appendRow(index, 0, line.ByteLen())
		return
	}
	start, column, lastBreak := 0, 0, -1
	for cluster := range line.Clusters() {
		at := cluster.From
		step := advanceCluster(cluster.Text, column) - column
		for column+step > l.width && at > start {
			end := at
			if policy == WrapWords && lastBreak > start {
				end = lastBreak
			}
			l.appendRow(index, start, end)
			start = end
			column = line.Slice(start, at).Width()
			step = advanceCluster(cluster.Text, column) - column
		}
		if cluster.Text == " " {
			lastBreak = cluster.To
		}
		column += step
	}
	l.appendRow(index, start, line.ByteLen())
}

// A soft break belongs to both rows. Start with the earlier row so the caller
// can choose the side by affinity. The position must be within the document.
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
	if l == nil || len(l.lines) == 0 {
		return Position{}
	}
	if position.Line < 0 {
		return Position{}
	}
	if position.Line >= len(l.lines) {
		return Position{Line: len(l.lines) - 1, Byte: l.lines[len(l.lines)-1].ByteLen(), Affinity: position.Affinity}
	}
	position.Byte = min(max(0, position.Byte), l.lines[position.Line].ByteLen())
	row := &l.rows[l.firstRowAt(position)]
	if position.Byte == row.From || position.Byte == row.To {
		return position
	}
	at := position.Byte - row.From
	for cluster := range row.Content.Clusters() {
		if at == cluster.From || at == cluster.To {
			return position
		}
		if at < cluster.To {
			position.Byte = row.From + cluster.From
			if position.Affinity == Forward {
				position.Byte = row.From + cluster.To
			}
			return position
		}
	}
	return position
}

// Caret maps a normalized logical position and affinity to visual cell coordinates.
// An unknown affinity panics, including on a nil or empty layout.
func (l *Layout) Caret(position Position) image.Point {
	position = l.Normalize(position)
	if len(l.rows) == 0 {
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
	if len(l.rows) == 0 {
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
// hard line breaks occupy no cells.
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
	if len(l.lines) == 0 {
		return ""
	}
	var out strings.Builder
	for line := selected.Start.Line; line <= selected.End.Line; line++ {
		if line != selected.Start.Line {
			out.WriteByte('\n')
		}
		from, to := 0, l.lines[line].ByteLen()
		if line == selected.Start.Line {
			from = selected.Start.Byte
		}
		if line == selected.End.Line {
			to = selected.End.Byte
		}
		out.WriteString(l.lines[line].Slice(from, to).String())
	}
	return out.String()
}

// Draw paints the same prepared rows used by hit testing, carets and selection.
func (l *Layout) Draw(view grid.View, style grid.Style) {
	visible := view.Visible()
	for y := max(0, visible.Min.Y); y < min(len(l.rows), visible.Max.Y); y++ {
		d := lineDrawing{view: view, base: style, y: y}
		d.draw(l.rows[y].Content)
	}
}
