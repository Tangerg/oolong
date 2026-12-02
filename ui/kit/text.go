package kit

import (
	"iter"
	"net/url"
	"sort"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/link"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Label is one line of text that does not wrap.
//
// Text too wide for its space is truncated rather than folded, because a label is
// used where exactly one row is available — a header, a status field, a table cell —
// and a label that grew to two rows would push whatever is below it off the screen.
type Label struct {
	Text  string
	Style grid.Style
	Align layout.Align
	// Ellipsis marks a truncation. Empty means truncate silently, which is right for
	// a value the user can see in full elsewhere and wrong for prose.
	Ellipsis string
}

func (l Label) HeightForWidth(int) int { return 1 }

// Draw panics for invalid Align before changing cells, even for an empty view,
// so clipping cannot hide malformed appearance.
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

// Rows projects the complete text where Draw aligns it, so a label composed into a
// selectable block copies as itself, and truncation at a narrow width cannot change
// which text a selection names. It panics for invalid Align, like Draw.
func (l Label) Rows(width int) []text.Row {
	if err := l.Align.Validate(); err != nil {
		panic(err)
	}
	full := text.Of(l.Text, l.Style).Display()
	shown := full.Truncate(max(width, 0), l.Ellipsis)
	return []text.Row{{Content: full, Offset: l.Align.Offset(max(width, 0), shown.Width())}}
}

// Paragraph is text that wraps to the width it is given.
//
// Publication and viewport layout share the drawing wrap so they reserve the
// same rows that the reader will see.
// Copies detach their private wrap on the next layout or text change.
// Text and link-policy changes prepare detection before publishing their results.
// A detection panic preserves the previous text, links and policy. Detection
// callbacks cannot reenter SetText or SetLinks on the same paragraph.
type Paragraph struct {
	// lines are private because every mutation must invalidate wrapped. Exposing them
	// made it possible to change the text while its cached rows still described the
	// old value.
	lines []text.Line
	// Indent is held clear on the left of every row, including continuations, so a
	// wrapped paragraph reads as one block rather than as several.
	Indent int
	// Zero leaves the paragraph uncapped.
	MaxRows int
	// Empty truncates silently. The caller supplies its resolved Glyphs.Ellipsis
	// so a paragraph cannot choose a competing terminal character policy.
	Ellipsis   string
	linkConfig LinkConfig
	links      []detectedLinks
	detecting  bool

	// Measurement and drawing share one wrap so their source-row coordinates remain consistent.
	wrap memo[wrapLayout, []row]
}

type wrapLayout struct {
	room, maxRows int
	ellipsis      string
}

// LinkConfig says which destinations a [Paragraph] detects.
//
// Enabled finds URLs and file paths. Exists additionally decides whether ambiguous
// bare names such as "main.go" are files; nil leaves those names as prose. The
// callback runs only from [Paragraph.SetLinks] and [Paragraph.SetText], never from
// HeightForWidth, Draw or [Paragraph.LinkAt], so it may consult the filesystem without
// turning frame projection into I/O.
// It may read the paragraph's last complete state, but cannot call SetText or
// SetLinks on that paragraph while detection is running; doing so panics.
//
// The zero value disables detection.
type LinkConfig struct {
	Enabled bool
	Exists  func(path string) bool
}

var _ base.Block = (*Paragraph)(nil)

// row is a wrapped row and which of the paragraph's lines it came from.
//
// The index is what makes a link that wrapped still one link. Detection runs on the
// logical line, because a URL split across two rows is not two URLs — reading each
// row on its own would find a truncated address on the first and nothing on the
// second, and a hyperlink to the wrong page is worse than no hyperlink.
type row struct {
	text.Wrapped
	line int
	// elided says the row ends in an ellipsis standing for everything a row cap
	// dropped after it, so it no longer draws the text its byte range describes.
	//
	// It is a flag rather than an erased range because the range answers two
	// questions. Links must not be stamped from it — a hyperlink over "…" is worse
	// than none — but the break above the row is still a real break, and what the
	// wrap swallowed there is still what a copy of these rows has to put back.
	// Erasing the range answered the first and silently lost the second, so copying
	// a capped paragraph ran its last two words together.
	elided bool
}

// NewParagraph owns plain text without invoking link detection, so a presentation
// memo can construct it without acquiring semantic callbacks. SetLinks enables
// detection explicitly; cloned lines cannot retain a caller's larger allocation.
func NewParagraph(s string, style grid.Style) *Paragraph {
	return &Paragraph{lines: text.CloneLines(linesOf(s, style))}
}

// SetText replaces the logical lines. Paragraph copies lines and their spans; the
// caller may reuse or change its input after this returns.
// A link-detection panic leaves the previous text and its projections intact.
// Calling SetText from this paragraph's detection callback panics before changing it.
func (p *Paragraph) SetText(lines []text.Line) {
	p.requireIdle()
	lines = text.CloneLines(lines)
	links := p.detectLinks(lines, p.linkConfig)
	p.lines, p.links = lines, links
	// A memo is an immutable snapshot. Dropping it rather than clearing and reusing
	// its storage keeps a Paragraph copied after layout from modifying the original
	// paragraph's still-valid rows.
	p.wrap = memo[wrapLayout, []row]{}
}

// SetLinks replaces link-detection policy and detects the current logical lines.
// Detection belongs to this explicit semantic operation rather than layout: changing
// terminal width can then reflow and draw the paragraph without repeating a caller's
// filesystem work or any other effect hidden behind Exists.
// A detection panic leaves the previous policy and links intact. Calling SetLinks
// from this paragraph's detection callback panics before changing it.
func (p *Paragraph) SetLinks(config LinkConfig) {
	p.requireIdle()
	links := p.detectLinks(p.lines, config)
	p.linkConfig, p.links = config, links
}

// Lines returns a deep copy of the paragraph's logical lines.
func (p *Paragraph) Lines() []text.Line {
	return text.CloneLines(p.lines)
}

// HeightForWidth is how many rows the paragraph needs at this width. A width no larger
// than Indent is measured with one text column: there is nothing to draw yet, but
// reporting no content would let a parent collapse the paragraph permanently.
func (p *Paragraph) HeightForWidth(width int) int { return len(p.rows(width)) }

func (p *Paragraph) Draw(v grid.View) {
	if v.Empty() {
		return
	}
	w, _ := v.Size()
	rows := p.rows(w)
	visible := v.Visible()
	first := min(max(visible.Min.Y, 0), len(rows))
	last := min(max(visible.Max.Y, first), len(rows))
	for y := first; y < last; y++ {
		r := rows[y]
		r.Draw(v, p.Indent, y)
		for placed := range p.linksOn(r) {
			v.Link(placed.from, y, placed.to-placed.from, hyperlinkTarget(placed.destination))
		}
	}
}

// The serialized detection input is immutable beside its logical line, so each
// physical row can locate tabs without reconstructing the entire source. Geometry
// still belongs to the paragraph's styled lines and their grapheme boundaries.
type detectedLinks struct {
	serialized   string
	destinations link.Links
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
		whole := line.String()
		if found := link.Detect(whole, config.Exists); len(found) > 0 {
			links[i] = detectedLinks{serialized: whole, destinations: found}
		}
	}
	return links
}

type placedLink struct {
	destination link.Link
	from, to    int
}

// Painting and hit testing consume the same half-open range of display columns.
func (p *Paragraph) linksOn(r row) iter.Seq[placedLink] {
	return func(yield func(placedLink) bool) {
		if r.elided || r.From == r.To || len(p.links) == 0 {
			return
		}
		line := p.links[r.line]
		first := sort.Search(len(line.destinations), func(i int) bool { return line.destinations[i].End > r.From })
		links := line.destinations[first:]
		if len(links) == 0 || links[0].Start >= r.To {
			return
		}
		base := r.From
		if strings.IndexByte(line.serialized[r.From:r.To], '\t') >= 0 {
			// Wrapping expands tabs relative to the preceding logical tab stop.
			base = strings.LastIndexByte(line.serialized[:r.From], '\t') + 1
		}
		source := p.lines[r.line].Slice(base, r.To)
		origin := source.ColumnOf(r.From - base)
		for _, destination := range links {
			if destination.Start >= r.To {
				break
			}
			first := max(destination.Start, r.From) - base
			last := min(destination.End, r.To) - base
			from := layout.Translate(p.Indent, source.ColumnOf(first)-origin)
			to := layout.Translate(p.Indent, source.ColumnOf(last)-origin)
			if !yield(placedLink{destination: destination, from: from, to: to}) {
				break
			}
		}
	}
}

// hyperlinkTarget is the presentation policy for terminal cells. Link detection
// remains independent of OSC 8; this appearance layer decides which destinations
// are safe to stamp onto a frame.
func hyperlinkTarget(l link.Link) string {
	if l.Kind == link.URL {
		return l.Target
	}
	if strings.HasPrefix(l.Target, "/") {
		return (&url.URL{Scheme: "file", Path: l.Target}).String()
	}
	return ""
}

// Rows is what the paragraph says, one entry per drawn row, so a selection over it
// can be copied.
//
// Each row carries what the wrap consumed at the break above it, which is why the
// wrap records where every row came from. Between words it swallowed a space, and
// splitting a word too long for the row swallowed nothing; neither is recoverable
// from the rows afterwards, and guessing wrong either runs two words together or
// breaks a word in half.
func (p *Paragraph) Rows(width int) []text.Row {
	rows := p.rows(width)
	return p.projectRows(rows, 0, len(rows))
}

// textRows projects only [first,last) from the cached wrap. Code uses it for a
// clipped gutter so a small viewport does not allocate public rows for hidden text.
func (p *Paragraph) textRows(width, first, last int) []text.Row {
	rows := p.rows(width)
	return p.projectRows(rows, first, last)
}

func (p *Paragraph) projectRows(rows []row, first, last int) []text.Row {
	first = min(max(first, 0), len(rows))
	last = min(max(last, first), len(rows))
	out := make([]text.Row, 0, last-first)
	prevLine := -1
	if first > 0 {
		prevLine = rows[first-1].line
	}
	for _, r := range rows[first:last] {
		row := text.Row{
			Content: r.Line.Clone(), Offset: p.Indent, SourceLine: r.line + 1, Joined: r.Joined,
		}
		if r.Joined && r.line == prevLine {
			row.Gap = r.Gap
		}
		out = append(out, row)
		prevLine = r.line
	}
	return out
}

// LinkAt is the complete destination at a position when the paragraph is laid out at
// width, and whether there is one. File line and column information is retained
// rather than flattened into the target string.
//
// Width is explicit because a passive Block has no committed routing lifecycle. The
// answer is a pure projection of the same wrapped rows Draw uses, so measuring or
// drawing cannot publish hidden hit-test state.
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

// Preserve source-line identity through wrapping so byte ranges remain meaningful.
func (p *Paragraph) rows(width int) []row {
	// Measurement still needs a truthful height before a parent has assigned any
	// width. A zero answer would let that parent collapse the paragraph permanently,
	// so text follows the same rule here as Entry, Diff and Markdown: lay it out at
	// one column even when the eventual view has no drawable interior.
	room := max(layout.Remaining(width, p.Indent), 1)
	return *p.wrap.get(wrapLayout{room: room, maxRows: p.MaxRows, ellipsis: p.Ellipsis}, func() []row { return p.wrapAt(room) })
}

func (p *Paragraph) wrapAt(room int) []row {
	var rows []row
	for i, line := range p.lines {
		wrapped := line.Wrap(room)
		for j, part := range wrapped {
			rows = append(rows, row{Wrapped: part, line: i})
			if len(rows) == p.MaxRows {
				if j+1 < len(wrapped) || i+1 < len(p.lines) {
					last := &rows[len(rows)-1]
					last.Line = last.Line.WithSuffix(room, p.Ellipsis)
					last.elided = true
				}
				return rows
			}
		}
	}
	return rows
}

func linesOf(s string, style grid.Style) []text.Line {
	var lines []text.Line
	for line := range strings.SplitSeq(s, "\n") {
		lines = append(lines, text.Of(line, style))
	}
	return lines
}
