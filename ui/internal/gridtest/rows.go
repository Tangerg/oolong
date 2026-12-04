// Package gridtest inspects cell content with visible placeholders for unwritten columns.
package gridtest

import (
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
)

type reader interface {
	CellAt(x, y int) (grid.Cell, bool)
}

func CellAt(r reader, x, y int) grid.Cell {
	cell, ok := r.CellAt(x, y)
	if !ok {
		panic("test read outside grid")
	}
	return cell
}

// Row distinguishes an unwritten cell from a painted space and skips wide-cell continuations.
func Row(s *grid.Surface, y int) string {
	width, _ := s.Size()
	var b strings.Builder
	for x := range width {
		cell := CellAt(s, x, y)
		switch {
		case cell.Width() == 0:
		case cell.Content() == "":
			b.WriteByte('.')
		default:
			b.WriteString(cell.Content())
		}
	}
	return b.String()
}

func Paint(w, h int, draw func(grid.View)) []string {
	s := grid.NewSurface(w, h)
	draw(s.View())
	rows := make([]string, h)
	for y := range rows {
		rows[y] = Row(s, y)
	}
	return rows
}

func RequireRows(tb testing.TB, got, want []string) {
	tb.Helper()
	if !slices.Equal(got, want) {
		tb.Fatalf("drawn %d rows:\n%q\nwant %d rows:\n%q", len(got), got, len(want), want)
	}
}
