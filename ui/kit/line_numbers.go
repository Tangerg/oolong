package kit

import (
	"strconv"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// LineNumbers is a [base.RowGutter] with the number of each source line. The further rows
// of a wrapped line get none.
type LineNumbers struct {
	Style grid.Style
	// First is the number of the first line. Zero means one.
	First int
	// Separator is drawn after the number.
	Separator string
	// Gap is the space after Separator. Zero means one column.
	Gap int
}

var _ base.RowGutter = LineNumbers{}

func (n LineNumbers) Width(lines int) int {
	last := layout.Sum(n.first(), layout.Remaining(lines, 1))
	return layout.Sum(decimalWidth(last), text.Width(n.Separator), n.gap())
}

func (n LineNumbers) Draw(view grid.View, rows []text.Row) {
	visible := view.Visible()
	if visible.Empty() {
		return
	}
	width, _ := view.Size()
	separator := text.Of(n.Separator, n.Style)
	digits := layout.Remaining(width, separator.Width(), n.gap())
	for y := visible.Min.Y; y < min(visible.Max.Y, len(rows)); y++ {
		row := rows[y]
		if row.SourceLine <= 0 || row.Joined {
			continue
		}
		value := layout.Sum(n.first(), row.SourceLine-1)
		number := decimal(value)
		padding := layout.Remaining(digits, len(number))
		for x := visible.Min.X; x < min(padding, visible.Max.X); x++ {
			view.Text(x, y, " ", n.Style)
		}
		view.Text(padding, y, number, n.Style)
		start := layout.Sum(padding, len(number))
		separator.Truncate(layout.Remaining(width, start), "").Draw(view, start, y)
	}
}

func (n LineNumbers) first() int { return max(n.First, 1) }

func (n LineNumbers) gap() int { return max(n.Gap, 1) }

func decimal(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func decimalWidth(n int) int { return len(decimal(max(n, 1))) }

func right(s string, width int) string {
	return strings.Repeat(" ", layout.Remaining(width, text.Width(s))) + s
}
