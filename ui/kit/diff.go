package kit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/diff"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Diff draws the hunks produced by [diff.Script.Hunks]. Its containing scene owns
// scrolling and input. Mutate hunks and appearance through Diff's methods so
// drawing and measurement use the same wrapped content. Copies detach their
// layout on the next layout or mutation.
type Diff struct {
	hunks        []diff.Hunk
	theme        Theme
	ellipsis     string
	continuation CellGlyph
	numbers      bool
	wrapped      memo[int, []diffRow]
}

var _ grid.Drawable = (*Diff)(nil)

// DiffConfig is the complete initial state of a [Diff]. Its zero value constructs
// an empty, unnumbered diff with the package's zero appearance.
type DiffConfig struct {
	Theme   Theme
	Glyphs  Glyphs
	Hunks   []diff.Hunk
	Numbers bool
}

// NewDiff returns a diff that owns a copy of config.Hunks.
// Invalid line kinds panic before retention so the component cannot preserve
// malformed changes for later measurement or drawing.
func NewDiff(config DiffConfig) *Diff {
	d := &Diff{
		theme:   config.Theme,
		numbers: config.Numbers,
	}
	d.SetGlyphs(config.Glyphs)
	d.SetHunks(config.Hunks)
	return d
}

// SetHunks replaces the parts of the change worth showing. The input and its text are
// copied, so changing or releasing the source cannot change or retain the component.
// Invalid line kinds panic before replacing the retained hunks or their layout.
func (d *Diff) SetHunks(hunks []diff.Hunk) {
	owned := slices.Clone(hunks)
	for i, hunk := range hunks {
		if err := hunk.Lines.Validate(); err != nil {
			panic(fmt.Errorf("kit: hunk %d: %w", i, err))
		}
		lines := make(diff.Script, len(hunk.Lines))
		for j, line := range hunk.Lines {
			line.Text = strings.Clone(line.Text)
			lines[j] = line
		}
		owned[i].Lines = lines
	}
	d.hunks = owned
	d.invalidate()
}

// Hunks returns independent slices. Their immutable text is already owned.
func (d *Diff) Hunks() []diff.Hunk {
	hunks := slices.Clone(d.hunks)
	for i := range hunks {
		hunks[i].Lines = slices.Clone(hunks[i].Lines)
	}
	return hunks
}

// SetTheme changes the look. A diff is the one place in an interface where colour
// carries meaning on its own, which is why the theme has three styles for it and
// nothing else uses them.
func (d *Diff) SetTheme(theme Theme) {
	d.theme = theme
	d.invalidate()
}

func (d *Diff) SetGlyphs(glyphs Glyphs) {
	d.ellipsis = glyphs.Ellipsis
	d.continuation = glyphs.Vertical
	d.invalidate()
}

// SetNumbers controls whether each line's number in both texts appears down the
// left. Without numbers only the marks remain, which is what a narrow pane has room
// for.
func (d *Diff) SetNumbers(show bool) {
	if d.numbers == show {
		return
	}
	d.numbers = show
	d.invalidate()
}

func (d *Diff) HeightForWidth(width int) int {
	return len(d.layout(width))
}

func (d *Diff) Draw(v grid.View) {
	visible := v.Visible()
	if visible.Empty() {
		return
	}
	width, _ := v.Size()
	rows := d.layout(width)
	for y := visible.Min.Y; y < min(visible.Max.Y, len(rows)); y++ {
		row := rows[y]
		if row.gap {
			text.Of(d.ellipsis, d.theme.Subtle).Tile(v, y)
			continue
		}
		d.line(v, y, width, row)
	}
}

type diffRow struct {
	kind          diff.Kind
	numbers, mark string
	content       text.Line
	gap           bool
}

func (d *Diff) layout(width int) []diffRow {
	// HeightForWidth(0) still answers the content's height, as other text measurers do. Draw
	// cannot paint a zero-width view, but pretending the content has no rows would
	// make a parent collapse it permanently.
	width = max(width, 1)
	return d.wrapped.get(width, func() []diffRow { return d.rowsAt(width) })
}

// rowsAt is one width's complete physical representation.
func (d *Diff) rowsAt(width int) []diffRow {
	gutter := d.gutter(width)
	contentWidth := max(layout.Remaining(width, gutter.width()), 1)
	// A completed layout is immutable. Starting a new one with independent storage
	// makes a Diff copied after HeightForWidth safe to change without clearing the original
	// value's still-valid presentation snapshot.
	var rows []diffRow
	for hunkIndex, hunk := range d.hunks {
		if hunkIndex > 0 {
			rows = append(rows, diffRow{gap: true})
		}
		for _, line := range hunk.Lines {
			style := d.style(line.Kind)
			wrapped := text.Of(line.Text, style).Wrap(contentWidth)
			for physical, content := range wrapped {
				row := diffRow{kind: line.Kind, content: content.Line}
				if physical == 0 {
					row.numbers, row.mark = gutter.margin.of(line), gutter.mark(line.Kind)
				} else {
					row.numbers, row.mark = gutter.margin.blank(), gutter.continuation
				}
				rows = append(rows, row)
			}
		}
	}
	return rows
}

func (d *Diff) invalidate() {
	d.wrapped = memo[int, []diffRow]{}
}

func (d *Diff) line(v grid.View, y, width int, row diffRow) {
	style := d.style(row.kind)
	v.Fill(grid.Area(0, y, width, 1), style)
	x := v.Text(0, y, row.numbers, style.Merge(d.theme.Subtle))
	markStyle := style
	if row.mark != row.kind.String() {
		markStyle = style.Merge(d.theme.Subtle)
	}
	x = layout.Sum(x, v.Text(x, y, row.mark, markStyle))
	row.content.Draw(v, x, y)
}

// margin is the column of line numbers down the left of a diff: how wide each of the
// two numbers is, or zero for a diff that does not draw them.
type margin struct{ each int }

func (m margin) width() int {
	if m.each == 0 {
		return 0
	}
	return 2*m.each + 2
}

func (m margin) blank() string { return strings.Repeat(" ", m.width()) }

func (d *Diff) margin() margin {
	if !d.numbers {
		return margin{}
	}
	widest := 1
	for _, hunk := range d.hunks {
		for _, line := range hunk.Lines {
			widest = max(widest, decimalWidth(line.Old), decimalWidth(line.New))
		}
	}
	return margin{each: widest}
}

// Separate number columns so additions and deletions cannot visually merge adjacent numbers.
func (m margin) of(line diff.Line) string {
	if m.each == 0 {
		return ""
	}
	return right(decimal(line.Old), m.each) + " " + right(decimal(line.New), m.each) + " "
}

type diffGutter struct {
	margin       margin
	showMark     bool
	continuation string
}

// diffContentFloor is the least room worth preserving beside line numbers. Below
// it the numbers yield to the changed text; the colour and mark still say what the
// row is, while a one-column body would say almost nothing at a glance.
const diffContentFloor = 4

func (d *Diff) gutter(width int) diffGutter {
	gutter := diffGutter{}
	if width > 1 {
		gutter.showMark = true
		gutter.continuation = right(d.continuation.value, 1)
	}
	if numbers := d.margin(); d.numbers && width >= numbers.width()+1+diffContentFloor {
		gutter.margin = numbers
	}
	return gutter
}

func (g diffGutter) width() int {
	width := g.margin.width()
	if g.showMark {
		width++
	}
	return width
}

func (g diffGutter) mark(kind diff.Kind) string {
	if !g.showMark {
		return ""
	}
	return kind.String()
}

// DiffRow represents a precomputed review row. A nil line is a heading or
// annotation. Old and New on a line are authoritative even for partial hunks.
type DiffRow struct {
	Line *diff.Line
	Note string
}

// DiffCode projects precomputed rows into one searchable, copyable code block.
// It panics on invalid line kinds, just like NewDiff.
func DiffCode(theme Theme, rows []DiffRow) *Code {
	d := Diff{theme: theme}
	var numbers margin
	for _, row := range rows {
		if l := row.Line; l != nil {
			numbers.each = max(numbers.each, decimalWidth(l.Old), decimalWidth(l.New))
		}
	}
	lines := make([]text.Line, 0, len(rows))
	for _, row := range rows {
		if row.Line == nil {
			lines = append(lines, text.Of(row.Note, theme.Subtle))
			continue
		}
		l := *row.Line
		lines = append(lines, text.Line{{Text: numbers.of(l), Style: theme.Subtle}, {Text: l.String(), Style: d.style(l.Kind)}})
	}
	return NewCode(lines)
}

func (d *Diff) style(kind diff.Kind) grid.Style {
	switch kind {
	case diff.Added:
		return d.theme.Added
	case diff.Removed:
		return d.theme.Removed
	default:
		return d.theme.Context
	}
}
