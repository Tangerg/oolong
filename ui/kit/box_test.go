package kit_test

import (
	"image"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestBoxBorderStaysOutsideItsContent(t *testing.T) {
	accent := newCellGlyph(t, "e\u0301")
	custom := kit.Border{
		Top: accent, Bottom: accent, Left: accent, Right: accent,
		TopLeft: accent, TopRight: accent, BottomLeft: accent, BottomRight: accent,
	}
	for _, tc := range []struct {
		name   string
		border kit.Border
	}{
		{name: "custom grapheme", border: custom},
		{name: "rounded unicode", border: kit.Unicode().Rounded()},
		{name: "square unicode", border: kit.Unicode().Square()},
		{name: "ASCII", border: kit.ASCII().Square()},
		{name: "omitted edges", border: kit.Border{Left: accent, Right: accent}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			surface := grid.NewSurface(5, 3)
			box := kit.Box{Border: func(kit.Glyphs) kit.Border { return tc.border }}
			inner := box.Draw(surface.View())
			if width, height := inner.Size(); width != 3 || height != 1 {
				t.Fatalf("content = %dx%d, want 3x1", width, height)
			}
			points := []image.Point{{0, 0}, {2, 0}, {4, 0}, {0, 1}, {4, 1}, {0, 2}, {2, 2}, {4, 2}}
			before := make([]grid.Cell, len(points))
			for i, point := range points {
				before[i] = gridtest.CellAt(surface, point.X, point.Y)
			}
			inner.Text(0, 0, "界X", grid.Style{})
			for i, point := range points {
				if got := gridtest.CellAt(surface, point.X, point.Y); got != before[i] {
					t.Fatalf("content changed border at %v: got=%+v want=%+v", point, got, before[i])
				}
			}
		})
	}
}

func TestRulePatternDoesNotChangeBorderGeometry(t *testing.T) {
	glyphs := kit.ASCII()
	glyphs.Rule = "界-"
	box := kit.Box{Theme: kit.Theme{Glyphs: glyphs}}
	gridtest.RequireRows(t, gridtest.Paint(5, 3, func(view grid.View) {
		inner := box.Draw(view)
		inner.Text(0, 0, "abc", grid.Style{})
	}), []string{"+---+", "|abc|", "+---+"})
}

func TestBoxFramesAndReportsWhatIsLeft(t *testing.T) {
	box := kit.Box{Theme: kit.Theme{Glyphs: kit.Unicode()}, Padding: layout.Uniform(1)}
	rows := gridtest.Paint(8, 5, func(v grid.View) {
		inner := box.Draw(v)
		w, h := inner.Size()
		if w != 4 || h != 1 {
			t.Fatalf("inner = %dx%d, want 4x1", w, h)
		}
		inner.Text(0, 0, "abcd", grid.Style{})
	})
	gridtest.RequireRows(t, rows, []string{
		"╭──────╮",
		"│......│",
		"│.abcd.│",
		"│......│",
		"╰──────╯",
	})
}

func TestBoxDrawsAClippedMiddleWithoutInventingEdges(t *testing.T) {
	box := kit.Box{Theme: kit.Theme{Glyphs: kit.Unicode()}}
	rows := gridtest.Paint(8, 3, func(view grid.View) {
		box.Draw(view.Sub(grid.Area(0, -50, 8, 100)))
	})
	gridtest.RequireRows(t, rows, []string{
		"│......│",
		"│......│",
		"│......│",
	})
}

// TestBoxGeometryAgreesWithItself sweeps every small size a collapsing layout can
// hand a box.
//
// [Box.Draw] returns the interior it just framed and [Box.InnerRect] computes the same
// interior without drawing, so the two must never disagree — a caller that measured
// with one and drew with the other would be laying out against a rectangle the frame
// does not have. Degenerate sizes are the interesting ones because that is where a
// guard on one path and not the other stops being invisible.
func TestBoxGeometryAgreesWithItself(t *testing.T) {
	boxes := map[string]kit.Box{
		"plain":  {Theme: kit.Theme{Glyphs: kit.Unicode()}},
		"titled": {Theme: kit.Theme{Glyphs: kit.Unicode()}, Title: "title", Footer: "footer"},
		"padded": {Theme: kit.Theme{Glyphs: kit.Unicode()}, Padding: layout.Uniform(3)},
		"bare":   {Padding: layout.Symmetric(2, 5)},
	}
	for name, box := range boxes {
		for w := range 15 {
			for h := range 15 {
				surface := grid.NewSurface(w, h)
				dw, dh := box.Draw(surface.View()).Size()
				inner := box.InnerRect(surface.View().Bounds().Size()).Size()
				iw, ih := inner.X, inner.Y
				if dw != iw || dh != ih {
					t.Fatalf("%s at %dx%d: Draw gave %dx%d, Inner gave %dx%d", name, w, h, dw, dh, iw, ih)
				}
				if want := max(w-box.Overhead().X, 0); w > 0 && h > 0 && iw != want {
					t.Fatalf("%s at %dx%d: interior width %d, overhead leaves %d", name, w, h, iw, want)
				}
			}
		}
	}
}

func TestBoxOverheadMatchesWhatItDraws(t *testing.T) {
	// A box that reported one overhead and drew another would have its content
	// clipped, and the bug would look like it belonged to the content.
	for _, box := range []kit.Box{
		{},
		{Theme: kit.Theme{Glyphs: kit.Unicode()}},
		{Padding: layout.Uniform(2)},
		{Theme: kit.Theme{Glyphs: kit.Unicode()}, Border: kit.Glyphs.Square, Padding: layout.Symmetric(1, 2)},
	} {
		over := box.Overhead()
		s := grid.NewSurface(20, 10)
		inner := box.InnerRect(s.View().Bounds().Size()).Size()
		iw, ih := inner.X, inner.Y
		if iw != 20-over.X || ih != 10-over.Y {
			t.Errorf("box %+v: inner %dx%d does not match overhead %+v", box, iw, ih, over)
		}
	}
}

func TestBoxTitleSitsInTheBorder(t *testing.T) {
	rows := gridtest.Paint(12, 2, func(v grid.View) {
		kit.Box{Theme: kit.Theme{Glyphs: kit.Unicode()}, Title: "Plan"}.Draw(v)
	})
	if !strings.Contains(rows[0], "Plan") {
		t.Fatalf("top border = %q, want the title in it", rows[0])
	}
	// A column of border survives on each side, or the line stops reading as a frame.
	if !strings.HasPrefix(rows[0], "╭─") || !strings.HasSuffix(rows[0], "─╮") {
		t.Fatalf("top border = %q, want border either side of the title", rows[0])
	}
}

func TestBoxSurvivesBeingSqueezed(_ *testing.T) {
	// A collapsing layout must look small, not corrupted. None of these may panic.
	for _, size := range [][2]int{{0, 0}, {1, 1}, {2, 1}, {1, 3}, {3, 2}} {
		gridtest.Paint(size[0], size[1], func(v grid.View) {
			kit.Box{Theme: kit.Theme{Glyphs: kit.Unicode()}, Title: "title", Footer: "footer", Padding: layout.Uniform(1)}.Draw(v)
		})
	}
}

func TestBoxUsesNormalizedInsetsForTheContentOrigin(t *testing.T) {
	box := kit.Box{Theme: kit.Theme{Glyphs: kit.Unicode()}, Padding: layout.Inset{Left: -2, Top: -3, Right: 2}}
	if got, want := box.InnerRect(image.Pt(10, 5)), image.Rect(1, 1, 7, 4); got != want {
		t.Fatalf("inner area = %v, want %v", got, want)
	}
}

func TestASCIITruncationUsesConfiguredGlyphs(t *testing.T) {
	box := kit.Box{Theme: kit.Theme{Glyphs: kit.ASCII()}, Title: "a long ascii title"}
	for _, row := range grid.Render(10, 3, func(v grid.View) { box.Draw(v) }) {
		if utf8.RuneCountInString(row) != len(row) {
			t.Fatalf("non-ASCII truncation: %q", row)
		}
	}
}
