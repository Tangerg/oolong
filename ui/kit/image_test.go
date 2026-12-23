package kit_test

import (
	"image"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestAPictureTakesTheRoomItNeedsOrSaysWhatItWas(t *testing.T) {
	// The three ways there is nothing to show — no picture, no cell size, no terminal
	// that draws them — all end in the same place, and the alternative text is what
	// was written for exactly that.
	var none kit.Image
	none.Alt = "a diagram"
	none.Theme = kit.Dark(kit.Glyphs{})
	gridtest.RequireRows(t, gridtest.Paint(12, 1, none.Draw), []string{"a diagram..."})
	if none.HeightForWidth(12) != 1 {
		t.Fatalf("a picture that cannot be shown asked for %d rows", none.HeightForWidth(12))
	}
	var width interface{ Width() int } = none
	if got := width.Width(); got != 9 {
		t.Fatalf("alternative text measured %d cells, want nine", got)
	}

	// With a handle and a cell size it keeps the room, and the cells stay blank: what
	// goes there is written by the frame, not drawn into it.
	shown := kit.Image{
		Of:   new(graphics.ImageOwner).Bind(graphics.Image{ID: 3, Size: image.Pt(200, 100)}),
		Cell: image.Pt(10, 20),
	}
	if got := shown.HeightForWidth(40); got != 5 {
		t.Fatalf("a 200x100 picture in 10x20 cells took %d rows, want five", got)
	}
	gridtest.RequireRows(t, gridtest.Paint(8, 2, shown.Draw), []string{"........", "........"})
}

func TestImageMeasuresAndPaintsTheSelectedPixels(t *testing.T) {
	var owner graphics.ImageOwner
	picture := kit.Image{
		Of:   owner.Bind(graphics.Image{ID: 3, Size: image.Pt(200, 100)}),
		Cell: image.Pt(10, 10), Source: image.Rect(120, 80, 240, 160), Alt: "map",
	}
	if got := picture.HeightForWidth(16); got != 2 {
		t.Fatalf("height of visible 80x20 pixels = %d", got)
	}
	screen := owner.NativeTarget().Screen(16, 4)
	picture.Draw(screen.Frame())
	var wire strings.Builder
	testcheck.NoError(t, screen.Flush(&wire))
	if !strings.Contains(wire.String(), "a=p,i=3,p=1,x=120,y=80,w=80,h=20,c=8,r=2,") {
		t.Fatalf("cropped placement = %q", &wire)
	}
	picture.Source = image.Rect(200, 0, 210, 20)
	if got := picture.HeightForWidth(8); got != 1 {
		t.Fatalf("empty intersection reserved %d rows", got)
	}
	gridtest.RequireRows(t, gridtest.Paint(8, 1, picture.Draw), []string{"map....."})
}

func TestImagePreservesAspectRatioInAShortPane(t *testing.T) {
	var owner graphics.ImageOwner
	picture := kit.Image{Of: owner.Bind(graphics.Image{ID: 5, Size: image.Pt(80, 80)}), Cell: image.Pt(10, 10)}
	screen := owner.NativeTarget().Screen(8, 2)
	picture.Draw(screen.Frame())
	var wire strings.Builder
	testcheck.NoError(t, screen.Flush(&wire))
	if !strings.Contains(wire.String(), "c=2,r=2,") {
		t.Fatalf("short pane placement = %q, want a square 2 by 2 placement", wire.String())
	}
}
