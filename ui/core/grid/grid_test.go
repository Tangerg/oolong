package grid_test

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func flush(t *testing.T, s *grid.Screen, cursor grid.Cursor, draw func(grid.View)) string {
	t.Helper()
	v := s.Frame()
	if cursor.Visible {
		v.PlaceCursor(cursor.Pos.X, cursor.Pos.Y, cursor.Style)
	}
	if draw != nil {
		draw(v)
	}
	var buf bytes.Buffer
	if err := s.Flush(&buf); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	out := buf.String()
	if out == "" {
		return ""
	}
	// Spelled out rather than read from the package: a test that took the markers
	// from the code under test could not notice them changing.
	const beginSync, endSync = "\x1b[?2026h", "\x1b[?2026l"
	if !strings.HasPrefix(out, beginSync) || !strings.HasSuffix(out, endSync) {
		t.Fatalf("frame is not wrapped for atomic application: %q", out)
	}
	return strings.TrimSuffix(strings.TrimPrefix(out, beginSync), endSync)
}

func TestZeroCellIsABlankSingleColumn(t *testing.T) {
	var c grid.Cell
	if c.Width() != 1 || !c.Blank() {
		t.Fatalf("zero grid.Cell = %+v, want a blank single-width cell", c)
	}
	// A freshly sized surface must already be a grid of blanks, not a grid of
	// orphaned continuation cells.
	s := grid.NewSurface(3, 1)
	if got := gridtest.Row(s, 0); got != "..." {
		t.Fatalf("new surface row = %q, want blanks", got)
	}
}

func TestRectNormalizesInvalidAndOverflowingExtents(t *testing.T) {
	if got := grid.Area(4, 5, -2, -3); got != (image.Rectangle{Min: image.Pt(4, 5), Max: image.Pt(4, 5)}) {
		t.Fatalf("negative extent = %v, want an empty rectangle at the origin", got)
	}
	maxInt := int(^uint(0) >> 1)
	if got := grid.Area(maxInt-1, 0, 10, 1); got.Max.X != maxInt || got.Min.X != maxInt-1 {
		t.Fatalf("overflowing extent = %v, want it saturated", got)
	}
}

func TestSurfaceRejectsAnOverflowingAreaClearly(t *testing.T) {
	defer func() {
		if got := recover(); got != "grid: surface dimensions overflow" {
			t.Fatalf("panic = %v", got)
		}
	}()
	grid.NewSurface(int(^uint(0)>>1), 2)
}

func TestResizeValidatesBeforeChangingRendererState(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	type renderer interface {
		Size() (int, int)
		Resize(w, h int)
	}
	tests := []struct {
		name string
		new  func() renderer
	}{
		{name: "surface", new: func() renderer { return grid.NewSurface(3, 2) }},
		{name: "screen", new: func() renderer { return grid.NewScreen(3, 2) }},
		{name: "inline", new: func() renderer { return grid.NewInline(3, 2) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			renderer := test.new()
			func() {
				defer func() {
					if got := recover(); got != "grid: surface dimensions overflow" {
						t.Fatalf("panic = %v", got)
					}
				}()
				renderer.Resize(maxInt, 2)
			}()
			if w, h := renderer.Size(); w != 3 || h != 2 {
				t.Fatalf("size after rejected resize = %dx%d, want 3x2", w, h)
			}
		})
	}
}

func TestTextWritesAndClips(t *testing.T) {
	s := grid.NewSurface(6, 2)
	v := s.View()

	if got := v.Text(0, 0, "hello", grid.Style{}); got != 5 {
		t.Fatalf("advance = %d, want 5", got)
	}
	if got := gridtest.Row(s, 0); got != "hello." {
		t.Fatalf("row 0 = %q", got)
	}
	// Past the right edge: written where it fits, dropped where it does not.
	if got := v.Text(4, 1, "abcd", grid.Style{}); got != 4 {
		t.Fatalf("clipped advance = %d, want the complete 4 columns", got)
	}
	if got := gridtest.Row(s, 1); got != "....ab" {
		t.Fatalf("row 1 = %q, want the overflow dropped", got)
	}
	// Off the bottom: no panic, and the advance is still reported so a caller
	// laying out a line gets the same answer wherever it lands.
	if got := v.Text(0, 9, "xyz", grid.Style{}); got != 3 {
		t.Fatalf("off-surface advance = %d, want 3", got)
	}
}

func TestWideClustersOccupyTwoColumns(t *testing.T) {
	s := grid.NewSurface(6, 1)
	if got := s.View().Text(0, 0, "中文", grid.Style{}); got != 4 {
		t.Fatalf("advance = %d, want 4 columns for two wide clusters", got)
	}
	if gridtest.CellAt(s, 0, 0).Width() != 2 || gridtest.CellAt(s, 1, 0).Width() != 0 {
		t.Fatal("a wide cluster did not claim a head and a trailing cell")
	}
	if got := gridtest.Row(s, 0); got != "中文.." {
		t.Fatalf("row = %q", got)
	}
}

func TestDisplayAtomsCanOccupyMoreThanTwoColumns(t *testing.T) {
	s := grid.NewSurface(4, 1)
	if got := s.View().Text(0, 0, "あﾞx", grid.Style{}); got != 4 {
		t.Fatalf("advance = %d, want a three-column atom and one letter", got)
	}
	if got := gridtest.CellAt(s, 0, 0).Width(); got != 3 {
		t.Fatalf("head width = %d, want 3", got)
	}
	for x := 1; x < 3; x++ {
		if got := gridtest.CellAt(s, x, 0).Width(); got != 0 {
			t.Fatalf("continuation %d width = %d, want 0", x, got)
		}
	}
	if got := s.Rows(); len(got) != 1 || got[0] != "あﾞx" {
		t.Fatalf("Rows = %q, want the atom emitted once", got)
	}
	if got := grid.EncodeRow(s.Row(0), grid.TrueColor); got != rowAppearanceStart+"あﾞx"+rowAppearanceEnd {
		t.Fatalf("EncodeRow = %q, want the atom emitted once", got)
	}
}

func TestInspectionCannotMutateTheSurface(t *testing.T) {
	s := grid.NewSurface(3, 1)
	s.View().Text(0, 0, "中x", grid.Style{})

	cell := gridtest.CellAt(s, 0, 0)
	cell.Style = grid.Style{Attr: grid.Bold}
	if !cell.Style.Attr.Has(grid.Bold) {
		t.Fatal("the detached inspection value could not be changed")
	}
	row := s.Row(0)
	row[0], row[1] = grid.Cell{}, grid.Cell{}

	if got := gridtest.Row(s, 0); got != "中x" {
		t.Fatalf("mutating inspection results changed the surface to %q", got)
	}
	if gridtest.CellAt(s, 0, 0).Width() != 2 || gridtest.CellAt(s, 1, 0).Width() != 0 {
		t.Fatal("mutating inspection results broke a wide-cell pair")
	}
}

func TestMergeStyleUsesTheAtomHeadWithoutBreakingIt(t *testing.T) {
	s := grid.NewSurface(2, 1)
	v := s.View()
	v.Text(0, 0, "中", grid.Style{})
	over := grid.Style{Attr: grid.Bold}
	if !v.MergeStyle(0, 0, over) {
		t.Fatal("atom head was not restyled")
	}
	if v.MergeStyle(1, 0, grid.Style{Attr: grid.Italic}) {
		t.Fatal("continuation claimed ownership of the atom's appearance")
	}
	if gridtest.CellAt(s, 0, 0).Width() != 2 || gridtest.CellAt(s, 1, 0).Width() != 0 {
		t.Fatal("restyling broke a wide-cell pair")
	}
	if !gridtest.CellAt(s, 0, 0).Style.Attr.Has(grid.Bold) || !gridtest.CellAt(s, 1, 0).Style.Attr.Has(grid.Bold) {
		t.Fatal("style was not merged onto both cells")
	}
	if gridtest.CellAt(s, 0, 0).Style.Attr.Has(grid.Italic) {
		t.Fatal("continuation-only style reached the atom head")
	}
}

func TestWideClusterIsNeverSplitAtTheRightEdge(t *testing.T) {
	// Two columns: the letter takes one, and the wide cluster cannot have the one
	// that is left. Half a glyph would be worse than a gap.
	s := grid.NewSurface(2, 1)
	s.View().Text(0, 0, "a中", grid.Style{})
	if got := gridtest.Row(s, 0); got != "a." {
		t.Fatalf("row = %q, want the wide cluster dropped and its column blanked", got)
	}
	if c := gridtest.CellAt(s, 1, 0); c.Width() != 1 || !c.Blank() {
		t.Fatalf("cell 1 = %+v, want a blank single cell", c)
	}
	// One more column and it does fit, exactly.
	wider := grid.NewSurface(3, 1)
	wider.View().Text(0, 0, "a中", grid.Style{})
	if got := gridtest.Row(wider, 0); got != "a中" {
		t.Fatalf("row = %q, want the wide cluster to have fitted", got)
	}
}

func TestOverwritingHalfOfAWidePairBlanksTheOther(t *testing.T) {
	for _, tc := range []struct {
		name string
		at   int
		want string
	}{
		{"head", 0, "x."},
		{"trailing", 1, ".x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := grid.NewSurface(2, 1)
			v := s.View()
			v.Text(0, 0, "中", grid.Style{})
			v.Text(tc.at, 0, "x", grid.Style{})
			if got := gridtest.Row(s, 0); got != tc.want {
				t.Fatalf("row = %q, want %q", got, tc.want)
			}
			for x := range 2 {
				if w := gridtest.CellAt(s, x, 0).Width(); w == 0 || w == 2 {
					t.Fatalf("cell %d is still half of a pair (width %d)", x, w)
				}
			}
		})
	}
}

func TestOverwritingAnyColumnOfAnAtomBlanksTheWholeAtom(t *testing.T) {
	for at, want := range []string{"x..", ".x.", "..x"} {
		t.Run(fmt.Sprintf("column_%d", at), func(t *testing.T) {
			s := grid.NewSurface(3, 1)
			v := s.View()
			v.Text(0, 0, "あﾞ", grid.Style{})
			v.Text(at, 0, "x", grid.Style{})
			if got := gridtest.Row(s, 0); got != want {
				t.Fatalf("row = %q, want %q", got, want)
			}
			for x := range 3 {
				if width := gridtest.CellAt(s, x, 0).Width(); width != 1 {
					t.Fatalf("cell %d width = %d, want an independent cell", x, width)
				}
			}
		})
	}
}

func TestClippingNeverSplitsAMultiColumnAtom(t *testing.T) {
	s := grid.NewSurface(5, 1)
	v := s.View().Sub(grid.Area(1, 0, 3, 1))
	if got := v.Text(-1, 0, "あﾞz", grid.Style{}); got != 4 {
		t.Fatalf("advance = %d, want the complete 4 columns", got)
	}
	if got := gridtest.Row(s, 0); got != "...z." {
		t.Fatalf("row = %q, want the clipped atom blank and the following letter visible", got)
	}
}

func TestSubViewCanOnlyRepairAnIntersectedAtomOutsideItsClip(t *testing.T) {
	oldStyle := grid.Style{FG: grid.RGBColor(1, 2, 3)}
	newStyle := grid.Style{FG: grid.RGBColor(4, 5, 6)}
	s := grid.NewSurface(10, 1)
	v := s.View()
	v.Text(0, 0, "あﾞkeepあﾞ", oldStyle)
	v.Link(0, 0, 10, "https://example.test")
	untouched := append([]grid.Cell(nil), s.Row(0)[7:]...)

	// The first atom occupies columns 0..2 and crosses the child's left edge.
	// Replacing its visible continuation at column 2 must clear the complete old
	// atom, but may not install the child's style or content in columns 0 and 1.
	v.Sub(grid.Area(2, 0, 5, 1)).Text(0, 0, "X", newStyle)

	for x := range 2 {
		cell := gridtest.CellAt(s, x, 0)
		if !cell.Blank() || cell.Width() != 1 || cell.Style != oldStyle || cell.Link != "" {
			t.Errorf("repaired column %d = %+v, want an old-style unlinked blank", x, cell)
		}
	}
	if got := gridtest.CellAt(s, 2, 0); got.Content() != "X" || got.Style != newStyle {
		t.Errorf("written column = %+v, want the child's X and style", got)
	}
	if got := s.Row(0)[7:]; !slices.Equal(got, untouched) {
		t.Errorf("non-intersecting atom outside clip changed from %+v to %+v", untouched, got)
	}
}

func TestAppearanceOperationsAreOwnedByTheAtomHead(t *testing.T) {
	base := grid.Style{
		FG: grid.RGBColor(240, 240, 240),
		BG: grid.RGBColor(20, 20, 20),
	}
	tests := []struct {
		name  string
		apply func(grid.View)
		want  func(grid.Cell) bool
	}{
		{
			name:  "merge style",
			apply: func(v grid.View) { v.MergeStyle(0, 0, grid.Style{Attr: grid.Bold}) },
			want:  func(c grid.Cell) bool { return c.Style.Attr.Has(grid.Bold) },
		},
		{
			name:  "blend",
			apply: func(v grid.View) { v.Blend(v.Bounds(), grid.RGBColor(0, 0, 0), 0.5) },
			want:  func(c grid.Cell) bool { return c.Style != base },
		},
		{
			name:  "fade",
			apply: func(v grid.View) { v.Fade(v.Bounds(), 0.5) },
			want:  func(c grid.Cell) bool { return c.Style != base },
		},
		{
			name:  "link",
			apply: func(v grid.View) { v.Link(0, 0, 1, "https://example.test") },
			want:  func(c grid.Cell) bool { return c.Link == "https://example.test" },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			s := grid.NewSurface(3, 1)
			s.View().Text(0, 0, "あﾞ", base)
			// The child owns only the head. Applying appearance there changes the
			// complete atom, including continuations outside the child's clip.
			test.apply(s.View().Sub(grid.Area(0, 0, 1, 1)))

			head := gridtest.CellAt(s, 0, 0)
			if !test.want(head) {
				t.Fatalf("head = %+v, want the requested appearance", head)
			}
			for x := 1; x < 3; x++ {
				cell := gridtest.CellAt(s, x, 0)
				if cell.Style != head.Style || cell.Link != head.Link {
					t.Fatalf("column %d appearance = %+v/%q, head = %+v/%q", x, cell.Style, cell.Link, head.Style, head.Link)
				}
			}

			untouched := grid.NewSurface(3, 1)
			untouched.View().Text(0, 0, "あﾞ", base)
			before := untouched.Row(0)
			// A child containing only continuations does not own the glyph's
			// appearance and therefore cannot apply the operation to it.
			test.apply(untouched.View().Sub(grid.Area(1, 0, 2, 1)))
			if got := untouched.Row(0); !slices.Equal(got, before) {
				t.Fatalf("continuation-only appearance changed %+v to %+v", before, got)
			}
		})
	}
}

func TestAdjacentAppearanceRegionsApplyToEachAtomOnce(t *testing.T) {
	base := grid.Style{
		FG: grid.RGBColor(200, 200, 200),
		BG: grid.RGBColor(0, 0, 0),
	}
	operations := []struct {
		name  string
		apply func(grid.View)
	}{
		{"blend", func(v grid.View) { v.Blend(v.Bounds(), grid.RGBColor(0, 0, 0), 0.5) }},
		{"fade", func(v grid.View) { v.Fade(v.Bounds(), 0.5) }},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			makeSurface := func() *grid.Surface {
				s := grid.NewSurface(9, 1)
				s.View().Text(0, 0, "abあﾞ fgh", base)
				return s
			}

			whole := makeSurface()
			operation.apply(whole.View())

			partitioned := makeSurface()
			view := partitioned.View()
			operation.apply(view.Sub(grid.Area(0, 0, 3, 1)))
			operation.apply(view.Sub(grid.Area(3, 0, 6, 1)))

			if got, want := partitioned.Row(0), whole.Row(0); !slices.Equal(got, want) {
				t.Fatalf("adjacent regions = %+v, one whole region = %+v", got, want)
			}
			if got := gridtest.CellAt(partitioned, 2, 0).Style.FG.RGB(); got != (grid.RGB{R: 100, G: 100, B: 100}) {
				t.Fatalf("atom crossing the partition has foreground %+v, want one application", got)
			}
		})
	}
}

func TestZeroWidthClusterJoinsTheCellToItsLeft(t *testing.T) {
	s := grid.NewSurface(3, 1)
	// A combining acute arriving on its own after the letter it modifies.
	s.View().Text(0, 0, "éx", grid.Style{})
	if got := gridtest.CellAt(s, 0, 0).Content(); got != "é" {
		t.Fatalf("cell 0 = %q, want the mark folded into the letter", got)
	}
	if got := gridtest.CellAt(s, 1, 0).Content(); got != "x" {
		t.Fatalf("cell 1 = %q, want the next letter to have kept its column", got)
	}
}

func TestZeroWidthClusterOnBlankKeepsItsBaseColumn(t *testing.T) {
	s := grid.NewSurface(3, 1)
	v := s.View()
	v.Text(1, 0, "\u0301x", grid.Style{})
	row := []grid.Cell{gridtest.CellAt(s, 0, 0), gridtest.CellAt(s, 1, 0)}
	if got := grid.EncodeRow(row, grid.NoColor); got != rowAppearanceStart+" \u0301x"+rowAppearanceEnd {
		t.Fatalf("wire row = %q, want the accented blank before x", got)
	}
}

func TestFillStylesAndBlanks(t *testing.T) {
	s := grid.NewSurface(4, 2)
	v := s.View()
	v.Text(0, 0, "abcd", grid.Style{})
	style := grid.Style{FG: grid.RGBColor(1, 2, 3)}
	v.Fill(grid.Area(1, 0, 2, 1), style)
	if got := gridtest.Row(s, 0); got != "a..d" {
		t.Fatalf("row = %q, want the filled span blanked", got)
	}
	if got := gridtest.CellAt(s, 1, 0).Style; got != style {
		t.Fatalf("style = %+v, want the fill's", got)
	}
}

func TestSubViewNarrowsAndKeepsItsOwnCoordinates(t *testing.T) {
	s := grid.NewSurface(10, 4)
	inner := s.View().Sub(grid.Area(2, 1, 3, 2))

	if w, h := inner.Size(); w != 3 || h != 2 {
		t.Fatalf("size = %dx%d, want 3x2", w, h)
	}
	inner.Text(0, 0, "abcdef", grid.Style{})
	if got := gridtest.Row(s, 1); got != "..abc....." {
		t.Fatalf("row 1 = %q, want the write placed and clipped by the sub-view", got)
	}
	// A nested view cannot widen what it was given.
	wider := inner.Sub(grid.Area(-5, 0, 20, 1))
	wider.Text(0, 0, "ZZZZZZZZZZ", grid.Style{})
	if got := gridtest.Row(s, 1); got != "..ZZZ....." {
		t.Fatalf("row 1 = %q, want the nested view still clipped to its parent", got)
	}
}

func TestViewSizeIsNominalAndVisibleIsClipped(t *testing.T) {
	s := grid.NewSurface(6, 2)
	// A widget laid out half off the right edge still lays out for its whole box.
	v := s.View().Sub(grid.Area(4, 0, 6, 1))
	if w, _ := v.Size(); w != 6 {
		t.Fatalf("Size width = %d, want the box it was laid out into", w)
	}
	if got := v.Visible().Dx(); got != 2 {
		t.Fatalf("Visible width = %d, want only what reaches the screen", got)
	}
}

func TestZeroViewDrawsNowhere(t *testing.T) {
	var v grid.View
	if !v.Empty() {
		t.Fatal("the zero grid.View claims it can draw")
	}
	// None of these may panic: a widget given no room still runs its draw code.
	v.Fill(grid.Area(0, 0, 5, 5), grid.Style{})
	v.Blend(grid.Area(0, 0, 5, 5), grid.RGBColor(1, 2, 3), 1)
	v.Fade(grid.Area(0, 0, 5, 5), 1)
	if v.MergeStyle(0, 0, grid.Style{}) {
		t.Fatal("the zero grid.View accepted an appearance change")
	}
	v.Link(0, 0, 3, "https://example.test")
	if got := v.Text(0, 0, "hello", grid.Style{}); got != 0 {
		t.Fatalf("advance = %d, want 0", got)
	}
	if _, ok := v.CellAt(0, 0); ok {
		t.Fatal("the zero grid.View handed out a cell")
	}
	if ground := v.Ground(); ground != (grid.Ground{}) {
		t.Fatalf("ground = %+v, want unknown colors", ground)
	}
	if w, h := v.Size(); w != 0 || h != 0 {
		t.Fatalf("size = %dx%d, want zero", w, h)
	}
}

func TestStyleMerge(t *testing.T) {
	base := grid.Style{FG: grid.RGBColor(10, 10, 10), BG: grid.RGBColor(20, 20, 20), Attr: grid.Bold}
	over := grid.Style{BG: grid.RGBColor(30, 30, 30), Attr: grid.Underline}
	got := base.Merge(over)

	if got.FG != base.FG {
		t.Error("a default foreground in the overlay dropped the one underneath")
	}
	if got.BG != over.BG {
		t.Error("the overlay's background did not win")
	}
	if !got.Attr.Has(grid.Bold | grid.Underline) {
		t.Errorf("attributes = %b, want both to survive", got.Attr)
	}
}

func TestColorBlend(t *testing.T) {
	black, white := grid.RGBColor(0, 0, 0), grid.RGBColor(255, 255, 255)
	if got := black.Blend(white, 0.5).RGB(); got != (grid.RGB{128, 128, 128}) {
		t.Fatalf("halfway = %+v, want mid grey", got)
	}
	if got := black.Blend(white, 2); got != white {
		t.Fatal("opacity above one did not clamp to the overlay")
	}
	// A colour that defers to the terminal is not a number, so a blend involving one
	// cannot be computed. What cannot be resolved is left alone rather than guessed
	// at — see [grid.Ground] for where the numbers come from.
	if got := (grid.Color{}).Blend(white, 0.5); !got.Default() {
		t.Fatal("blending from the terminal default invented a value for it")
	}
	if got := black.Blend(grid.Color{}, 0.5); got != black {
		t.Fatal("blending toward the terminal default changed the colour it started from")
	}
}

func TestGroundResolvesWhatWasLeftToTheTerminal(t *testing.T) {
	ground := grid.Ground{FG: grid.RGBColor(0xC0, 0xCA, 0xF5), BG: grid.RGBColor(0x1A, 0x1B, 0x26)}
	got := ground.Resolve(grid.Style{Attr: grid.Bold})
	if got.FG != ground.FG || got.BG != ground.BG {
		t.Errorf("an unstyled cell resolved to %+v, want the terminal's own colours", got)
	}
	if !got.Attr.Has(grid.Bold) {
		t.Error("resolving a style dropped its attributes")
	}

	// What was stated stays stated: resolving fills gaps and decides nothing else.
	stated := grid.Style{FG: grid.RGBColor(1, 2, 3), BG: grid.RGBColor(4, 5, 6)}
	if got := ground.Resolve(stated); got != stated {
		t.Errorf("a fully stated style resolved to %+v, want it untouched", got)
	}

	// A terminal that said nothing leaves the style alone, which is what makes an
	// unanswered probe cost a missing effect rather than a wrong colour.
	if got := (grid.Ground{}).Resolve(grid.Style{}); got != (grid.Style{}) {
		t.Errorf("an unknown terminal resolved an unstyled cell to %+v", got)
	}
}

func TestBlendMixesEveryCellItCoversAndKeepsTheContent(t *testing.T) {
	s := grid.NewSurface(4, 2)
	v := s.View()
	v.Text(0, 0, "ab", grid.Style{FG: grid.RGBColor(0xFF, 0xFF, 0xFF), BG: grid.RGBColor(0, 0, 0)})
	v.Blend(grid.Area(0, 0, 1, 1), grid.RGBColor(0, 0, 0), 0.5)

	if got := gridtest.CellAt(s, 0, 0).Content(); got != "a" {
		t.Errorf("content = %q, want the cell mixed rather than erased", got)
	}
	if got := gridtest.CellAt(s, 0, 0).Style.FG.RGB(); got != (grid.RGB{R: 128, G: 128, B: 128}) {
		t.Errorf("foreground = %+v, want it half way to the sheet", got)
	}
	// Only what it covers. A sheet is a rectangle, and a cell outside it is not part
	// of the thing receding.
	if got := gridtest.CellAt(s, 1, 0).Style.FG.RGB(); got != (grid.RGB{R: 255, G: 255, B: 255}) {
		t.Errorf("the cell beside the sheet became %+v", got)
	}
}

// TestBlendResolvesThroughTheSurfacesGround is the whole point of asking the
// terminal what it draws with. A cell nobody coloured is the commonest cell there
// is, and until the answer arrives it cannot be mixed with anything.
func TestBlendResolvesThroughTheSurfacesGround(t *testing.T) {
	s := grid.NewSurface(2, 1)
	s.View().Text(0, 0, "ab", grid.Style{})
	s.View().Blend(s.Bounds(), grid.RGBColor(0, 0, 0), 0.5)
	if got := gridtest.CellAt(s, 0, 0).Style; got != (grid.Style{}) {
		t.Fatalf("an unstyled cell over an unknown terminal became %+v", got)
	}

	s.SetGround(grid.Ground{FG: grid.RGBColor(0xFF, 0xFF, 0xFF), BG: grid.RGBColor(0x20, 0x20, 0x20)})
	s.View().Blend(s.Bounds(), grid.RGBColor(0, 0, 0), 0.5)
	if got := gridtest.CellAt(s, 0, 0).Style.FG.RGB(); got != (grid.RGB{R: 128, G: 128, B: 128}) {
		t.Errorf("foreground = %+v, want the terminal's own colour half way to the sheet", got)
	}
	if got := gridtest.CellAt(s, 0, 0).Style.BG.RGB(); got != (grid.RGB{R: 16, G: 16, B: 16}) {
		t.Errorf("background = %+v, want the terminal's own colour half way to the sheet", got)
	}
}

// TestFadeDissolvesEachCellIntoWhateverItIsDrawnOn — which is a different colour in
// every cell, and is why this takes no colour of its own.
func TestFadeDissolvesEachCellIntoWhateverItIsDrawnOn(t *testing.T) {
	s := grid.NewSurface(3, 1)
	v := s.View()
	white := grid.RGBColor(0xFF, 0xFF, 0xFF)
	v.Text(0, 0, "a", grid.Style{FG: white, BG: grid.RGBColor(0, 0, 0)})
	v.Text(1, 0, "b", grid.Style{FG: white, BG: grid.RGBColor(0x40, 0x40, 0x40)})
	v.Text(2, 0, "c", grid.Style{FG: white})
	v.Fade(s.Bounds(), 0.5)

	if got := gridtest.CellAt(s, 0, 0).Style.FG.RGB(); got != (grid.RGB{R: 128, G: 128, B: 128}) {
		t.Errorf("over black the text is %+v", got)
	}
	if got := gridtest.CellAt(s, 1, 0).Style.FG.RGB(); got != (grid.RGB{R: 160, G: 160, B: 160}) {
		t.Errorf("over a lighter cell the text is %+v, want it to have gone a shorter way", got)
	}
	// The background is what the text dissolves into, so it is not itself moved.
	if got := gridtest.CellAt(s, 1, 0).Style.BG.RGB(); got != (grid.RGB{R: 0x40, G: 0x40, B: 0x40}) {
		t.Errorf("the background moved to %+v", got)
	}
	// A cell on the terminal's own background over a terminal that never said what
	// that is has nothing to dissolve into, and keeps what it had.
	if got := gridtest.CellAt(s, 2, 0).Style.FG; got != white {
		t.Errorf("over an unknown terminal the text became %+v", got.RGB())
	}

	// Nothing asked for is nothing done, which is what keeps a header that is not
	// moving from being rewritten every frame.
	before := gridtest.CellAt(s, 0, 0)
	v.Fade(s.Bounds(), 0)
	if got := gridtest.CellAt(s, 0, 0); got != before {
		t.Errorf("fading by nothing changed the cell to %+v", got)
	}
}

// TestBlendClipsToTheViewBecauseADrawingViewIsABox: a widget cannot dim what is
// outside its box any more than it can draw there.
func TestBlendClipsToTheViewBecauseADrawingViewIsABox(t *testing.T) {
	s := grid.NewSurface(4, 1)
	white := grid.Style{FG: grid.RGBColor(0xFF, 0xFF, 0xFF)}
	s.View().Text(0, 0, "abcd", white)

	inner := s.View().Sub(grid.Area(0, 0, 2, 1))
	inner.Blend(grid.Area(0, 0, 100, 100), grid.RGBColor(0, 0, 0), 1)

	if got := gridtest.CellAt(s, 1, 0).Style.FG.RGB(); got != (grid.RGB{}) {
		t.Errorf("a cell inside the view is %+v, want it painted", got)
	}
	if got := gridtest.CellAt(s, 2, 0).Style; got != white {
		t.Errorf("a cell outside the view is %+v, want it untouched", got)
	}
}

// TestSurfaceKeepsItsGroundAcrossAResize because it describes the terminal and not
// the contents: a resize blanks the cells, and the terminal is still the same one.
func TestSurfaceKeepsItsGroundAcrossAResize(t *testing.T) {
	ground := grid.Ground{BG: grid.RGBColor(0x1A, 0x1B, 0x26)}
	s := grid.NewSurface(2, 1)
	s.SetGround(ground)
	s.Resize(4, 2)
	if got := s.Ground(); got != ground {
		t.Errorf("ground = %+v, want it to survive a resize", got)
	}
	if got := s.View().Ground(); got != ground {
		t.Errorf("a view onto it reports %+v", got)
	}
}

func TestAFrameCarriesTheGroundAcrossTheSwap(t *testing.T) {
	ground := grid.Ground{FG: grid.RGBColor(0xFF, 0xFF, 0xFF), BG: grid.RGBColor(0, 0, 0)}
	for name, canvas := range map[string]interface {
		regionCanvas
		SetGround(ground grid.Ground)
	}{"screen": grid.NewScreen(2, 1), "inline": grid.NewInline(2, 1)} {
		t.Run(name, func(t *testing.T) {
			canvas.SetGround(ground)
			for frame := range 3 {
				view := canvas.Frame()
				if got := view.Ground(); got != ground {
					t.Fatalf("frame %d was drawn against %+v", frame, got)
				}
				view.Text(0, 0, "x", grid.Style{})
				if err := flushCanvas(canvas, io.Discard); err != nil {
					t.Fatalf("flushing frame %d: %v", frame, err)
				}
			}
		})
	}
}

func TestFirstFrameRepaintsAndAnIdenticalFrameIsSilent(t *testing.T) {
	s := grid.NewScreen(4, 1)
	draw := func(v grid.View) { v.Text(0, 0, "abcd", grid.Style{}) }

	first := flush(t, s, grid.Cursor{}, draw)
	if !strings.Contains(first, "abcd") {
		t.Fatalf("first frame = %q, want the content painted", first)
	}
	// An unchanged frame writes nothing: not the cells, not the frame markers,
	// and above all not a cursor command, which would restart the blink.
	if second := flush(t, s, grid.Cursor{}, draw); second != "" {
		t.Fatalf("unchanged frame wrote %q, want silence", second)
	}
}

func TestDiffWritesOnlyWhatChanged(t *testing.T) {
	s := grid.NewScreen(10, 2)
	flush(t, s, grid.Cursor{}, func(v grid.View) {
		v.Text(0, 0, "unchanged", grid.Style{})
		v.Text(0, 1, "before", grid.Style{})
	})
	out := flush(t, s, grid.Cursor{}, func(v grid.View) {
		v.Text(0, 0, "unchanged", grid.Style{})
		v.Text(0, 1, "beFore", grid.Style{})
	})

	if !strings.Contains(out, "F") {
		t.Fatalf("frame = %q, want the changed cell", out)
	}
	if strings.Contains(out, "unchanged") {
		t.Fatalf("frame = %q, want the untouched row left alone", out)
	}
	// Hyperlink close, the reset pair, one position, and one glyph.
	if len(out) > 27 {
		t.Fatalf("frame = %q (%d bytes), want a minimal stream", out, len(out))
	}
}

func TestCursorCommands(t *testing.T) {
	s := grid.NewScreen(4, 2)
	at := func(x, y int) grid.Cursor { return grid.Cursor{Visible: true, Pos: image.Pt(x, y)} }

	first := flush(t, s, at(1, 0), func(v grid.View) { v.Text(0, 0, "ab", grid.Style{}) })
	if !strings.Contains(first, "\x1b[?25h") {
		t.Fatalf("first frame = %q, want the cursor shown", first)
	}

	// Same cursor, same cells: silence, so the blink timer survives.
	if out := flush(t, s, at(1, 0), func(v grid.View) { v.Text(0, 0, "ab", grid.Style{}) }); out != "" {
		t.Fatalf("idle frame = %q, want silence", out)
	}
	// Moved: repositioned, and not re-shown.
	out := flush(t, s, at(2, 1), func(v grid.View) { v.Text(0, 0, "ab", grid.Style{}) })
	if !strings.Contains(out, "\x1b[2;3H") {
		t.Fatalf("frame = %q, want the cursor moved to row 2 column 3", out)
	}
	if strings.Contains(out, "\x1b[?25h") {
		t.Fatalf("frame = %q, want no redundant show", out)
	}
	// Hidden: one command, and nothing else.
	out = flush(t, s, grid.Cursor{}, func(v grid.View) { v.Text(0, 0, "ab", grid.Style{}) })
	if out != "\x1b[?25l" {
		t.Fatalf("frame = %q, want only the hide", out)
	}
}

func TestCursorStyleIsPartOfTheFrameDiff(t *testing.T) {
	s := grid.NewScreen(4, 1)
	bar := grid.Cursor{
		Visible: true, Pos: image.Pt(1, 0),
		Style: grid.CursorStyle{Shape: grid.CursorBar, Blink: true},
	}
	first := flush(t, s, bar, nil)
	if !strings.Contains(first, "\x1b[5 q") {
		t.Fatalf("first frame = %q, want a blinking bar", first)
	}
	if idle := flush(t, s, bar, nil); idle != "" {
		t.Fatalf("unchanged cursor wrote %q", idle)
	}

	underline := bar
	underline.Style = grid.CursorStyle{Shape: grid.CursorUnderline}
	if changed := flush(t, s, underline, nil); changed != "\x1b[4 q" {
		t.Fatalf("style change = %q, want only a steady underline", changed)
	}
	if got := s.Cursor(); got != underline {
		t.Fatalf("committed cursor = %+v, want %+v", got, underline)
	}
}

func TestTheTerminalDefaultCursorIgnoresBlink(t *testing.T) {
	s := grid.NewScreen(2, 1)
	view := s.Frame()
	view.PlaceCursor(0, 0, grid.CursorStyle{Shape: grid.CursorReset, Blink: true})
	if got := s.Cursor().Style; got != (grid.CursorStyle{}) {
		t.Fatalf("cursor style = %+v, want the zero default", got)
	}
}

func TestWritingCellsReanchorsAnUnmovedCursor(t *testing.T) {
	s := grid.NewScreen(6, 1)
	cursor := grid.Cursor{Visible: true, Pos: image.Pt(0, 0)}
	flush(t, s, cursor, func(v grid.View) { v.Text(0, 0, "aa", grid.Style{}) })

	// The glyph left the terminal's cursor after it, so the frame has to say
	// where the cursor belongs even though it did not move.
	out := flush(t, s, cursor, func(v grid.View) { v.Text(0, 0, "ab", grid.Style{}) })
	if strings.Count(out, "\x1b[1;1H") != 1 {
		t.Fatalf("frame = %q, want the cursor re-anchored once", out)
	}
}

func TestResizeRepaintsInFull(t *testing.T) {
	s := grid.NewScreen(4, 1)
	flush(t, s, grid.Cursor{}, func(v grid.View) { v.Text(0, 0, "abcd", grid.Style{}) })
	s.Resize(6, 1)
	out := flush(t, s, grid.Cursor{}, func(v grid.View) { v.Text(0, 0, "abcd", grid.Style{}) })
	if !strings.Contains(out, "abcd") {
		t.Fatalf("frame after resize = %q, want a full repaint", out)
	}
}

func TestScrollUsesTheTerminalsOwnShift(t *testing.T) {
	const w, h = 24, 10
	s := grid.NewScreen(w, h)
	rows := []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel", "india", "juliett"}
	flush(t, s, grid.Cursor{}, func(v grid.View) {
		for y, r := range rows {
			v.Text(0, y, r, grid.Style{})
		}
	})

	// The same content one row higher, with a new row at the bottom: a pure shift.
	out := flush(t, s, grid.Cursor{}, func(v grid.View) {
		for y := range h - 1 {
			v.Text(0, y, rows[y+1], grid.Style{})
		}
		v.Text(0, h-1, "kilo", grid.Style{})
	})
	if !strings.Contains(out, "\x1b[1S") {
		t.Fatalf("frame = %q, want the terminal asked to scroll", out)
	}
	if !strings.Contains(out, "kilo") {
		t.Fatalf("frame = %q, want the exposed row painted", out)
	}
	for _, carried := range rows[1:] {
		if strings.Contains(out, carried) {
			t.Fatalf("frame = %q, want %q carried by the scroll rather than repainted", out, carried)
		}
	}
}

func TestScrollIsRefusedWhenItWouldCostMore(t *testing.T) {
	s := grid.NewScreen(64, 3)
	prefix := strings.Repeat("x", 55)
	draw := func(v grid.View, labels string) {
		for row, label := range labels {
			v.Text(0, row, prefix+string(label), grid.Style{})
		}
	}
	flush(t, s, grid.Cursor{}, func(v grid.View) { draw(v, "abc") })
	out := flush(t, s, grid.Cursor{}, func(v grid.View) { draw(v, "bcd") })
	if strings.Contains(out, "\x1b[1S") || strings.Contains(out, prefix) ||
		!strings.Contains(out, "b") || !strings.Contains(out, "c") || !strings.Contains(out, "d") {
		t.Fatalf("frame = %q, want only the three changed suffixes repainted", out)
	}
}

func TestScrollCarriesHyperlinksWithoutResendingTheirTargets(t *testing.T) {
	s := grid.NewScreen(12, 3)
	s.SetDepth(grid.NoColor)
	draw := func(v grid.View, labels string) {
		for row, label := range labels {
			v.Text(0, row, string(label), grid.Style{FG: grid.RGBColor(12, 34, 56)})
			v.Link(0, row, 1, "https://example.test/documents/"+string(label))
		}
	}
	flush(t, s, grid.Cursor{}, func(v grid.View) { draw(v, "abc") })
	out := flush(t, s, grid.Cursor{}, func(v grid.View) { draw(v, "bcd") })
	if !strings.Contains(out, "\x1b[1S") || !strings.Contains(out, "/documents/d") ||
		strings.Contains(out, "/documents/b") || strings.Contains(out, "/documents/c") || strings.Contains(out, "38;2") {
		t.Fatalf("unexpected output for scrolling links on a monochrome screen: %q", out)
	}
}

func TestHyperlinksOpenAndClose(t *testing.T) {
	s := grid.NewScreen(10, 1)
	out := flush(t, s, grid.Cursor{}, func(v grid.View) {
		v.Text(0, 0, "link", grid.Style{})
		v.Link(0, 0, 4, "https://example.test/x")
	})
	opens := hyperlinkOpens(out)
	if len(opens) != 1 || opens[0].target != "https://example.test/x" || opens[0].id == "" {
		t.Fatalf("frame = %q, want the hyperlink opened once with an id", out)
	}
	if strings.LastIndex(out, "\x1b]8;id=") > strings.LastIndex(out, "\x1b]8;;\x1b\\") {
		t.Fatalf("frame = %q, want no hyperlink left open at the end", out)
	}
}

type hyperlinkOpen struct{ id, target string }

var hyperlinkOpenPattern = regexp.MustCompile("\x1b\\]8;id=([^;]*);([^\x1b]+)\x1b\\\\")

func hyperlinkOpens(out string) []hyperlinkOpen {
	var opens []hyperlinkOpen
	for _, match := range hyperlinkOpenPattern.FindAllStringSubmatch(out, -1) {
		opens = append(opens, hyperlinkOpen{id: match[1], target: match[2]})
	}
	return opens
}

// A full-screen frame reaches the terminal in pieces: a link broken onto the next
// row, then only the part a later frame changed. Without an id, VTE and tmux give
// each OSC 8 an identity of its own and hover underlines the pieces separately.
func TestAHyperlinkKeepsOneIdentityWhereverItIsPainted(t *testing.T) {
	const target, other = "https://example.test/wrapped", "https://example.test/other"
	s := grid.NewScreen(6, 3)
	draw := func(tail string) func(grid.View) {
		return func(v grid.View) {
			v.Text(0, 0, "abcdef", grid.Style{})
			v.Link(0, 0, 6, target)
			v.Text(0, 1, tail, grid.Style{})
			v.Link(0, 1, 2, target)
			v.Text(0, 2, "zz", grid.Style{})
			v.Link(0, 2, 2, other)
		}
	}
	opens := hyperlinkOpens(flush(t, s, grid.Cursor{}, draw("gh")))
	repainted := hyperlinkOpens(flush(t, s, grid.Cursor{}, draw("GH")))
	if len(repainted) != 1 || repainted[0].target != target {
		t.Fatalf("the repaint opened %+v, want only the changed piece of %q", repainted, target)
	}
	ids := map[string]string{}
	for _, open := range append(opens, repainted...) {
		if id, seen := ids[open.target]; seen && id != open.id {
			t.Fatalf("%q was opened as %q and as %q", open.target, id, open.id)
		}
		ids[open.target] = open.id
	}
	if ids[target] == "" || ids[target] == ids[other] {
		t.Fatalf("ids = %v, want one per destination", ids)
	}
}

func TestHyperlinkTargetsReachTheWireAsPrintableASCII(t *testing.T) {
	for _, tc := range []struct{ target, wire string }{
		{"https://例子.test/终端?q=a b", "https://%E4%BE%8B%E5%AD%90.test/%E7%BB%88%E7%AB%AF?q=a%20b"},
		// Already a URI: its escapes are not escaped again.
		{"https://example.test/%E7%BB%88?q=a%20b", "https://example.test/%E7%BB%88?q=a%20b"},
	} {
		s := grid.NewSurface(4, 1)
		v := s.View()
		v.Text(0, 0, "link", grid.Style{})
		v.Link(0, 0, 4, tc.target)
		if opens := hyperlinkOpens(grid.EncodeRow(s.Row(0), grid.TrueColor)); len(opens) != 1 || opens[0].target != tc.wire {
			t.Errorf("%q opened as %+v, want %q", tc.target, opens, tc.wire)
		}
		if got := s.Row(0)[0].Link; got != tc.target {
			t.Errorf("the cell holds %q, want the destination as given, %q", got, tc.target)
		}
	}
}

func TestHyperlinkTargetWithControlBytesIsDropped(t *testing.T) {
	s := grid.NewScreen(10, 1)
	// A target carrying the string terminator could close the sequence early and
	// have what follows read as terminal commands. Cells can be filled from tool
	// output, so this is a trust boundary rather than a formatting nicety.
	out := flush(t, s, grid.Cursor{}, func(v grid.View) {
		v.Text(0, 0, "x", grid.Style{})
		v.Link(0, 0, 1, "https://ok\x1b\\\x1b]0;pwned\x07")
	})
	if strings.Contains(strings.ReplaceAll(out, "\x1b]8;;\x1b\\", ""), "\x1b]8;;") {
		t.Fatalf("frame = %q, want the unsafe target dropped", out)
	}
	if !strings.Contains(out, "x") {
		t.Fatalf("frame = %q, want the text still painted", out)
	}
}

func TestStyleIsStatedOncePerRun(t *testing.T) {
	s := grid.NewScreen(8, 1)
	red := grid.Style{FG: grid.RGBColor(255, 0, 0)}
	out := flush(t, s, grid.Cursor{}, func(v grid.View) { v.Text(0, 0, "abcd", red) })
	// One SGR for the run, plus the frame's opening and closing resets.
	if got := strings.Count(out, "\x1b[0;38;2;255;0;0m"); got != 1 {
		t.Fatalf("frame = %q, want one style statement, got %d", out, got)
	}
}

// sgrSequences finds the style statements in a frame. Everything else the renderer
// emits — cursor positions, mode changes, the cursor shape — is addressed elsewhere.
var sgrSequences = regexp.MustCompile(`\x1b\[0[0-9;]*m`)

// TestStyleIsComparedAfterColourDepthIsApplied. Four truecolor reds are four colours
// on a terminal that can show them, one palette entry on terminals that cannot, and
// no colour at all without one. The comparison that decides whether to restate a
// style has to be the representation the terminal receives, because restating a style
// it already holds costs bytes and changes nothing on screen.
//
// The truecolor row is the half that keeps this honest: collapsing everything would
// satisfy the other three rows and lose colours the terminal was able to draw.
func TestStyleIsComparedAfterColourDepthIsApplied(t *testing.T) {
	styles := []grid.Style{
		{FG: grid.RGBColor(128, 0, 0)},
		{FG: grid.RGBColor(130, 0, 0)},
		{FG: grid.RGBColor(132, 0, 0)},
		{FG: grid.RGBColor(134, 0, 0)},
	}
	// Every frame opens and closes with a reset, so one statement is the fewest a
	// coloured frame can hold and two is the fewest a colourless one can.
	for _, test := range []struct {
		name  string
		depth grid.Depth
		want  int
	}{
		{name: "distinct colours stay distinct", depth: grid.TrueColor, want: 6},
		{name: "one palette entry is stated once", depth: grid.Depth256, want: 3},
		{name: "one ANSI colour is stated once", depth: grid.Depth16, want: 3},
		{name: "colourless states no colour", depth: grid.NoColor, want: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			screen := grid.NewScreen(len(styles), 1)
			screen.SetDepth(test.depth)
			out := flush(t, screen, grid.Cursor{}, func(v grid.View) {
				for x, style := range styles {
					v.Text(x, 0, "x", style)
				}
			})
			if got := len(sgrSequences.FindAllString(out, -1)); got != test.want {
				t.Fatalf("frame = %q, want %d style statements, got %d", out, test.want, got)
			}
		})
	}
}

// TestAttributesWithNoTerminalCodeDoNotRestateAStyle covers the other half of what a
// style becomes on the wire. An attribute this renderer has no SGR code for is never
// emitted, so two styles differing only in one are the same style to the terminal and
// the second must not provoke a sequence that would say exactly what is already true.
func TestAttributesWithNoTerminalCodeDoNotRestateAStyle(t *testing.T) {
	const unmapped grid.Attr = 1 << 7

	screen := grid.NewScreen(6, 1)
	out := flush(t, screen, grid.Cursor{}, func(v grid.View) {
		v.Text(0, 0, "abc", grid.Style{Attr: grid.Bold})
		v.Text(3, 0, "def", grid.Style{Attr: grid.Bold | unmapped})
	})
	if got := strings.Count(out, "\x1b[0;1m"); got != 1 {
		t.Fatalf("frame = %q, want one bold statement, got %d", out, got)
	}
	if !strings.Contains(out, "abcdef") {
		t.Fatalf("frame = %q, want both runs under one style statement", out)
	}
}

func TestEncodeRowContainsItsAppearanceWithoutAbsolutePositioning(t *testing.T) {
	s := grid.NewSurface(6, 1)
	v := s.View()
	v.Text(0, 0, "hi", grid.Style{FG: grid.RGBColor(1, 2, 3)})
	v.Link(0, 0, 2, "https://example.test")

	row := grid.EncodeRow(s.Row(0), grid.TrueColor)
	if strings.Contains(row, "\x1b[1;") || strings.Contains(row, "H") {
		t.Fatalf("row = %q, want no absolute cursor positioning", row)
	}
	if strings.LastIndex(row, "\x1b]8;;") > strings.LastIndex(row, "\x1b]8;;\x1b\\") {
		t.Fatalf("row = %q, want no hyperlink left open", row)
	}
	if !strings.Contains(row, "hi") {
		t.Fatalf("row = %q, want the text", row)
	}
	// Trailing blanks are not printed: they cost bytes for nothing and, on a
	// full-width row, wrap the cursor before the caller asked it to.
	if strings.HasSuffix(row, " ") {
		t.Fatalf("row = %q, want the blank tail dropped", row)
	}
}

func TestEncodeRowSkipsTrailingHalvesOfWideClusters(t *testing.T) {
	s := grid.NewSurface(4, 1)
	s.View().Text(0, 0, "中文", grid.Style{})
	if got := grid.EncodeRow(s.Row(0), grid.TrueColor); got != rowAppearanceStart+"中文"+rowAppearanceEnd {
		t.Fatalf("row = %q, want each wide cluster emitted once", got)
	}
}

func TestEncodeRowDoesNotEmitAnAtomPastItsSlice(t *testing.T) {
	s := grid.NewSurface(8, 1)
	s.View().Text(0, 0, "あﾞ xyz", grid.Style{})
	row := s.Row(0)
	tests := []struct {
		name string
		end  int
		want string
	}{
		{name: "one visible column", end: 1, want: " "},
		{name: "two visible columns", end: 2, want: "  "},
		{name: "complete atom", end: 3, want: "あﾞ"},
		{name: "complete row", end: 8, want: "あﾞ xyz"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := grid.EncodeRow(row[:test.end], grid.TrueColor); got != rowAppearanceStart+test.want+rowAppearanceEnd {
				t.Fatalf("EncodeRow(row[:%d]) = %q, want %q", test.end, got, test.want)
			}
		})
	}
}

func TestEncodeRowDropsAppearanceThatCannotOwnATruncatedAtom(t *testing.T) {
	s := grid.NewSurface(3, 1)
	v := s.View()
	v.Text(0, 0, "あﾞ", grid.Style{FG: grid.RGBColor(1, 2, 3)})
	v.Link(0, 0, 3, "https://example.test")

	got := grid.EncodeRow(s.Row(0)[:2], grid.TrueColor)
	if strings.Contains(got, "あ") || strings.Contains(got, "ﾞ") {
		t.Fatalf("truncated row = %q, want no partial display atom", got)
	}
	if strings.Contains(got, "https://example.test") {
		t.Fatalf("truncated row = %q, want no hyperlink owned by an omitted atom", got)
	}
	if strings.Count(got, " ") != 2 {
		t.Fatalf("truncated row = %q, want two visible blank columns", got)
	}
}

// failWriter fails after letting n bytes through.
type failWriter struct{ n int }

func (w *failWriter) Write(p []byte) (int, error) {
	if w.n <= 0 {
		return 0, errWrite
	}
	w.n -= len(p)
	return len(p), nil
}

var errWrite = &writeError{}

type writeError struct{}

func (*writeError) Error() string { return "write failed" }

func TestFailedScreenPublicationEndsTheSession(t *testing.T) {
	s := grid.NewScreen(4, 1)
	s.Frame().Text(0, 0, "abcd", grid.Style{})
	if err := s.Flush(&failWriter{}); !errors.Is(err, errWrite) {
		t.Fatalf("Flush = %v", err)
	}
	s.Invalidate()
	s.Frame().Text(0, 0, "later", grid.Style{})
	var out bytes.Buffer
	if err := s.Flush(&out); !errors.Is(err, errWrite) || out.Len() != 0 {
		t.Fatalf("ended session: err=%v bytes=%q", err, out.String())
	}
}

func TestInvalidateForcesAFullRepaint(t *testing.T) {
	s := grid.NewScreen(4, 1)
	draw := func(v grid.View) { v.Text(0, 0, "abcd", grid.Style{}) }
	flush(t, s, grid.Cursor{Visible: true}, draw)
	s.Invalidate()
	out := flush(t, s, grid.Cursor{Visible: true}, draw)
	if !strings.Contains(out, "abcd") || !strings.Contains(out, "\x1b[?25h") {
		t.Fatalf("frame after Invalidate = %q, want everything re-stated", out)
	}
}

func TestCopyRowsLiftsRowsBetweenSurfaces(t *testing.T) {
	src := grid.NewSurface(4, 4)
	for y := range 4 {
		src.View().Text(0, y, strings.Repeat(string(rune('a'+y)), 4), grid.Style{})
	}
	dst := grid.NewSurface(4, 2)
	dst.CopyRows(src, 2, 0, 2)
	if got := gridtest.Row(dst, 0); got != "cccc" {
		t.Fatalf("row 0 = %q", got)
	}
	if got := gridtest.Row(dst, 1); got != "dddd" {
		t.Fatalf("row 1 = %q", got)
	}
	// Out-of-range rows are skipped rather than fatal, which is what lets a
	// caller lift the visible slice of an over-tall item into place.
	dst.CopyRows(src, 3, 1, 4)
	if got := gridtest.Row(dst, 1); got != "dddd" {
		t.Fatalf("row 1 = %q, want the copy to have stopped at the edge", got)
	}
}

func TestControlCharactersNeverReachACell(t *testing.T) {
	// Cells are filled from tool output and model output. A control byte stored in
	// one would be written to the terminal verbatim on the next repaint: a tab or
	// carriage return would move the cursor out from under the renderer, and an
	// escape would begin a sequence the terminal obeys.
	s := grid.NewSurface(20, 1)
	s.View().Text(0, 0, "a\x1b]0;title\x07b\tc\rd", grid.Style{})

	for x := range 20 {
		if c := gridtest.CellAt(s, x, 0); strings.ContainsAny(c.Content(), "\x1b\x07\t\r") {
			t.Fatalf("cell %d holds a control character: %q", x, c.Content())
		}
	}
	if got := gridtest.Row(s, 0); got != "a]0;titlebcd........" {
		t.Fatalf("row = %q, want only the printable characters, none of them shifted", got)
	}
}

func TestControlCharactersAreNotFoldedIntoTheCellBefore(t *testing.T) {
	// A zero-width cluster joins the cell to its left, and a control character
	// measures zero. Folding one in would smuggle it into a cell that looks
	// printable.
	s := grid.NewSurface(4, 1)
	s.View().Text(0, 0, "a\x1b", grid.Style{})
	if got := gridtest.CellAt(s, 0, 0).Content(); got != "a" {
		t.Fatalf("cell 0 = %q, want the escape dropped rather than appended", got)
	}
}

func TestTheCursorBelongsToWhoeverDrawsIt(t *testing.T) {
	s := grid.NewScreen(20, 5)
	// A widget speaks in its own coordinates; nobody in between carries the answer.
	out := flush(t, s, grid.Cursor{}, func(v grid.View) {
		v.Sub(grid.Area(4, 2, 10, 1)).PlaceCursor(3, 0, grid.CursorStyle{})
	})
	if !strings.Contains(out, "\x1b[3;8H") {
		t.Fatalf("frame = %q, want the cursor at row 3 column 8", out)
	}
	if !strings.Contains(out, "\x1b[?25h") {
		t.Fatalf("frame = %q, want the cursor shown", out)
	}
}

func TestAFrameNobodyPlacedTheCursorInHasNoCursor(t *testing.T) {
	s := grid.NewScreen(8, 1)
	out := flush(t, s, grid.Cursor{}, func(v grid.View) { v.Text(0, 0, "text", grid.Style{}) })
	if !strings.Contains(out, "\x1b[?25l") {
		t.Fatalf("frame = %q, want the cursor hidden when nothing owns it", out)
	}
}

func TestAWidgetScrolledOffScreenCannotMoveTheCursor(t *testing.T) {
	s := grid.NewScreen(10, 2)
	out := flush(t, s, grid.Cursor{}, func(v grid.View) {
		// The box starts past the right edge, so it has nowhere to draw and no say
		// over the cursor either.
		v.Sub(grid.Area(20, 0, 5, 1)).PlaceCursor(0, 0, grid.CursorStyle{})
	})
	if strings.Contains(out, "\x1b[?25h") {
		t.Fatalf("frame = %q, want no cursor from a view with nowhere to draw", out)
	}
}

func TestPlacingTheCursorOnAPlainSurfaceIsHarmless(_ *testing.T) {
	// A scratch surface is not a frame. Placing a cursor there means nothing, and
	// meaning nothing is not the same as being an error.
	grid.NewSurface(4, 1).View().PlaceCursor(1, 0, grid.CursorStyle{})
}

func TestASurfaceCanBeReadAsText(t *testing.T) {
	// The way out for a program with no terminal: output being piped, a run under a
	// build server, a transcript written to a file.
	rows := grid.Render(12, 3, func(v grid.View) {
		v.Text(0, 0, "hello 世界", grid.Style{FG: grid.RGBColor(255, 0, 0)})
		v.Text(2, 2, "indented", grid.Style{})
	})
	want := []string{"hello 世界", "", "  indented"}
	for i := range want {
		if rows[i] != want[i] {
			t.Fatalf("row %d is %q, want %q", i, rows[i], want[i])
		}
	}
	// A wide cluster is written once and not twice: it is one thing that takes two
	// columns, and text has no columns.
	if got := len([]rune(rows[0])); got != 8 {
		t.Fatalf("the row came to %d runes, want the text back as it was written", got)
	}
	if len(rows) != 3 {
		t.Fatalf("%d rows, want one per row of the surface", len(rows))
	}
}

// picture is something that writes itself into a region of a frame, recording what
// it was asked to do so a test can state the lifecycle rather than the bytes.
type picture struct {
	name string
	log  *[]string
}

type falliblePicture struct {
	paintErr error
	eraseErr error
}

func (p *falliblePicture) Paint(w grid.PaintContext) error {
	if p.paintErr != nil {
		return p.paintErr
	}
	_, err := io.WriteString(w, "<picture>")
	return err
}

func (p *falliblePicture) Erase(w grid.PaintContext) error {
	if p.eraseErr != nil {
		return p.eraseErr
	}
	_, err := io.WriteString(w, "</picture>")
	return err
}

type regionCanvas interface {
	Frame() grid.View
}

type brokenShortWriter struct {
	bytes.Buffer
	limit int
}

func (w *brokenShortWriter) Write(p []byte) (int, error) {
	return w.Buffer.Write(p[:min(len(p), w.limit)])
}

func TestCanvasesRejectShortWritesWithoutSettling(t *testing.T) {
	for name, makeCanvas := range map[string]func() regionCanvas{
		"screen": func() regionCanvas { return grid.NewScreen(10, 4) },
		"inline": func() regionCanvas { return grid.NewInline(10, 4) },
	} {
		t.Run(name, func(t *testing.T) {
			canvas := makeCanvas()
			canvas.Frame().Text(0, 0, "complete", grid.Style{})
			broken := &brokenShortWriter{limit: 3}
			if err := flushCanvas(canvas, broken); !errors.Is(err, io.ErrShortWrite) {
				t.Fatalf("Flush error = %v, want io.ErrShortWrite", err)
			}
			if broken.Len() != 3 {
				t.Fatalf("broken writer received %d bytes, want its accepted prefix", broken.Len())
			}

			var out bytes.Buffer
			canvas.Frame().Text(0, 0, "complete", grid.Style{})
			if err := flushCanvas(canvas, &out); !errors.Is(err, io.ErrShortWrite) || out.Len() != 0 {
				t.Fatalf("partial publication resumed: err=%v bytes=%q", err, out.String())
			}
		})
	}
}

func TestAPainterFailureDoesNotPublishOrSettleTheFrame(t *testing.T) {
	cause := errors.New("picture transport failed")
	for name, makeCanvas := range map[string]func() regionCanvas{
		"screen": func() regionCanvas { return grid.NewScreen(10, 4) },
		"inline": func() regionCanvas { return grid.NewInline(10, 4) },
	} {
		t.Run(name, func(t *testing.T) {
			canvas := makeCanvas()
			picture := &falliblePicture{paintErr: cause}
			var out bytes.Buffer
			draw := func() {
				canvas.Frame().Paint(grid.Area(1, 1, 4, 2), 1, picture)
			}

			draw()
			if err := flushCanvas(canvas, &out); !errors.Is(err, cause) {
				t.Fatalf("Flush error = %v, want painter cause", err)
			}
			if out.Len() != 0 {
				t.Fatalf("failed logical frame reached the terminal: %q", out.String())
			}

			picture.paintErr = nil
			draw()
			if err := flushCanvas(canvas, &out); err != nil {
				t.Fatalf("retry: %v", err)
			}
			if !strings.Contains(out.String(), "<picture>") {
				t.Fatalf("the unsettled picture was not painted by the next frame: %q", out.String())
			}
		})
	}
}

func TestAPainterEraseFailureKeepsTheOldRegionUnsettled(t *testing.T) {
	cause := errors.New("picture erase failed")
	for name, makeCanvas := range map[string]func() regionCanvas{
		"screen": func() regionCanvas { return grid.NewScreen(10, 4) },
		"inline": func() regionCanvas { return grid.NewInline(10, 4) },
	} {
		t.Run(name, func(t *testing.T) {
			canvas := makeCanvas()
			picture := &falliblePicture{}
			var out bytes.Buffer

			canvas.Frame().Paint(grid.Area(1, 1, 4, 2), 1, picture)
			if err := flushCanvas(canvas, &out); err != nil {
				t.Fatalf("opening frame: %v", err)
			}
			out.Reset()

			picture.eraseErr = cause
			canvas.Frame()
			if err := flushCanvas(canvas, &out); !errors.Is(err, cause) {
				t.Fatalf("Flush error = %v, want erase cause", err)
			}
			if out.Len() != 0 {
				t.Fatalf("failed erase frame reached the terminal: %q", out.String())
			}

			picture.eraseErr = nil
			canvas.Frame()
			if err := flushCanvas(canvas, &out); err != nil {
				t.Fatalf("retry: %v", err)
			}
			if !strings.Contains(out.String(), "</picture>") {
				t.Fatalf("the unsettled region was not erased by the next frame: %q", out.String())
			}
		})
	}
}

func TestChangingOnlyAPaintRegionStillProducesAFrame(t *testing.T) {
	for name, makeCanvas := range map[string]func() regionCanvas{
		"screen": func() regionCanvas { return grid.NewScreen(10, 4) },
		"inline": func() regionCanvas { return grid.NewInline(10, 4) },
	} {
		t.Run(name, func(t *testing.T) {
			var log []string
			first := picture{name: "first", log: &log}
			second := picture{name: "second", log: &log}
			canvas := makeCanvas()
			var out bytes.Buffer

			canvas.Frame().Paint(grid.Area(1, 1, 4, 2), 1, first)
			testcheck.NoError(t, flushCanvas(canvas, &out))
			log = nil
			out.Reset()

			// The cells, bounds and cursor are unchanged; identity is the only
			// difference and is still enough to replace what the terminal remembers.
			canvas.Frame().Paint(grid.Area(1, 1, 4, 2), 2, second)
			testcheck.NoError(t, flushCanvas(canvas, &out))
			if got := strings.Join(log, ","); got != "erase first,paint second 4x2" {
				t.Fatalf("region operations = %q", got)
			}
		})
	}
}

func TestAZeroPaintIdentityNeverClaimsThePreviousFrame(t *testing.T) {
	for name, makeCanvas := range map[string]func() regionCanvas{
		"screen": func() regionCanvas { return grid.NewScreen(10, 4) },
		"inline": func() regionCanvas { return grid.NewInline(10, 4) },
	} {
		t.Run(name, func(t *testing.T) {
			var log []string
			canvas := makeCanvas()
			var out bytes.Buffer
			draw := func() {
				canvas.Frame().Paint(grid.Area(1, 1, 4, 2), 0, picture{name: "live", log: &log})
				testcheck.NoError(t, flushCanvas(canvas, &out))
			}

			draw()
			log = nil
			out.Reset()
			draw()
			if got := strings.Join(log, ","); got != "erase live,paint live 4x2" {
				t.Fatalf("second zero-identity frame did %q, want erase and paint", got)
			}
		})
	}
}

func (p picture) Paint(w grid.PaintContext) error {
	size := w.Size()
	*p.log = append(*p.log, fmt.Sprintf("paint %s %dx%d", p.name, size.X, size.Y))
	_, err := io.WriteString(w, "<"+p.name+">")
	return err
}

func (p picture) Erase(w grid.PaintContext) error {
	*p.log = append(*p.log, "erase "+p.name)
	_, err := io.WriteString(w, "</"+p.name+">")
	return err
}

func TestAFrameKeepsRoomForSomethingItCannotDraw(t *testing.T) {
	// What a cell cannot hold: a picture, a plot in pixels, anything whose contents
	// are bytes the terminal understands and the grid does not.
	var log []string
	s := grid.NewScreen(10, 4)
	var out bytes.Buffer

	draw := func(at image.Rectangle, id uint64, name string) {
		v := s.Frame()
		v.Text(0, 0, "caption", grid.Style{})
		v.Paint(at, id, picture{name: name, log: &log})
		testcheck.NoError(t, s.Flush(&out))
	}

	box := grid.Area(1, 1, 6, 3)
	draw(box, 1, "a")
	if len(log) != 1 || log[0] != "paint a 6x3" {
		t.Fatalf("the first frame did %v", log)
	}
	if !strings.Contains(out.String(), "<a>") {
		t.Fatalf("what it painted never reached the terminal: %q", out.String())
	}

	// The same thing in the same place is not painted again: an unchanged frame is
	// silent about its regions as it is about its cells.
	log = nil
	draw(box, 1, "a")
	if len(log) != 0 {
		t.Fatalf("an unchanged region did %v", log)
	}

	// Moved is erased and painted again, in that order: a terminal that remembers
	// what it was shown would otherwise hold both until the old one was taken away.
	log = nil
	draw(grid.Area(2, 1, 6, 3), 1, "a")
	if len(log) != 2 || log[0] != "erase a" || log[1] != "paint a 6x3" {
		t.Fatalf("a region that moved did %v", log)
	}

	// A different picture in the same place replaces it, and a frame that asks for
	// none takes it away.
	log = nil
	draw(grid.Area(2, 1, 6, 3), 2, "b")
	if len(log) != 2 || log[0] != "erase a" || log[1] != "paint b 6x3" {
		t.Fatalf("a region that changed did %v", log)
	}
	log = nil
	v := s.Frame()
	v.Text(0, 0, "caption", grid.Style{})
	testcheck.NoError(t, s.Flush(&out))
	if len(log) != 1 || log[0] != "erase b" {
		t.Fatalf("a region that went away did %v", log)
	}
}

func TestARegionThatDoesNotFitIsNotPainted(t *testing.T) {
	// Half a picture squashed into the part that fits is worse than none: this layer
	// knows how many cells a region has and nothing about what is in it.
	var log []string
	s := grid.NewScreen(10, 4)
	var out bytes.Buffer
	v := s.Frame()
	v.Paint(grid.Area(6, 2, 8, 4), 1, picture{name: "a", log: &log})
	testcheck.NoError(t, s.Flush(&out))
	if len(log) != 0 {
		t.Fatalf("a region hanging off the edge did %v", log)
	}
}

func TestWhatWasPaintedIsSaidAgainAfterAFullRepaint(t *testing.T) {
	// A repaint says nothing about a region: what a terminal remembers being shown is
	// not a cell, and writing over the cells does not undo it. So a resize, or a
	// terminal handed to something else and taken back, starts the region again.
	var log []string
	s := grid.NewScreen(10, 4)
	var out bytes.Buffer
	paint := func() {
		v := s.Frame()
		v.Paint(grid.Area(0, 0, 4, 2), 7, picture{name: "a", log: &log})
		testcheck.NoError(t, s.Flush(&out))
	}
	paint()
	log = nil
	s.Invalidate()
	paint()
	if len(log) != 2 || log[0] != "erase a" || log[1] != "paint a 4x2" {
		t.Fatalf("after a full repaint the region did %v", log)
	}
}

func flushCanvas(canvas regionCanvas, writer io.Writer) error {
	switch canvas := canvas.(type) {
	case *grid.Screen:
		return canvas.Flush(writer)
	case *grid.Inline:
		return canvas.Flush(writer)
	default:
		panic("unknown test canvas")
	}
}

func TestEncodingSlicedAtomsPreservesVisibleColumns(t *testing.T) {
	s := grid.NewSurface(4, 1)
	s.View().Text(0, 0, "界a", grid.Style{})
	row := s.Row(0)
	if got := grid.EncodeRow(row[1:3], grid.TrueColor); got != rowAppearanceStart+" a"+rowAppearanceEnd {
		t.Fatalf("left clip encoded %q, want a blank before a", got)
	}
	joined := []grid.Cell{row[0], row[2]}
	if got := grid.EncodeRow(joined, grid.TrueColor); got != rowAppearanceStart+" a"+rowAppearanceEnd {
		t.Fatalf("incomplete head swallowed its neighbor: %q", got)
	}
}

func TestCellInspectionAndEncodingAgreeOnRefusedLink(t *testing.T) {
	s := grid.NewSurface(1, 1)
	v := s.View()
	v.Link(0, 0, 1, "https://old.test")
	v.Link(0, 0, 1, "https://one\x00two.test")
	c, _ := s.CellAt(0, 0)
	if c.Link != "" {
		t.Fatalf("inspection reports refused destination %q", c.Link)
	}
}
