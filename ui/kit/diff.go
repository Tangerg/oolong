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

// Diff draws the hunks of [diff.Script.Hunks]. A copy can be changed independently.
type Diff struct {
	hunks   []diff.Hunk
	theme   Theme
	numbers bool
	wrapped memo[int, []diffRow]
}

var _ grid.Drawable = (*Diff)(nil)

type DiffConfig struct {
	Theme   Theme
	Hunks   []diff.Hunk
	Numbers bool
}

// NewDiff copies the hunks. It panics for an invalid line kind.
func NewDiff(config DiffConfig) *Diff {
	d := &Diff{
		theme:   config.Theme,
		numbers: config.Numbers,
	}
	d.SetHunks(config.Hunks)
	return d
}

// SetHunks replaces the hunks with a copy. It panics for an invalid line kind.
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

// Hunks returns a copy.
func (d *Diff) Hunks() []diff.Hunk {
	hunks := slices.Clone(d.hunks)
	for i := range hunks {
		hunks[i].Lines = slices.Clone(hunks[i].Lines)
	}
	return hunks
}

func (d *Diff) SetTheme(theme Theme) {
	d.theme = theme
	d.invalidate()
}

// SetNumbers shows or hides the line numbers of both texts.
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
			text.Of(d.theme.Glyphs.Ellipsis, d.theme.Subtle).Tile(v, y)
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
	// At zero width, report the height at one column. A height of zero would let the parent
	// hide the diff for good.
	width = max(width, 1)
	return d.wrapped.get(width, func() []diffRow { return d.rowsAt(width) })
}

func (d *Diff) rowsAt(width int) []diffRow {
	gutter := d.gutter(width)
	contentWidth := max(layout.Remaining(width, gutter.width()), 1)
	// Start a new slice, because a copy of this Diff can still use the old one.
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

// margin is the width of each of the two line numbers, or zero without them.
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

// diffContentFloor is the least width for the text beside line numbers. Below it the
// numbers are left out.
const diffContentFloor = 4

func (d *Diff) gutter(width int) diffGutter {
	gutter := diffGutter{}
	if width > 1 {
		gutter.showMark = true
		gutter.continuation = right(d.theme.Glyphs.Vertical.value, 1)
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

// DiffRow is a row computed elsewhere. Without a Line it is a heading or a note. The Old
// and New numbers of a Line are drawn as they are.
type DiffRow struct {
	Line *diff.Line
	Note string
}

// DiffCode turns rows into one block of code that can be searched and copied. It panics for
// an invalid line kind.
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
