package kit_test

import (
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/diff"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestCellGlyphRejectsInvalidCellGeometry(t *testing.T) {
	for _, value := range []string{"界", "❤️", "ab", "\u0301", "\t", "\n", "\x1b[31m#", "\xff"} {
		t.Run(value, func(t *testing.T) {
			glyph, err := kit.NewCellGlyph(value)
			if !errors.Is(err, kit.ErrInvalidCellGlyph) {
				t.Fatalf("NewCellGlyph(%q) error = %v, want ErrInvalidCellGlyph", value, err)
			}
			if glyph != (kit.CellGlyph{}) {
				t.Fatal("rejected glyph returned usable display data")
			}
		})
	}
}

func TestCellGlyphKeepsItsCompleteGrapheme(t *testing.T) {
	for _, value := range []string{"", " ", "#", "e\u0301", "❤", "▏"} {
		glyph := newCellGlyph(t, value)
		if got := glyph.String(); got != value {
			t.Fatalf("glyph = %q, want %q", got, value)
		}
	}
	if got := (kit.CellGlyph{}).String(); got != "" {
		t.Fatalf("zero glyph = %q, want an omitted mark", got)
	}
}

func TestCellGlyphComposesAcrossCellBasedComponents(t *testing.T) {
	scenes := scenetest.For(t)

	glyphs := kit.ASCII()
	accent := newCellGlyph(t, "e\u0301")
	glyphs.BarFull = accent
	glyphs.BarSteps[3] = newCellGlyph(t, "+") // Four eighths of a cell.
	progress := kit.Progress{Theme: kit.Theme{Glyphs: glyphs}, Done: 1, Total: 2}
	gridtest.RequireRows(t, gridtest.Paint(3, 1, progress.Draw), []string{"e\u0301+-"})
	chart := kit.BarChart{Theme: kit.Theme{Glyphs: glyphs}, Maximum: 2, Bars: []kit.Bar{{Value: 1}}}
	gridtest.RequireRows(t, gridtest.Paint(3, 1, chart.Draw), []string{"e\u0301+-"})
	glyphs.Sparkline[0], glyphs.Sparkline[7] = newCellGlyph(t, "+"), accent
	sparkline := kit.Sparkline{Theme: kit.Theme{Glyphs: glyphs}, Values: []float64{0, 1}}
	gridtest.RequireRows(t, gridtest.Paint(2, 1, sparkline.Draw), []string{"+e\u0301"})
	glyphs.SliderTrack, glyphs.SliderThumb = accent, newCellGlyph(t, "#")
	slider := kit.NewSlider(kit.SliderConfig{
		Behavior: base.SliderConfig{Initial: 1, Maximum: 2}, Scope: kit.Theme{Glyphs: glyphs}.Scope(),
		Format: func(int) string { return "" },
	})
	gridtest.RequireRows(t, scenes.Paint(5, 1, slider), []string{"e\u0301e\u0301#e\u0301e\u0301"})
	glyphs.ScrollTrack, glyphs.ScrollThumb = accent, newCellGlyph(t, "#")
	scrollbar := kit.Scrollbar{Theme: kit.Theme{Glyphs: glyphs}, Total: 6, Window: 2}
	gridtest.RequireRows(t, gridtest.Paint(1, 3, scrollbar.Draw), []string{"#", "e\u0301", "e\u0301"})
}

func TestOmittedCellGlyphDoesNotDisableOtherMarks(t *testing.T) {
	scenes := scenetest.For(t)

	glyphs := kit.Glyphs{BarFull: newCellGlyph(t, "#")}
	progress := kit.Progress{Theme: kit.Theme{Glyphs: glyphs}, Done: 1, Total: 2}
	gridtest.RequireRows(t, gridtest.Paint(4, 1, progress.Draw), []string{"##.."})
	progress.Theme.Glyphs = kit.Glyphs{BarEmpty: newCellGlyph(t, "-")}
	gridtest.RequireRows(t, gridtest.Paint(4, 1, progress.Draw), []string{"..--"})
	chart := kit.BarChart{Theme: kit.Theme{Glyphs: glyphs}, Maximum: 2, Bars: []kit.Bar{{Value: 1}}}
	gridtest.RequireRows(t, gridtest.Paint(4, 1, chart.Draw), []string{"##.."})

	theme := kit.NewThemeOwner(kit.Theme{Glyphs: kit.Glyphs{SliderTrack: newCellGlyph(t, "-")}})
	slider := kit.NewSlider(kit.SliderConfig{
		Behavior: base.SliderConfig{Initial: 1, Maximum: 2},
		Scope:    theme.Scope(),
		Format:   func(int) string { return "" },
	})
	gridtest.RequireRows(t, scenes.Paint(5, 1, slider), []string{"--.--"})
	theme.Set(kit.Theme{Glyphs: kit.Glyphs{SliderThumb: newCellGlyph(t, "#")}})
	gridtest.RequireRows(t, scenes.Paint(5, 1, slider), []string{"..#.."})
	scrollbar := kit.Scrollbar{Theme: kit.Theme{Glyphs: kit.Glyphs{ScrollTrack: newCellGlyph(t, "-")}}, Total: 6, Window: 2}
	gridtest.RequireRows(t, gridtest.Paint(1, 3, scrollbar.Draw), []string{".", "-", "-"})
}

func TestDiffContinuationKeepsItsCellWithAnOmittedGlyph(t *testing.T) {
	for _, value := range []string{"", "e\u0301"} {
		glyph := newCellGlyph(t, value)
		content := kit.NewDiff(kit.DiffConfig{Theme: kit.Theme{Glyphs: kit.Glyphs{Vertical: glyph}}, Hunks: []diff.Hunk{{
			Lines: diff.Script{{Kind: diff.Added, Text: "abcdef"}},
		}}})
		mark := value
		if mark == "" {
			mark = " "
		}
		gridtest.RequireRows(t, gridtest.Paint(4, 2, content.Draw), []string{"+abc", mark + "def"})
	}
}

func newCellGlyph(t *testing.T, value string) kit.CellGlyph {
	t.Helper()
	glyph, err := kit.NewCellGlyph(value)
	testcheck.NoError(t, err)
	return glyph
}
