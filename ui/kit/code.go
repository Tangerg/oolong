package kit

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Code is a block of styled source lines with an optional gutter. Long lines wrap.
type Code struct {
	// Gutter is drawn beside the source. Nil draws none.
	Gutter base.RowGutter
	body   Paragraph
}

var (
	_ grid.Drawable  = (*Code)(nil)
	_ text.Projector = (*Code)(nil)
)

// NewCode copies lines.
func NewCode(lines []text.Line) *Code {
	c := &Code{}
	c.SetText(lines)
	return c
}

// SetText copies lines.
func (c *Code) SetText(lines []text.Line) { c.body.SetText(lines) }

// Lines returns a copy of the source lines.
func (c *Code) Lines() []text.Line {
	return c.body.Lines()
}

func (c *Code) HeightForWidth(width int) int {
	_, body := c.columns(width)
	return c.body.HeightForWidth(body)
}

func (c *Code) Draw(view grid.View) {
	visible := view.Visible()
	if visible.Empty() {
		return
	}
	width, height := view.Size()
	gutter, body := c.columns(width)
	if gutter > 0 {
		rows := c.body.rows(body)
		first, last := min(visible.Min.Y, len(rows)), min(visible.Max.Y, len(rows))
		c.Gutter.Draw(view.Sub(grid.Area(0, visible.Min.Y, gutter, visible.Dy())), c.body.projectRows(rows[first:last]))
	}
	c.body.Draw(view.Sub(grid.Area(gutter, 0, body, height)))
}

// Rows returns the source without the gutter, but offset by its width.
func (c *Code) Rows(width int) []text.Row {
	gutter, body := c.columns(width)
	rows := c.body.Rows(body)
	for i := range rows {
		rows[i].Offset = layout.Sum(rows[i].Offset, gutter)
	}
	return rows
}

func (c *Code) columns(width int) (gutter, body int) {
	width = max(width, 0)
	if c.Gutter != nil {
		gutter = min(max(c.Gutter.Width(len(c.body.lines)), 0), width)
	}
	return gutter, width - gutter
}
