package kit_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestLabelTruncatesRatherThanWraps(t *testing.T) {
	// One row is all a label ever has. Folding would push whatever is below it off
	// the screen.
	rows := gridtest.Paint(6, 2, func(v grid.View) {
		kit.Label{Text: "far too long", Ellipsis: "…"}.Draw(v)
	})
	gridtest.RequireRows(t, rows, []string{"far t…", "......"})
}

func TestLabelAlignment(t *testing.T) {
	for _, tc := range []struct {
		align layout.Align
		want  string
	}{
		{layout.Start, "ab........"},
		{layout.Center, "....ab...."},
		{layout.End, "........ab"},
	} {
		rows := gridtest.Paint(10, 1, func(v grid.View) {
			kit.Label{Text: "ab", Align: tc.align}.Draw(v)
		})
		gridtest.RequireRows(t, rows, []string{tc.want})
	}
}

func TestLabelCellDoesNotRetainARowStyleBetweenDraws(t *testing.T) {
	cell := kit.LabelCell(kit.Label{Text: "x"})
	first := grid.NewSurface(1, 1)
	cell.Draw(first.View(), grid.Style{BG: grid.RGBColor(1, 2, 3)})
	secondStyle := grid.Style{BG: grid.RGBColor(4, 5, 6)}
	second := grid.NewSurface(1, 1)
	cell.Draw(second.View(), secondStyle)

	if got := gridtest.CellAt(second, 0, 0).Style.BG; got != secondStyle.BG {
		t.Fatalf("second row kept background %+v from the first draw", got)
	}
}
