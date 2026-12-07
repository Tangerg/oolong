package kit_test

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

type codeGutter struct {
	width   int
	painted int
	rows    []text.Row
}

func (g *codeGutter) Width(int) int { return g.width }

// Draw keeps its own copies: a gutter borrows its rows only for the call.
func (g *codeGutter) Draw(view grid.View, rows []text.Row) {
	g.painted, _ = view.Size()
	g.rows = slices.Clone(rows)
	for i := range g.rows {
		g.rows[i].Content = g.rows[i].Content.Clone()
	}
}

func TestCodeRowsStartAtThePaintedGutterEdge(t *testing.T) {
	code := kit.NewCode([]text.Line{text.Of("abc", grid.Style{})})
	gutter := &codeGutter{width: 3}
	code.Gutter = gutter
	for _, width := range []int{1, 2, 3, 5} {
		code.Draw(grid.NewSurface(width, 3).View())
		rows := code.Rows(width)
		if height := code.HeightForWidth(width); len(rows) == 0 || len(rows) != height {
			t.Fatalf("width %d: projected %d rows, measured %d", width, len(rows), height)
		}
		if rows[0].Offset != gutter.painted {
			t.Fatalf("width %d: offset %d, painted gutter %d", width, rows[0].Offset, gutter.painted)
		}
	}
}

func TestCodeGutterReceivesTheVisibleContinuation(t *testing.T) {
	code := kit.NewCode([]text.Line{text.Of("ab   cd", grid.Style{})})
	gutter := &codeGutter{width: 1}
	code.Gutter = gutter
	code.Draw(grid.NewSurface(4, 1).View().Sub(grid.Area(0, -1, 4, 2)))
	if len(gutter.rows) != 1 {
		t.Fatalf("painted gutter received %d rows, want one visible row", len(gutter.rows))
	}
	row := gutter.rows[0]
	if row.SourceLine != 1 || row.Content.String() != "cd" || !row.Joined || row.Gap != "   " {
		t.Fatalf("clipped continuation = %#v", row)
	}
	rows := code.Rows(4)
	rows[1].Content[0].Text = "changed"
	if got := code.Rows(4)[1].Content.String(); got != "cd" {
		t.Fatalf("a caller's copy changed the source to %q", got)
	}
}

func TestCodeNumbersLogicalLinesAndLeavesContinuationsBlank(t *testing.T) {
	numbers := &kit.LineNumbers{Separator: "│"}
	code := kit.NewCode([]text.Line{
		text.Of("alpha beta", grid.Style{}),
		text.Of("x", grid.Style{}),
	})
	code.Gutter = numbers

	if got := code.HeightForWidth(8); got != 3 {
		t.Fatalf("HeightForWidth(8) = %d, want 3 wrapped rows", got)
	}
	gridtest.RequireRows(t, gridtest.Paint(8, 3, code.Draw), []string{
		"1│.alpha",
		"...beta.",
		"2│.x....",
	})

	rows := code.Rows(8)
	if got := []int{rows[0].SourceLine, rows[1].SourceLine, rows[2].SourceLine}; !reflect.DeepEqual(got, []int{1, 1, 2}) {
		t.Fatalf("source lines = %v, want [1 1 2]", got)
	}
	if !rows[1].Joined || rows[0].Offset != 3 {
		t.Fatalf("rows = %#v, want a continuation after a three-column gutter", rows)
	}
}

func TestCodeOwnsItsStyledInput(t *testing.T) {
	lines := []text.Line{{{Text: "before"}}}
	code := kit.NewCode(lines)
	lines[0][0].Text = "after"

	if got := code.Lines()[0].String(); got != "before" {
		t.Fatalf("Lines()[0] = %q, want owned input", got)
	}
}

func TestLineNumbersCanStartAtASourceOffset(t *testing.T) {
	numbers := kit.LineNumbers{First: 98, Separator: "│"}
	if got := numbers.Width(3); got != 5 {
		t.Fatalf("Width(3) = %d, want three digits, separator, and gap", got)
	}

	rows := []text.Row{
		{SourceLine: 1},
		{SourceLine: 1, Joined: true},
		{SourceLine: 2},
		{SourceLine: 3},
	}
	gridtest.RequireRows(t, gridtest.Paint(5, 4, func(v grid.View) { numbers.Draw(v, rows) }), []string{
		" 98│.",
		".....",
		" 99│.",
		"100│.",
	})
}

func TestLineNumbersUseOnlyTheVisiblePadding(t *testing.T) {
	screen := grid.NewSurface(2, 1)
	screen.View().Text(0, 0, "xx", grid.Style{})
	wide := screen.View().Sub(grid.Area(0, 0, math.MaxInt, 1))
	kit.LineNumbers{}.Draw(wide, []text.Row{{SourceLine: 1}})
	if got := rowOf(screen.View(), 0, 2); got != "  " {
		t.Fatalf("visible padding = %q, want two empty cells", got)
	}
}
