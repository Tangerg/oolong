package kit

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Palette draws matched commands in the caller's ranking, with each name's matched
// characters picked out so a subsequence match shows why it was found.
type Palette struct {
	// Found is drawn in order; appearance never reranks it.
	Found    []base.Found
	Selected int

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

func (p Palette) HeightForWidth(int) int { return max(len(p.Found), 1) }

func (p Palette) Draw(v grid.View) {
	if v.Empty() {
		return
	}
	w, h := v.Size()
	if w <= 0 || h <= 0 {
		return
	}
	if len(p.Found) == 0 {
		Label{Text: p.empty(), Style: p.Theme.Muted, Ellipsis: p.Glyphs.Ellipsis}.Draw(v)
		return
	}

	mark := p.marker()
	marker := max(text.Width(mark), 0)
	visible := v.Visible()
	first := min(max(visible.Min.Y, 0), len(p.Found))
	last := min(max(visible.Max.Y, first), min(len(p.Found), h))
	for y := first; y < last; y++ {
		found := p.Found[y]
		style := p.Theme.Text
		if y == p.Selected {
			style = p.Theme.Selection
			if mark != "" {
				text.Of(mark, style).Draw(v, 0, y)
			}
		}
		p.row(v, y, marker, w, found, style)
	}
}

const paletteDetailGap = 2

func (p Palette) row(v grid.View, y, x, w int, found base.Found, style grid.Style) {
	name := text.Highlight(found.Command.Name, found.At, style, style.Merge(p.Theme.Accent))
	x = layout.Sum(x, name.Draw(v, x, y))

	if found.Command.Title == "" || layout.Sum(x, paletteDetailGap) >= w {
		return
	}
	x = layout.Sum(x, paletteDetailGap)
	Label{Text: found.Command.Title, Style: style.Merge(p.Theme.Muted), Ellipsis: p.Glyphs.Ellipsis}.
		Draw(v.Sub(grid.Area(x, y, layout.Remaining(w, x), 1)))
}
