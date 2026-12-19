// Package text shares terminal-column layout across measurement and drawing so
// wrapping, carets, and cells cannot disagree. Display atoms remain indivisible,
// including wide grapheme clusters and zero-width combining marks. Decoder turns
// command output into the same styled spans after removing terminal commands.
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

// TabStop matches conventional terminal tab stops so previously formatted
// command output retains its column relationships.
const TabStop = 8

type Span struct {
	Text  string
	Style grid.Style
	// Links travel with spans through wrapping and clipping; original byte
	// offsets alone cannot identify the resulting terminal cells.
	Link string
	// BreakBefore keeps this span's first grapheme independent of preceding text.
	// Ordinary appearance changes leave it false so they cannot split a grapheme.
	BreakBefore bool
}

// Line is one logical line of styled text — logical in that it has no width yet.
// Wrapping turns it into however many rows it needs.
type Line []Span

// Clone returns an independently owned copy of the line.
//
// It copies the span storage and detaches text and link strings from their source
// allocations. The latter matters at long-lived ownership boundaries: a short span
// sliced from a command's output must not keep the command's complete output alive.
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

// CloneLines returns an independently owned copy of lines and every line in it.
// It is the collection counterpart to [Line.Clone]; a caller taking ownership of a
// rendered document should not have to rebuild that deep-copy boundary itself.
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

// Highlight styles each display grapheme containing a matched source byte offset.
// The original bytes remain intact so Line layout owns tab stops and clipping.
// Dropped and out-of-range byte offsets have no visible effect.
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

// String serializes the content for copying. Explicit grapheme boundaries belong
// to the Line and are not encoded in the returned bytes; geometry uses Line methods.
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

// Width is how many columns the line would occupy unwrapped, with tabs expanded.
func (l Line) Width() int { return l.ColumnOf(math.MaxInt) }

// Draw writes the line onto v at (x, y) and returns how many columns it advanced.
// Tabs are expanded from the line's own start, not from the view's, so a line
// drawn at an indent keeps the column relationships it was written with.
//
// A span that points somewhere is stamped onto the columns it took, so the text a
// terminal shows is the text a terminal will open — and a link that a wrap broke in
// two is stamped on both halves, which is how one hyperlink covers two rows.
// The line owns its geometry: a standalone zero-width cluster cannot borrow a
// preceding canvas cell, including an unpainted cell skipped by a tab.
func (l Line) Draw(v grid.View, x, y int) int {
	d := lineDrawing{view: v, x: x, y: y}
	return d.draw(l)
}

// lineDrawing hands the grid each run of one span's clusters in one call rather
// than a cluster at a time. A run holds no tab and no zero-width cluster, the two
// that the line places differently from View.Text, and it starts and ends at
// cluster boundaries, so the grid segments and measures it exactly as the line
// does. Text is drawn before any hyperlink over it is stamped.
//
// Only a section that is not separable is segmented by the line to find its
// runs. A separable one is divided into runs by its spans and tabs alone, so its
// text is segmented once, by the grid.
type lineDrawing struct {
	view grid.View
	base grid.Style
	x, y int
	col  int
	// The pending run is text[from:to] in source's appearance, from column runCol.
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
		// A tab advances through cells it does not paint, which therefore cannot
		// belong to a hyperlink.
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

// clusters draws a section by segmenting its display text into runs.
func (d *lineDrawing) clusters(section Line) {
	display := projectDisplay(section.String())
	appearance := spanCursor{spans: section, end: len(section[0].Text)}
	for at, cluster := range display.clusters() {
		d.cluster(display.text, at, cluster.Text, appearance.at(cluster.From))
	}
	d.drawRun()
}

// spans draws a separable section. Each tab-free piece of a span is exactly the
// run clusters would build there, and the grid's advance over it is the sum of
// the widths clusters would add.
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

// Tile repeats the line across row y of v, as a rule or divider does. Repetitions
// are anchored at column zero, so a view clipped on the left still shows each one
// where it falls. The last repetition is cut to the view's width rather than left to
// spill a wide cluster across its edge.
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
	// source owns appearance and link identity. Carrying one pointer per cluster
	// instead of copying a Style and string header keeps wrapping proportional to
	// the text model rather than to the size of its presentation vocabulary.
	source *Span
	width  int
	// at is where this cluster started in the line's text, so that a row can say
	// which part of the line it came from. A tab's expansion carries the tab's own
	// offset on every space it became.
	at int
	// size is how many bytes the cluster took, which is not len(cluster) for a tab
	// that became a space.
	size int
	// linked is false only for a tab expansion. A tab advances through empty cells;
	// unlike an ordinary space, those cells are not painted and therefore cannot be
	// part of a terminal hyperlink.
	linked bool
	// space marks a break opportunity. A tab is one, and is also the reason a
	// unit's width is not derivable from its cluster alone.
	space bool
	// adjacent means the cluster directly followed the previous unit's in one
	// segmented display text, so the two cannot join when drawn together again.
	adjacent bool
}

// VisibleText returns the text occupying cells when the line is drawn from
// column zero. Tabs contribute spaces. A standalone zero-width cluster has
// no cell, while marks within a visible cluster stay with their base.
func (l Line) VisibleText() string {
	var visible strings.Builder
	for u := range l.eachUnit() {
		if u.width > 0 {
			visible.WriteString(u.cluster)
		}
	}
	return visible.String()
}

// ExpandTabs returns a single display row with tabs expanded from column
// zero. Expanded spaces keep their style but carry no link. The returned
// spans are independent of the input, including when it has no tabs.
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

// sectionUnits yields the units of the section at offset in its line, expanding
// tabs from col, and returns the column after it and whether to continue.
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

// Wrapping and suffix composition keep a short window of display units.
// A unit borrows its span, so no source reference can survive reuse.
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

func line(units []unit) Line {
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

// Consecutive units share a row buffer. A non-adjacent pair can join after
// filtering or tab expansion, even if its style and link did not change.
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

// displayFilter decides, cluster by cluster in line order, which clusters reach a
// cell. Removing a control can leave a zero-width cluster against one that
// segmentation kept it apart from: a variation selector after a newline would
// turn the symbol before the newline into a wider emoji. Such a cluster shows
// nothing of its own, so it is removed with the control instead of being allowed
// to change its neighbor. Measurement is unaffected because it has no width.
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

// Display removes controls and malformed bytes while preserving independent
// boundaries and tabs. Its spans may share storage with the source; use Clone at
// ownership boundaries.
//
// It removes rather than replaces, which is where it parts company with [Printable]:
// that one normalizes text somebody will store and hands back a mark where invalid
// bytes were, and this one answers what was drawn, which is nothing.
func (l Line) Display() Line {
	// A line whose spans each keep every byte needs no segmentation to prove it,
	// which is every label and every line of ordinary text.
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

// StampLink converts source byte ranges to terminal columns so wide clusters
// and preceding tabs cannot shift a link onto unrelated text. The returned
// width lets the caller use those same columns for hit testing.
func StampLink(v grid.View, x, y int, s string, start, end int, url string) (col, width int) {
	if start < 0 || end > len(s) || start >= end {
		return 0, 0
	}
	col = ColumnOf(s, start)
	width = ColumnOf(s, end) - col
	v.Link(layout.Translate(x, col), y, width, url)
	return col, width
}
