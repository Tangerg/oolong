package kit_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestScrollbarThumbTracksThePosition(t *testing.T) {
	glyphs := kit.Glyphs{ScrollTrack: newCellGlyph(t, "-"), ScrollThumb: newCellGlyph(t, "#")}
	top := gridtest.Paint(1, 4, func(v grid.View) {
		kit.Scrollbar{Total: 40, Window: 4, Offset: 0, Theme: kit.Theme{Glyphs: glyphs}}.Draw(v)
	})
	if top[0] != "#" || top[3] != "-" {
		t.Fatalf("at the top the bar is %v, want the thumb at the top", top)
	}
	bottom := gridtest.Paint(1, 4, func(v grid.View) {
		kit.Scrollbar{Total: 40, Window: 4, Offset: 36, Theme: kit.Theme{Glyphs: glyphs}}.Draw(v)
	})
	if bottom[3] != "#" || bottom[0] != "-" {
		t.Fatalf("at the end the bar is %v, want the thumb at the bottom", bottom)
	}
}

func TestScrollbarThumbNeverRoundsAway(t *testing.T) {
	// A thumb rounded down to nothing tells the user nothing.
	rows := gridtest.Paint(1, 4, func(v grid.View) {
		kit.Scrollbar{Total: 10000, Window: 4, Offset: 5000, Theme: kit.Theme{Glyphs: kit.ASCII()}}.Draw(v)
	})
	if !strings.Contains(strings.Join(rows, ""), "#") {
		t.Fatalf("bar = %v, want a thumb somewhere in it", rows)
	}
}

func TestScrollbarUsesOverflowSafeClampedGeometry(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	rows := gridtest.Paint(1, 4, func(v grid.View) {
		kit.Scrollbar{
			Total: maxInt, Window: maxInt - 1, Offset: -maxInt, Theme: kit.Theme{Glyphs: kit.ASCII()},
		}.Draw(v)
	})
	if rows[0] != "#" {
		t.Fatalf("negative offset put the thumb away from the top: %v", rows)
	}
	if got := strings.Count(strings.Join(rows, ""), "#"); got != 3 {
		t.Fatalf("large proportional thumb occupies %d rows, want 3: %v", got, rows)
	}
}

func TestScrollbarKnowsWhenItIsPointless(t *testing.T) {
	if (kit.Scrollbar{Total: 3, Window: 10}).Needed() {
		t.Error("a bar claims to be needed when everything already fits")
	}
	if !(kit.Scrollbar{Total: 30, Window: 10}).Needed() {
		t.Error("a bar does not know it is needed")
	}
}
