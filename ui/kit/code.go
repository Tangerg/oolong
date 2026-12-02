package kit

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Code is a passive block of styled source text.
//
// Styling is supplied as [text.Line] values, which keeps syntax choice and the
// optional highlight module outside the component dependency graph. Code owns only
// the assembly every caller otherwise repeats: wrapping, optional line numbers and
// copying. Interaction stays with the containing scene rather than the finished block.
type Code struct {
	// Gutter draws beside the source. Nil gives every column to the code.
	Gutter base.RowGutter
	body   Paragraph
}

var (
	_ base.Block     = (*Code)(nil)
	_ text.Projector = (*Code)(nil)
)

// NewCode returns a code block that owns a copy of lines.
func NewCode(lines []text.Line) *Code {
	c := &Code{}
	c.SetText(lines)
	return c
}

// SetText replaces the source lines. The input is copied.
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

// Rows returns the meaningful source text, with offsets aligned past its gutter.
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
