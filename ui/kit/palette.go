package kit

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Palette draws command candidates in the caller's ranking, with each field's matched
// characters picked out so a subsequence match shows why it was found.
type Palette struct {
	// Candidates are drawn in order. Appearance never reranks them.
	Candidates []base.Candidate
	Selected   int

	Theme  Theme
	Glyphs Glyphs
	// Empty is the row shown when nothing matched; the zero value says
	// "no matching command", since a blank list reads as a failure.
	Empty string
}

// marker is what sits in the first column of the selected row, with the same width
// held clear on every other row so the names stay in line.
func (p Palette) marker() string {
	if p.Glyphs.Marker == "" {
		return ""
	}
	return p.Glyphs.Marker + " "
}

func (p Palette) empty() string {
	if p.Empty == "" {
		return "no matching command"
	}
	return p.Empty
}

func (p Palette) HeightForWidth(int) int { return max(len(p.Candidates), 1) }

func (p Palette) Draw(v grid.View) {
	visible := v.Visible()
	if visible.Empty() {
		return
	}
	if len(p.Candidates) == 0 {
		Label{Text: p.empty(), Style: p.Theme.Muted, Ellipsis: p.Glyphs.Ellipsis}.Draw(v)
		return
	}

	mark := p.marker()
	marker := text.Width(mark)
	w, _ := v.Size()
	for y := visible.Min.Y; y < min(visible.Max.Y, len(p.Candidates)); y++ {
		candidate := p.Candidates[y]
		style := p.Theme.Text
		if y == p.Selected {
			style = p.Theme.Selection
			if mark != "" {
				text.Of(mark, style).Draw(v, 0, y)
			}
		}
		p.row(v, y, marker, w, candidate, style)
	}
}

const paletteDetailGap = 2

func (p Palette) row(v grid.View, y, x, w int, candidate base.Candidate, style grid.Style) {
	accent := style.Merge(p.Theme.Accent)
	name := text.Highlight(candidate.DisplayLabel(), candidate.LabelMatches, style, accent)
	x = layout.Sum(x, name.Draw(v, x, y))
	room := layout.Remaining(w, x, paletteDetailGap)
	if room == 0 || candidate.Detail == "" {
		return
	}
	detail := text.Highlight(candidate.Detail, candidate.DetailMatches, style.Merge(p.Theme.Muted), accent)
	detail.Truncate(room, p.Glyphs.Ellipsis).Draw(v, layout.Sum(x, paletteDetailGap), y)
}
