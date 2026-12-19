package kit_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

func paletteCandidates(t *testing.T, query string) []base.Candidate {
	t.Helper()
	var c base.Commands[struct{}]
	c.Add(base.Command{Name: "new-session", Title: "start again"}, struct{}{})
	c.Add(base.Command{Name: "clear", Title: "empty the screen"}, struct{}{})
	return c.Candidates(query, func(cmd base.Command) string { return cmd.Title })
}

// TestThePaletteShowsWhyEachCommandIsThere. With subsequence matching the reason is
// often several letters apart, and a list of names that all look equally like the
// query tells a user nothing about why any of them is in it.
func TestThePaletteShowsWhyEachCommandIsThere(t *testing.T) {
	th := kit.Dark()
	found := paletteCandidates(t, "ns")
	if len(found) == 0 || found[0].Text != "new-session" {
		t.Fatalf("the query found %+v", found)
	}

	s := grid.NewSurface(40, 2)
	kit.Palette{Candidates: found, Theme: th}.Draw(s.View())

	// "n" of "new" and "s" of "session" are the two matched letters, and only those.
	// The first row is the one under the cursor, so a matched letter on it is the
	// accent over the selection rather than over ordinary text.
	picked := th.Selection.Merge(th.Accent)
	accented := 0
	for x := range 40 {
		if c := gridtest.CellAt(s.View(), x, 0); c.Style == picked {
			accented++
		}
	}
	if accented != 2 {
		t.Errorf("%d characters were picked out, want 2", accented)
	}
	if row := rowOf(s.View(), 0, 40); !strings.HasPrefix(row, "new-session") {
		t.Errorf("the row is %q", row)
	}
}

func TestThePaletteMarksTheSelection(t *testing.T) {
	th := kit.Dark()
	s := grid.NewSurface(40, 2)
	kit.Palette{
		Candidates: paletteCandidates(t, ""),
		Selected:   1,
		Theme:      th,
		Glyphs:     kit.ASCII(),
	}.Draw(s.View())

	if got := rowOf(s.View(), 1, 40); !strings.HasPrefix(got, kit.ASCII().Marker+" ") {
		t.Errorf("the selected row is %q, want the marker", got)
	}
	if got := rowOf(s.View(), 0, 40); strings.HasPrefix(got, kit.ASCII().Marker) {
		t.Errorf("an unselected row is %q", got)
	}
	// And the names stay in line, because the marker's width is held clear on every
	// row rather than only on the one that has it.
	if strings.Index(rowOf(s.View(), 0, 40), "new") != strings.Index(rowOf(s.View(), 1, 40), "clear") {
		t.Error("the names are not in line")
	}
}

func TestThePaletteSaysWhenNothingMatched(t *testing.T) {
	// Nothing at all leaves the space blank, which reads as a bug rather than as an
	// answer.
	s := grid.NewSurface(40, 2)
	kit.Palette{Candidates: nil}.Draw(s.View())
	if got := rowOf(s.View(), 0, 40); !strings.Contains(got, "no matching command") {
		t.Errorf("the row is %q, want the palette to say so in words", got)
	}
	// And a caller with something better to say says it.
	s.Reset()
	kit.Palette{Candidates: nil, Empty: "nothing here"}.Draw(s.View())
	if got := rowOf(s.View(), 0, 40); !strings.Contains(got, "nothing here") {
		t.Errorf("the row is %q", got)
	}
}

func TestThePaletteIsAtLeastOneRowTall(t *testing.T) {
	// The message needs somewhere to go.
	if got := (kit.Palette{}).HeightForWidth(40); got != 1 {
		t.Errorf("an empty palette measures %d rows, want 1", got)
	}
	if got := (kit.Palette{Candidates: paletteCandidates(t, "")}).HeightForWidth(40); got != 2 {
		t.Errorf("measured %d rows for two commands", got)
	}
}

func TestThePaletteDrawsIntoWhateverItIsGiven(t *testing.T) {
	found := paletteCandidates(t, "")
	// Narrower than a name, shorter than the list, and nothing at all.
	kit.Palette{Candidates: found}.Draw(grid.NewSurface(4, 1).View())
	kit.Palette{Candidates: found}.Draw(grid.NewSurface(40, 1).View())
	kit.Palette{Candidates: found}.Draw(grid.View{})
}

// TestAWidgetWithNoLookDrawsNoLook. A theme nobody set is not a theme to fall back
// on: it is a caller who has not said, and guessing would put colours on a terminal
// whose own the interface has never asked about.
func TestAWidgetWithNoLookDrawsNoLook(t *testing.T) {
	s := grid.NewSurface(40, 2)
	kit.Palette{Candidates: paletteCandidates(t, ""), Selected: 0}.Draw(s.View())
	if got := gridtest.CellAt(s.View(), 0, 0).Style; got != (grid.Style{}) {
		t.Errorf("an undressed palette drew %+v", got)
	}
}

func TestCompletionAndPaletteRenderTheSameTabStops(t *testing.T) {
	name := "f\t界"
	accent := grid.Style{Attr: grid.Bold}
	for _, draw := range []func(grid.View){
		func(v grid.View) {
			base.DefaultCompletionRenderer{}.DrawRow(v, base.Candidate{Text: name, LabelMatches: []int{2}}, false, base.Look{Accent: accent})
		},
		func(v grid.View) {
			kit.Palette{Candidates: []base.Candidate{{Text: name, LabelMatches: []int{2}}}, Theme: kit.Theme{Accent: accent}}.Draw(v)
		},
	} {
		surface := grid.NewSurface(12, 1)
		draw(surface.View())
		if got := gridtest.CellAt(surface, 8, 0); got.Content() != "界" || got.Style != accent {
			t.Fatalf("first cell after the tab = %+v", got)
		}
	}
}

func TestPaletteHighlightsDecoratedLabelAndDetailIndependently(t *testing.T) {
	c := base.Candidate{Text: "insert", Label: "字", Detail: "blue", LabelMatches: []int{0}, DetailMatches: []int{1}}.WithPrefix("›")
	accent := grid.Style{Attr: grid.Bold}
	surface := grid.NewSurface(13, 1)
	kit.Palette{Candidates: []base.Candidate{c}, Theme: kit.Theme{Accent: accent}}.Draw(surface.View())
	for at, want := range map[int]string{1: "字", 6: "l"} {
		if cell := gridtest.CellAt(surface, at, 0); cell.Content() != want || cell.Style != accent {
			t.Fatalf("column %d = %+v, want accented %q", at, cell, want)
		}
	}
	if gridtest.CellAt(surface, 0, 0).Style == accent || gridtest.CellAt(surface, 5, 0).Style == accent {
		t.Fatal("highlight leaked into prefix or neighboring detail byte")
	}
}
