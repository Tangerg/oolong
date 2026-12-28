// Package text measures, wraps and draws styled text in terminal columns. A cluster is never
// split, and what is measured is what is drawn. A [Decoder] turns command output into such
// text.
package text

import (
	"iter"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
)

// TabStop is the distance of tab stops in a terminal.
const TabStop = 8

type Span struct {
	Text  string
	Style grid.Style
	Link  string
	// BreakBefore keeps the first cluster of this span apart from the text before it. A mere
	// change of style must not set it.
	BreakBefore bool
}

// Line is one line of styled text that has not been wrapped.
type Line []Span

// Clone copies the line and its strings. A short line cut from a long text then no longer
// keeps the whole text.
func (l Line) Clone() Line {
	if len(l) == 0 {
		return nil
	}
	out := make(Line, len(l))
	for i, span := range l {
		span.Text = strings.Clone(span.Text)
		span.Link = strings.Clone(span.Link)
		out[i] = span
	}
	return out
}

// CloneLines clones every line.
func CloneLines(lines []Line) []Line {
	if len(lines) == 0 {
		return nil
	}
	out := make([]Line, len(lines))
	for i, line := range lines {
		out[i] = line.Clone()
	}
	return out
}

func Of(s string, style grid.Style) Line {
	if s == "" {
		return nil
	}
	return Line{{Text: s, Style: style}}
}

// Highlight styles every cluster of value that contains one of the byte offsets.
func Highlight(value string, offsets []int, normal, matched grid.Style) Line {
	if len(offsets) == 0 || normal == matched {
		return Of(value, normal)
	}
	if !slices.IsSorted(offsets) {
		offsets = slices.Clone(offsets)
		slices.Sort(offsets)
	}
	var line Line
	start := 0
	style := normal
	projection := projectDisplay(value)
	for _, cluster := range projection.clusters() {
		at := cluster.From
		hit, remaining := projection.match(cluster, offsets)
		offsets = remaining
		next := normal
		if hit {
			next = matched
		}
		if next != style {
			if start < at {
				line = append(line, Span{Text: value[start:at], Style: style})
			}
			start, style = at, next
		}
		if len(offsets) == 0 && style == normal {
			break
		}
	}
	if start < len(value) {
		line = append(line, Span{Text: value[start:], Style: style})
	}
	return line
}

// String returns the text without styles and explicit cluster boundaries.
func (l Line) String() string {
	if len(l) == 1 {
		return l[0].Text
	}
	var b strings.Builder
	for _, s := range l {
		b.WriteString(s.Text)
	}
	return b.String()
}

// Width is the number of columns of the line without wrapping, with tabs expanded.
func (l Line) Width() int { return l.ColumnOf(math.MaxInt) }

// Draw writes the line at (x, y) and returns how many columns it took. Tabs count from the
// start of the line. A link covers the columns of its span. A cluster of width zero that
// stands alone is not drawn, or it would join the cell before it.
func (l Line) Draw(v grid.View, x, y int) int {
	d := lineDrawing{view: v, x: x, y: y}
	return d.draw(l)
}

// lineDrawing passes each run of clusters to the grid in one call. A run has neither a tab
// nor a cluster of width zero, which a line places differently from View.Text, and it ends at
// cluster boundaries, so that the grid measures it as the line does. The text of a separable
// section is cut into clusters by the grid alone.
type lineDrawing struct {
	view grid.View
	base grid.Style
	x, y int
	col  int
	// The pending run is text[from:to] in the style of source, from column runCol.
	source       *Span
	text         string
	from, to     int
	runCol       int
	target       string
	targetColumn int
}

func (d *lineDrawing) draw(line Line) int {
	for _, section := range line.sections() {
		if separable(section) {
			d.spans(section)
		} else {
			d.clusters(section)
		}
	}
	d.link("")
	return d.col
}

func (d *lineDrawing) paint(col int, text string, style grid.Style) int {
	return d.view.Text(layout.Translate(d.x, col), d.y, text, d.base.Merge(style))
}

func (d *lineDrawing) cluster(text string, at int, cluster string, source *Span) {
	tab := cluster == "\t"
	width := 0
	if !tab {
		width = grid.ClusterWidth(cluster)
	}
	if tab || width == 0 || source != d.source {
		d.drawRun()
	}
	switch {
	case tab:
		// The cells a tab skips are not painted, so no link can cover them.
		d.link("")
		d.col = layout.Sum(d.col, TabStop-d.col%TabStop)
	case width == 0:
		d.link(source.Link)
	default:
		d.link(source.Link)
		if d.source == nil {
			d.source, d.text, d.from, d.runCol = source, text, at, d.col
		}
		d.to = at + len(cluster)
		d.col = layout.Sum(d.col, width)
	}
}

func (d *lineDrawing) clusters(section Line) {
	display := projectDisplay(section.String())
	appearance := spanCursor{spans: section, end: len(section[0].Text)}
	for at, cluster := range display.clusters() {
		d.cluster(display.text, at, cluster.Text, appearance.at(cluster.From))
	}
	d.drawRun()
}

// spans builds the same runs as clusters without looking for cluster boundaries.
func (d *lineDrawing) spans(section Line) {
	for i := range section {
		span := &section[i]
		for rest := span.Text; rest != ""; {
			piece, after, tab := strings.Cut(rest, "\t")
			if piece != "" {
				d.link(span.Link)
				d.col = layout.Sum(d.col, d.paint(d.col, piece, span.Style))
			}
			if tab {
				d.link("")
				d.col = layout.Sum(d.col, TabStop-d.col%TabStop)
			}
			rest = after
		}
	}
}

func (d *lineDrawing) drawRun() {
	if d.source != nil {
		d.paint(d.runCol, d.text[d.from:d.to], d.source.Style)
		d.source = nil
	}
}

func (d *lineDrawing) link(target string) {
	if target == d.target {
		return
	}
	if d.target != "" {
		d.view.Link(layout.Translate(d.x, d.targetColumn), d.y, d.col-d.targetColumn, d.target)
	}
	d.target, d.targetColumn = target, d.col
}

// Tile fills row y of v with repetitions of the line, counted from column zero of v. The last
// one is cut to the width.
func (l Line) Tile(v grid.View, y int) {
	visible := v.Visible()
	step := l.Width()
	if step <= 0 || y < visible.Min.Y || y >= visible.Max.Y {
		return
	}
	width, _ := v.Size()
	for x := visible.Min.X - visible.Min.X%step; x < visible.Max.X; x = layout.Sum(x, step) {
		tile := l
		if width-x < step {
			tile = l.Truncate(width-x, "")
		}
		tile.Draw(v, x, y)
	}
}

type unit struct {
	cluster string
	// source has the style and the link. A pointer keeps the unit small.
	source *Span
	width  int
	// at is where the cluster starts in the line. Every space of a tab has the offset of
	// the tab.
	at int
	// size is the number of source bytes, which len(cluster) is not for a tab.
	size int
	// linked is false for a tab, whose cells are not painted.
	linked bool
	// space marks a place to break.
	space bool
	// adjacent means that the cluster directly followed the one before it, so the two stay
	// apart when they are drawn together again.
	adjacent bool
}

// VisibleText returns what the cells show, with tabs as spaces. It leaves out a cluster of
// width zero that stands alone.
func (l Line) VisibleText() string {
	var visible strings.Builder
	for u := range l.eachUnit() {
		if u.width > 0 {
			visible.WriteString(u.cluster)
		}
	}
	return visible.String()
}

// ExpandTabs replaces tabs with spaces, which carry no link. The result is independent of l.
func (l Line) ExpandTabs() Line {
	if len(l) == 1 && !strings.Contains(l[0].Text, "\t") {
		span := l[0]
		value := projectDisplay(span.Text).text
		if value == "" {
			return Line{}
		}
		span.Text, span.BreakBefore = strings.Clone(value), false
		return Line{span}
	}
	size := 0
	for _, span := range l {
		size += len(span.Text) + (TabStop-1)*strings.Count(span.Text, "\t")
	}
	b := rowBuilder{line: Line{}}
	b.body.Grow(size)
	var previous unit
	for u := range l.eachUnit() {
		b.add(&u, &previous)
		previous = u
	}
	b.endSpan()
	return b.line
}

func (l Line) eachUnit() iter.Seq[unit] {
	return func(yield func(unit) bool) {
		col := 0
		for offset, section := range l.sections() {
			var more bool
			if col, more = sectionUnits(section, offset, col, yield); !more {
				return
			}
		}
	}
}

// sectionUnits returns the column after the section and whether to go on.
func sectionUnits(section Line, offset, col int, yield func(unit) bool) (int, bool) {
	adjacent := false
	for cluster, s := range sectionClusters(section) {
		at, size := offset+cluster.From, cluster.To-cluster.From
		if cluster.Text == "\t" {
			n := TabStop - col%TabStop
			for range n {
				if !yield(unit{cluster: " ", source: s, width: 1, space: true, at: at, size: size}) {
					return col, false
				}
			}
			col = layout.Sum(col, n)
			adjacent = false
			continue
		}
		w := grid.ClusterWidth(cluster.Text)
		if !yield(unit{cluster: cluster.Text, source: s, linked: true, width: w, space: cluster.Text == " ", at: at, size: size, adjacent: adjacent}) {
			return col, false
		}
		col = layout.Sum(col, w)
		adjacent = true
	}
	return col, true
}

func (l Line) ByteLen() int {
	n := 0
	for _, s := range l {
		n += len(s.Text)
	}
	return n
}

// A unit borrows its span, so none may survive in a buffer that is reused.
type unitBuffer struct{ units []unit }

const maxBufferedUnits = 512

var unitBuffers sync.Pool

func borrowUnits() *unitBuffer {
	if b, ok := unitBuffers.Get().(*unitBuffer); ok {
		return b
	}
	return &unitBuffer{}
}

func (b *unitBuffer) release() {
	if cap(b.units) > maxBufferedUnits {
		return
	}
	clear(b.units[:cap(b.units)])
	b.units = b.units[:0]
	unitBuffers.Put(b)
}

func newLine(units []unit) Line {
	size := 0
	for i := range units {
		size += len(units[i].cluster)
	}
	b := rowBuilder{line: Line{}}
	b.body.Grow(size)
	previous := &unit{}
	for i := range units {
		b.add(&units[i], previous)
		previous = &units[i]
	}
	b.endSpan()
	return b.line
}

// rowBuilder joins units into spans. Two units that are not adjacent could join when drawn,
// so they get a boundary between them.
type rowBuilder struct {
	line  Line
	body  strings.Builder
	start int
}

func (b *rowBuilder) add(u, previous *unit) {
	boundary := !u.adjacent && Joins(previous.cluster, u.cluster)
	if len(b.line) == 0 || boundary || !u.sameRun(*previous) {
		b.endSpan()
		b.line = append(b.line, Span{Style: u.style(), Link: u.link(), BreakBefore: boundary})
		b.start = b.body.Len()
	}
	b.body.WriteString(u.cluster)
}

func (b *rowBuilder) endSpan() {
	if len(b.line) != 0 {
		b.line[len(b.line)-1].Text = b.body.String()[b.start:]
	}
}

func (u unit) style() grid.Style { return u.source.Style }

func (u unit) link() string {
	if !u.linked {
		return ""
	}
	return u.source.Link
}

func (u unit) sameRun(other unit) bool {
	if u.source == other.source && u.linked == other.linked {
		return true
	}
	return u.style() == other.style() && u.link() == other.link()
}

// displayFilter decides which clusters reach a cell. A variation selector after a dropped
// newline would make a wider emoji of the symbol before it. Such a cluster shows nothing
// of its own and is dropped as well.
type displayFilter struct {
	previous string
	removed  bool
}

func (d *displayFilter) hides(cluster string) bool {
	if dropped(cluster) || d.removed && grid.ClusterWidth(cluster) == 0 && Joins(d.previous, cluster) {
		d.removed = true
		return true
	}
	d.previous, d.removed = cluster, false
	return false
}

// Display returns the line without what a terminal does not show. It keeps tabs and explicit
// boundaries, and can share storage with l. [Printable] marks malformed bytes instead,
// because it cleans text that is stored.
func (l Line) Display() Line {
	// Ordinary text needs no search for clusters.
	kept := true
	for _, span := range l {
		if !displayable(span.Text) {
			kept = false
			break
		}
	}
	if kept {
		return l
	}
	out := make(Line, 0, len(l))
	changed := false
	for _, section := range l.sections() {
		display := projectDisplay(section.String())
		if display.text == display.source {
			out = append(out, section...)
			continue
		}
		changed = true
		var value strings.Builder
		var from *Span
		boundary := section[0].BreakBefore
		end := func() {
			if value.Len() > 0 {
				out = append(out, Span{Text: value.String(), Style: from.Style, Link: from.Link, BreakBefore: boundary})
				value.Reset()
				boundary = false
			}
		}
		for cluster, source := range styledClusters(section, display) {
			if source != from {
				end()
				from = source
			}
			value.WriteString(cluster.Text)
		}
		end()
	}
	if !changed {
		return l
	}
	return out
}

// StampLink puts a link on the bytes [start, end) of s, which is drawn at (x, y). It returns
// the columns the link takes in s.
func StampLink(v grid.View, x, y int, s string, start, end int, url string) (col, width int) {
	if start < 0 || end > len(s) || start >= end {
		return 0, 0
	}
	col = ColumnOf(s, start)
	width = ColumnOf(s, end) - col
	v.Link(layout.Translate(x, col), y, width, url)
	return col, width
}
