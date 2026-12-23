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

// Affinity chooses the side of a position that has two: the end of one row and the start of
// the next at a soft wrap, or the two ends of a cluster.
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

// Position is a byte in a logical line. It is valid for the revision of the text it was
// taken from.
type Position struct {
	Line     int
	Byte     int
	Affinity Affinity
}

// Compare orders positions by line and byte. Affinity does not count, because both sides of
// a soft wrap are the same place in the text.
func (p Position) Compare(q Position) int {
	if p.Line != q.Line {
		return cmp.Compare(p.Line, q.Line)
	}
	return cmp.Compare(p.Byte, q.Byte)
}

// Range is the text between two positions in either order.
type Range struct {
	Start Position
	End   Position
}

type WrapMode uint8

const (
	// WrapWords breaks after spaces and keeps every character, which editable text needs.
	// [Line.Wrap] drops the spaces at a break instead.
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

// LayoutConfig describes a layout. Lines must be printable. Revision is for the caller.
type LayoutConfig struct {
	Lines    []Line
	Width    int
	Wrap     WrapMode
	Revision uint64
	// ReserveCaret leaves room for a caret at the end of every row. A line that fills its
	// last row gets another one for it.
	ReserveCaret bool
}

// Layout places logical lines on cells, for drawing, hit testing, carets and selection.
// Positions with an unknown affinity panic.
//
// A Layout must not be copied after first use. It can be read concurrently while nobody
// calls ReplaceLines.
type Layout struct {
	_ identity.NoCopy
	// lines keeps the spans of a line together for copying. The rows borrow from it.
	lines        []Line
	rows         []LayoutRow
	width        int
	wrap         WrapMode
	revision     uint64
	reserveCaret bool
}

// LayoutRow is one visual row and the bytes of its line that it shows.
type LayoutRow struct {
	Line    int
	From    int
	To      int
	Joined  bool
	Content Line
}

func (r LayoutRow) Width() int { return r.Content.Width() }

// NewLayout copies the lines. It panics for an unknown wrap mode.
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

// ReplaceLines replaces count lines from first on and wraps only the new ones. It panics for
// an invalid range.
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

// RowRange returns the text of a visual row.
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

// Rows returns a copy.
func (l *Layout) Rows() []LayoutRow {
	rows := make([]LayoutRow, len(l.rows))
	for i := range rows {
		rows[i], _ = l.Row(i)
	}
	return rows
}

// takeRow borrows complete spans. One that crosses the break stays at the front of rest, so
// the next row starts at to-advanced.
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

// The rows keep every byte, including the spaces at a break. Tabs count from the start of
// their row, so what follows a break is measured again.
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

// A soft break belongs to two rows. This returns the earlier one and leaves the choice to
// the caller. A byte beyond its line points at the first row of the next.
func (l *Layout) firstRowAt(position Position) int {
	return sort.Search(len(l.rows), func(i int) bool {
		row := &l.rows[i]
		return (Position{Line: row.Line, Byte: row.To}).Compare(position) >= 0
	})
}

// Normalize moves position to the nearest valid line and out of a cluster. It panics for an
// unknown affinity.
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

// Caret returns the cell of position. It panics for an unknown affinity.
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

// Hit returns the position at a cell. Right of a row it is the end of that row, and below
// the last one the end of the text.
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

// Rects returns the cells of the selected text. A selected line break has one cell after its
// line if there is room. It panics for an unknown affinity.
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

// TextRects yields the cells of the selected text in rows [first, limit), without line
// breaks. Finish the iteration before calling ReplaceLines.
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

// A line break can be all that is selected in a row, so it is kept apart from the text.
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

// Text returns the selected text with its line breaks and without soft wraps. It panics for
// an unknown affinity.
func (l *Layout) Text(selected Range) string {
	selected = l.normalizeRange(selected)
	if selected.Start.Compare(selected.End) == 0 {
		return ""
	}
	var out strings.Builder
	selected.AppendText(&out, l.lines)
	return out.String()
}

// AppendText writes the bytes of r, with a newline between lines. It ignores affinity and
// does not round to clusters. It panics for a reversed range and one outside of lines.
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

func (l *Layout) Draw(view grid.View, style grid.Style) {
	visible := view.Visible()
	for y := max(0, visible.Min.Y); y < min(len(l.rows), visible.Max.Y); y++ {
		d := lineDrawing{view: view, base: style, y: y}
		d.draw(l.rows[y].Content)
	}
}
