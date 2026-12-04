package kit_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestOverlayDrawsIntoWhereItSaidItWould(t *testing.T) {
	// Area and Draw have to agree, or a hit test a frame later answers about the wrong
	// place.
	o := kit.Overlay{Anchor: layout.Middle, Width: 4, Height: 1}
	s := grid.NewSurface(10, 3)
	area := o.Area(s.View())
	o.Draw(s.View()).Text(0, 0, "abcd", grid.Style{})

	rows := gridtest.Paint(10, 3, func(v grid.View) {
		o.Draw(v).Text(0, 0, "abcd", grid.Style{})
	})
	if !strings.Contains(rows[area.Min.Y], "abcd") {
		t.Fatalf("row %d = %q, want the layer on the row Area named", area.Min.Y, rows[area.Min.Y])
	}
	if got := strings.Index(rows[area.Min.Y], "abcd"); got != area.Min.X {
		t.Fatalf("layer starts at column %d, want %d", got, area.Min.X)
	}
}

func TestOverlayShadeRecedesWhatIsBehindWithoutErasingIt(t *testing.T) {
	// What is behind stays legible and simply recedes, which is what tells the reader it
	// is still there rather than gone. Half way to black is a colour that is neither
	// what it was nor what the sheet is made of, which is what mixing means.
	s := grid.NewSurface(8, 2)
	s.View().Text(0, 0, "behind", grid.Style{FG: grid.RGBColor(0xFF, 0xFF, 0xFF)})
	theme := kit.Theme{Scrim: kit.Scrim{Color: grid.RGBColor(0, 0, 0), Opacity: 0.5}}
	kit.Overlay{Width: 2, Height: 1, Theme: theme}.Draw(s.View())

	if got := gridtest.CellAt(s, 0, 0).Content(); got != "b" {
		t.Fatalf("cell = %q, want what was behind still there", got)
	}
	if got := gridtest.CellAt(s, 0, 0).Style.FG.RGB(); got != (grid.RGB{R: 128, G: 128, B: 128}) {
		t.Fatalf("what is behind is %+v, want it half way to the shade", got)
	}
}

// TestOverlayShadeNeedsToKnowWhatTheTerminalDrawsOn is the end of the chain that
// begins with the startup probe. A cell nobody coloured has no numbers of its own,
// so what it mixes to depends entirely on the terminal having said what it draws
// with — and where it did not say, the honest outcome is that nothing changes.
func TestOverlayShadeNeedsToKnowWhatTheTerminalDrawsOn(t *testing.T) {
	theme := kit.Theme{Scrim: kit.Scrim{Color: grid.RGBColor(0, 0, 0), Opacity: 0.5}}
	overlay := kit.Overlay{Width: 2, Height: 1, Theme: theme}

	unasked := grid.NewSurface(8, 2)
	unasked.View().Text(0, 0, "behind", grid.Style{})
	overlay.Draw(unasked.View())
	if got := gridtest.CellAt(unasked, 0, 0).Style; got != (grid.Style{}) {
		t.Errorf("a cell over an unknown terminal became %+v, want it left alone", got)
	}

	asked := grid.NewSurface(8, 2)
	asked.SetGround(grid.Ground{
		FG: grid.RGBColor(0xFF, 0xFF, 0xFF),
		BG: grid.RGBColor(0x20, 0x20, 0x20),
	})
	asked.View().Text(0, 0, "behind", grid.Style{})
	overlay.Draw(asked.View())
	if got := gridtest.CellAt(asked, 0, 0).Style.FG.RGB(); got != (grid.RGB{R: 128, G: 128, B: 128}) {
		t.Errorf("text over a known terminal is %+v, want it half way to the shade", got)
	}
	if got := gridtest.CellAt(asked, 0, 0).Style.BG.RGB(); got != (grid.RGB{R: 16, G: 16, B: 16}) {
		t.Errorf("the background is %+v, want it half way to the shade", got)
	}
}
