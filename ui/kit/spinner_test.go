package kit_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestSpinnerAdvancesOnlyWhenTold(t *testing.T) {
	// It holds a frame number, not a clock: an idle UI must not wake up to animate
	// something nobody is waiting for.
	s := &kit.Spinner{Theme: kit.Theme{Glyphs: kit.Glyphs{Spinner: "ab"}}, Label: "working"}
	first := gridtest.Paint(10, 1, func(v grid.View) { s.Draw(v) })
	again := gridtest.Paint(10, 1, func(v grid.View) { s.Draw(v) })
	gridtest.RequireRows(t, first, again)

	s.Tick()
	next := gridtest.Paint(10, 1, func(v grid.View) { s.Draw(v) })
	if next[0] == first[0] {
		t.Fatalf("frame did not change after a tick: %q", next[0])
	}
	if !strings.Contains(next[0], "working") {
		t.Fatalf("row = %q, want the label", next[0])
	}
}

func TestSpinnerDropsALabelThatDoesNotFit(t *testing.T) {
	s := &kit.Spinner{Theme: kit.Theme{Glyphs: kit.Glyphs{Spinner: "a"}}, Label: "far too long to fit"}
	rows := gridtest.Paint(3, 1, func(v grid.View) { s.Draw(v) })
	if !strings.HasPrefix(rows[0], "a") {
		t.Fatalf("row = %q, want the glyph", rows[0])
	}
}
