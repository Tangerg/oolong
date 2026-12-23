package kit

import (
	"iter"
	"slices"
	"sort"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/link"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Label is one line of text. It is truncated and never wraps.
type Label struct {
	Text  string
	Style grid.Style
	Align layout.Align
	// Ellipsis marks a truncated text. If it is empty, the text is cut off.
	Ellipsis string
}

func (l Label) HeightForWidth(int) int { return 1 }

// Draw panics for an invalid Align.
func (l Label) Draw(v grid.View) {
	if err := l.Align.Validate(); err != nil {
		panic(err)
	}
	w, h := v.Size()
	if w <= 0 || h <= 0 {
		return
	}
	shown := text.Of(l.Text, l.Style).Truncate(w, l.Ellipsis)
	shown.Draw(v, l.Align.Offset(w, shown.Width()), 0)
}

// Rows returns the whole text even where Draw truncates it. It panics for an invalid Align.
func (l Label) Rows(width int) []text.Row {
	if err := l.Align.Validate(); err != nil {
		panic(err)
	}
	full := text.Of(l.Text, l.Style).Display()
	shown := full.Truncate(max(width, 0), l.Ellipsis)
	return []text.Row{{Content: full, Offset: l.Align.Offset(max(width, 0), shown.Width())}}
}

// Paragraph is text that wraps and can have links. A copy can be changed independently.
type Paragraph struct {
	lines []text.Line
	// Indent is kept free on the left of every row.
	Indent int
	// MaxRows limits the rows. Zero means no limit.
	MaxRows int
	// Ellipsis marks text cut by MaxRows. If it is empty, the text is cut off without a
	// mark.
	Ellipsis   string
	linkConfig LinkConfig
	links      []detectedLinks
	detecting  bool

	wrap memo[wrapLayout, []row]
}

type wrapLayout struct {
	room, maxRows int
	ellipsis      string
}

// LinkConfig says what a [Paragraph] turns into links. Enabled finds URLs and paths. Exists
// decides whether a bare name such as "main.go" is a file, and nil leaves such names as
// text. It runs only in [Paragraph.SetText] and [Paragraph.SetLinks], so it may read the
// disk, but it must not call them.
type LinkConfig struct {
	Enabled bool
	Exists  func(path string) bool
}

var _ grid.Drawable = (*Paragraph)(nil)

// row is a wrapped row with the line it came from. Links are found in whole lines, because
// only there a wrapped URL is complete.
type row struct {
	text.Wrapped
	line int
	// elided is set if the row ends in an ellipsis for rows left out by MaxRows. Its byte
	// range still tells what the break above it consumed, but no link may be drawn from it.
	elided bool
}

// NewParagraph does not look for links. Call [Paragraph.SetLinks] for that.
func NewParagraph(s string, style grid.Style) *Paragraph {
	p := &Paragraph{}
	for line := range text.LogicalLines(s) {
		p.lines = append(p.lines, text.Of(strings.Clone(line), style))
	}
	return p
}

// SetText replaces the text with a copy. If Exists in [LinkConfig] panics, nothing has
// changed. Calling SetText from Exists panics.
func (p *Paragraph) SetText(lines []text.Line) {
	p.requireIdle()
	lines = text.CloneLines(lines)
	links := p.detectLinks(lines, p.linkConfig)
	p.lines, p.links = lines, links
	// Drop the memo instead of changing it, because a copy of the paragraph can share it.
	p.wrap = memo[wrapLayout, []row]{}
}

// SetLinks finds links in the present text and in every later one. If Exists panics,
// nothing has changed. Calling SetLinks from Exists panics.
func (p *Paragraph) SetLinks(config LinkConfig) {
	p.requireIdle()
	links := p.detectLinks(p.lines, config)
	p.linkConfig, p.links = config, links
}

// Lines returns a copy.
func (p *Paragraph) Lines() []text.Line {
	lines := slices.Clone(p.lines)
	for i, line := range lines {
		lines[i] = slices.Clone(line)
	}
	return lines
}

// HeightForWidth measures at least one column of text, so that a parent without a width yet
// does not hide the paragraph for good.
func (p *Paragraph) HeightForWidth(width int) int { return len(p.rows(width)) }

func (p *Paragraph) Draw(v grid.View) {
	visible := v.Visible()
	if visible.Empty() {
		return
	}
	w, _ := v.Size()
	rows := p.rows(w)
	for y := visible.Min.Y; y < min(visible.Max.Y, len(rows)); y++ {
		r := rows[y]
		r.Draw(v, p.Indent, y)
		for placed := range p.linksOn(r) {
			v.Link(placed.from, y, placed.to-placed.from, hyperlinkTarget(placed.destination))
		}
	}
}

// detectedLinks are the links of one line with their byte offsets. columns has the first
// and the last column of each in the line before wrapping.
type detectedLinks struct {
	destinations link.Links
	columns      []int
}

func (p *Paragraph) requireIdle() {
	if p.detecting {
		panic("kit: paragraph input mutation during link detection")
	}
}

func (p *Paragraph) detectLinks(lines []text.Line, config LinkConfig) []detectedLinks {
	if !config.Enabled || len(lines) == 0 {
		return nil
	}
	p.detecting = true
	defer func() { p.detecting = false }()
	links := make([]detectedLinks, len(lines))
	for i, line := range lines {
		found := link.Detect(line.String(), config.Exists)
		if len(found) == 0 {
			continue
		}
		columns := make([]int, 0, 2*len(found))
		for _, destination := range found {
			columns = append(columns, destination.Start, destination.End)
		}
		line.MapColumns(columns)
		links[i] = detectedLinks{destinations: found, columns: columns}
	}
	return links
}

type placedLink struct {
	destination link.Link
	from, to    int
}

func (p *Paragraph) linksOn(r row) iter.Seq[placedLink] {
	return func(yield func(placedLink) bool) {
		if r.elided || len(p.links) == 0 {
			return
		}
		line := &p.links[r.line]
		first := sort.Search(len(line.destinations), func(i int) bool { return line.destinations[i].End > r.From })
		for i := first; i < len(line.destinations); i++ {
			destination := line.destinations[i]
			if destination.Start >= r.To {
				break
			}
			from := max(0, line.columns[2*i]-r.Column)
			to := line.columns[2*i+1] - r.Column
			if destination.End > r.To {
				to = r.Width()
			}
			if !yield(placedLink{destination: destination, from: layout.Translate(p.Indent, from), to: layout.Translate(p.Indent, to)}) {
				break
			}
		}
	}
}

// hyperlinkTarget returns nothing for a path without a file URI, such as a relative one.
func hyperlinkTarget(l link.Link) string {
	if l.Kind == link.URL {
		return l.Target
	}
	target, _ := link.FileURI("", l.Target)
	return target
}

// Rows returns the text of each row and what the break above it consumed, so that copying
// restores the original text.
func (p *Paragraph) Rows(width int) []text.Row {
	rows := p.projectRows(p.rows(width))
	for i := range rows {
		rows[i].Content = slices.Clone(rows[i].Content)
	}
	return rows
}

// projectRows shares the content with the wrap, so a gutter must not keep it.
func (p *Paragraph) projectRows(rows []row) []text.Row {
	out := make([]text.Row, len(rows))
	for i, r := range rows {
		out[i] = text.Row{
			Content: r.Line, Offset: p.Indent, SourceLine: r.line + 1, Joined: r.Joined, Gap: r.Gap,
		}
	}
	return out
}

// LinkAt returns the whole link at a position of the paragraph laid out at width.
func (p *Paragraph) LinkAt(x, y, width int) (link.Link, bool) {
	if x < max(0, p.Indent) || x >= width || y < 0 {
		return link.Link{}, false
	}
	rows := p.rows(width)
	if y >= len(rows) {
		return link.Link{}, false
	}
	for placed := range p.linksOn(rows[y]) {
		if x >= placed.from && x < placed.to {
			return placed.destination, true
		}
	}
	return link.Link{}, false
}

func (p *Paragraph) rows(width int) []row {
	room := max(layout.Remaining(width, p.Indent), 1)
	return p.wrap.get(wrapLayout{room: room, maxRows: p.MaxRows, ellipsis: p.Ellipsis}, func() []row { return p.wrapAt(room) })
}

func (p *Paragraph) wrapAt(room int) []row {
	var rows []row
	for i, line := range p.lines {
		wrapped, hidden := line.WrapLimit(room, layout.Remaining(p.MaxRows, len(rows)))
		for _, part := range wrapped {
			rows = append(rows, row{Wrapped: part, line: i})
		}
		if len(rows) == p.MaxRows {
			if hidden || i+1 < len(p.lines) {
				last := &rows[len(rows)-1]
				last.Line = last.Line.WithSuffix(room, p.Ellipsis)
				last.elided = true
			}
			return rows
		}
	}
	return rows
}
