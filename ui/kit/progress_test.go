package kit_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestABarSaysHowMuchOfTheWorkIsDone(t *testing.T) {
	p := kit.Progress{Theme: kit.Theme{Glyphs: kit.ASCII()}, Done: 5, Total: 10}
	gridtest.RequireRows(t, gridtest.Paint(10, 1, p.Draw), []string{"#####-----"})

	p.Done = 10
	gridtest.RequireRows(t, gridtest.Paint(10, 1, p.Draw), []string{"##########"})
	if !p.Finished() {
		t.Error("work with nothing left is not finished")
	}

	p = kit.Progress{Theme: kit.Theme{Glyphs: kit.ASCII()}, Done: 3}
	gridtest.RequireRows(t, gridtest.Paint(6, 1, p.Draw), []string{"------"})
	if p.Finished() {
		t.Error("work with no total finished")
	}
}

func TestTheCellABarEndsInIsDrawnAsAFractionOfItself(t *testing.T) {
	p := kit.Progress{Theme: kit.Theme{Glyphs: kit.Unicode()}, Done: 1, Total: 2}
	gridtest.RequireRows(t, gridtest.Paint(9, 1, p.Draw), []string{"████▌░░░░"})

	p.Theme.Glyphs = kit.ASCII()
	gridtest.RequireRows(t, gridtest.Paint(9, 1, p.Draw), []string{"####-----"})
}

func TestTheNumberBesideABarDoesNotMoveTheBar(t *testing.T) {
	nine := kit.Progress{Theme: kit.Theme{Glyphs: kit.ASCII()}, Done: 9, Total: 100, Percent: true}
	hundred := kit.Progress{Theme: kit.Theme{Glyphs: kit.ASCII()}, Done: 100, Total: 100, Percent: true}
	// 9% of nine cells is less than one cell.
	gridtest.RequireRows(t, gridtest.Paint(14, 1, nine.Draw), []string{"---------...9%"})
	gridtest.RequireRows(t, gridtest.Paint(14, 1, hundred.Draw), []string{"#########.100%"})
}

func TestTheNumberBesideABarNeverClaimsUnfinishedWorkIsDone(t *testing.T) {
	p := kit.Progress{Theme: kit.Theme{Glyphs: kit.ASCII()}, Done: 999, Total: 1000, Percent: true}
	gridtest.RequireRows(t, gridtest.Paint(14, 1, p.Draw), []string{"########-..99%"})
	p.Done = 1000
	gridtest.RequireRows(t, gridtest.Paint(14, 1, p.Draw), []string{"#########.100%"})
}

func TestTheNumberBesideABarIsNeverClippedIntoAnotherNumber(t *testing.T) {
	p := kit.Progress{Theme: kit.Theme{Glyphs: kit.ASCII()}, Done: 30, Total: 100, Percent: true}
	gridtest.RequireRows(t, gridtest.Paint(1, 1, p.Draw), []string{"-"})
	gridtest.RequireRows(t, gridtest.Paint(2, 1, p.Draw), []string{"--"})
	gridtest.RequireRows(t, gridtest.Paint(3, 1, p.Draw), []string{"---"})
	gridtest.RequireRows(t, gridtest.Paint(4, 1, p.Draw), []string{".30%"})
}

func TestABarWithNoGlyphsDrawsNothing(t *testing.T) {
	p := kit.Progress{Done: 1, Total: 2}
	gridtest.RequireRows(t, gridtest.Paint(6, 1, p.Draw), []string{"......"})
}

func TestABarSaysWhatTheWorkIs(t *testing.T) {
	p := kit.Progress{Theme: kit.Theme{Glyphs: kit.ASCII()}, Label: "fetching", Done: 1, Total: 4, Percent: true}
	gridtest.RequireRows(t, gridtest.Paint(24, 1, p.Draw), []string{"fetching.##--------..25%"})

	p.Label = "a name much longer than the room there is"
	gridtest.RequireRows(t, gridtest.Paint(20, 1, p.Draw), []string{"a name ....#---..25%"})
}
