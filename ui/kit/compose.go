package kit

import (
	"slices"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Stack draws blocks below one another at its full width. Nil takes no rows. A block
// without a text projection counts as blank rows when the text is copied.
type Stack []grid.Drawable

// Indent draws Body shifted right by Left columns. Body keeps at least one column and is
// clipped if there is no room for it. A negative Left counts as zero.
type Indent struct {
	Body grid.Drawable
	Left int
	// Rule is drawn in RuleStyle in the first column of the indent, beside every row of
	// Body. It is not part of the copied text.
	Rule      CellGlyph
	RuleStyle grid.Style
}

// Gap is a number of blank rows.
type Gap int

// Framed draws Body inside Box as one block. The frame is not part of the copied text. Body
// keeps at least one column, as in [Indent].
type Framed struct {
	Box  Box
	Body grid.Drawable
}

var (
	_ text.Projector = Stack(nil)
	_ text.Projector = Indent{}
	_ text.Projector = Gap(0)
	_ text.Projector = Framed{}
)

func (s Stack) HeightForWidth(width int) int {
	total := 0
	for _, block := range s {
		total = layout.Sum(total, blockRows(block, width))
	}
	return total
}

func (s Stack) Draw(v grid.View) {
	visible := v.Visible()
	if visible.Empty() {
		return
	}
	width, _ := v.Size()
	top := 0
	for _, block := range s {
		if top >= visible.Max.Y {
			return
		}
		rows := blockRows(block, width)
		if rows > 0 && layout.Sum(top, rows) > visible.Min.Y {
			block.Draw(v.Sub(grid.Area(0, top, width, rows)))
		}
		top = layout.Sum(top, rows)
	}
}

func (s Stack) Rows(width int) []text.Row {
	out := make([]text.Row, 0, s.HeightForWidth(width))
	for _, block := range s {
		out = append(out, projectedRows(block, width)...)
	}
	return out
}

func (i Indent) HeightForWidth(width int) int { return blockRows(i.Body, i.bodyWidth(width)) }

func (i Indent) Draw(v grid.View) {
	width, height := v.Size()
	if grid.IsNilDrawable(i.Body) || width <= 0 || height <= 0 {
		return
	}
	i.Body.Draw(v.Sub(grid.Area(max(i.Left, 0), 0, i.bodyWidth(width), height)))
	if i.Rule.value == "" || i.Left <= 0 {
		return
	}
	visible := v.Visible()
	for y := visible.Min.Y; y < min(visible.Max.Y, i.HeightForWidth(width)); y++ {
		v.Text(0, y, i.Rule.value, i.RuleStyle)
	}
}

func (i Indent) Rows(width int) []text.Row {
	rows := projectedRows(i.Body, i.bodyWidth(width))
	for at := range rows {
		rows[at].Offset = layout.Sum(rows[at].Offset, i.Left)
	}
	return rows
}

func (i Indent) bodyWidth(width int) int { return max(layout.Remaining(width, i.Left), 1) }

func (f Framed) HeightForWidth(width int) int {
	insets := f.Box.insets()
	return layout.Sum(f.interior(insets).HeightForWidth(layout.Remaining(width, insets.Right)), insets.Top, insets.Bottom)
}

// Draw panics for an invalid title or footer alignment, and then nothing has been drawn.
func (f Framed) Draw(v grid.View) {
	interior := f.Box.Draw(v)
	if !grid.IsNilDrawable(f.Body) && !interior.Empty() {
		f.Body.Draw(interior)
	}
}

func (f Framed) Rows(width int) []text.Row {
	insets := f.Box.insets()
	body := f.interior(insets).Rows(layout.Remaining(width, insets.Right))
	return slices.Concat(make([]text.Row, max(insets.Top, 0)), body, make([]text.Row, max(insets.Bottom, 0)))
}

// interior leaves out only the left edge. The caller takes the right one off the width, so
// that Body gets exactly the columns that [Box.Draw] gives it.
func (f Framed) interior(insets layout.Inset) Indent { return Indent{Body: f.Body, Left: insets.Left} }

func (g Gap) HeightForWidth(int) int { return max(int(g), 0) }

func (Gap) Draw(grid.View) {}

func (g Gap) Rows(int) []text.Row { return make([]text.Row, g.HeightForWidth(0)) }

func blockRows(block grid.Drawable, width int) int {
	if grid.IsNilDrawable(block) {
		return 0
	}
	return max(block.HeightForWidth(width), 0)
}

// projectedRows returns as many rows as the block draws, blank ones if it projects no text.
func projectedRows(block grid.Drawable, width int) []text.Row {
	return text.ProjectedRows(block, width, blockRows(block, width))
}
