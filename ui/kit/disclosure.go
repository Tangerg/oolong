package kit

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Disclosure shows a summary and, while Open, the details below it. A marker before the
// summary shows whether there are details and whether they are open. It is not part of the
// copied text. The caller controls Open.
type Disclosure struct {
	Theme   Theme
	Summary grid.Drawable
	// Details may be nil. The marker is then the theme's bullet, and Open has no effect.
	Details grid.Drawable
	Open    bool
}

var _ text.Projector = Disclosure{}

func (d Disclosure) HeightForWidth(width int) int { return d.block().HeightForWidth(width) }

func (d Disclosure) Draw(v grid.View) {
	width, height := v.Size()
	if width <= 0 || height <= 0 {
		return
	}
	d.block().Draw(v)
	marker, style := d.marker()
	text.Of(marker, style).Truncate(width, "").Draw(v, 0, 0)
}

func (d Disclosure) Rows(width int) []text.Row { return d.block().Rows(width) }

func (d Disclosure) opens() bool { return !grid.IsNilDrawable(d.Details) }

func (d Disclosure) expanded() bool { return d.Open && d.opens() }

func (d Disclosure) block() Stack {
	inset := d.inset()
	summary := Indent{Body: d.Summary, Left: inset}
	if !d.expanded() {
		return Stack{summary}
	}
	return Stack{summary, Indent{Body: d.Details, Left: inset}}
}

func (d Disclosure) marker() (string, grid.Style) {
	switch {
	case d.expanded():
		return d.Theme.Glyphs.Expanded, d.Theme.Accent
	case d.opens():
		return d.Theme.Glyphs.Collapsed, d.Theme.Muted
	default:
		return d.Theme.Glyphs.Bullet, d.Theme.Muted
	}
}

// inset has room for the widest marker, so that the summary does not move.
func (d Disclosure) inset() int {
	glyphs := &d.Theme.Glyphs
	widest := max(text.Width(glyphs.Expanded), text.Width(glyphs.Collapsed), text.Width(glyphs.Bullet))
	if widest == 0 {
		return 0
	}
	return layout.Sum(widest, 1)
}
