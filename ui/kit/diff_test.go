package kit_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/diff"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

func changed(before, after string) []diff.Hunk {
	return diff.Between(strings.Split(before, "\n"), strings.Split(after, "\n")).Hunks(1)
}

func TestPartialDiffPreservesNumbersAndNotesInText(t *testing.T) {
	code := kit.DiffCode(kit.Theme{}, []kit.DiffRow{
		{Note: "header"},
		{Line: &diff.Line{Kind: diff.Removed, Old: 107, Text: "before"}},
		{Line: &diff.Line{Kind: diff.Added, New: 9, Text: "after"}},
		{Note: "end"},
	})
	if got := text.JoinRows(code.Rows(40)); got != "header\n107     -before\n      9 +after\nend" {
		t.Fatalf("review text = %q", got)
	}
}

func TestADiffMarksEachLineWithWhatHappenedToIt(t *testing.T) {
	d := kit.NewDiff(kit.DiffConfig{Theme: kit.Dark(), Glyphs: kit.Glyphs{}, Hunks: changed("a\nb\nc", "a\nB\nc")})
	rows := gridtest.Paint(10, d.HeightForWidth(10), func(v grid.View) { d.Draw(v) })
	want := []string{" a........", "-b........", "+B........", " c........"}
	for i, row := range want {
		if rows[i] != row {
			t.Fatalf("row %d = %q, want %q", i, rows[i], row)
		}
	}
}

func TestADiffColoursTheWholeRowAndNotJustTheText(t *testing.T) {
	// A background that stopped where the text did would leave a diff looking like
	// ragged bunting, and the eye reads the block of colour before it reads the mark.
	theme := kit.Dark()
	d := kit.NewDiff(kit.DiffConfig{Theme: theme, Glyphs: kit.Glyphs{}, Hunks: changed("a", "b")})
	s := grid.NewSurface(10, d.HeightForWidth(10))
	d.Draw(s.View())

	removed := gridtest.CellAt(s, 9, 0)
	if removed.Style.BG != theme.Removed.BG {
		t.Fatalf("the far end of a removed line is %+v, want the removed background", removed)
	}
	added := gridtest.CellAt(s, 9, 1)
	if added.Style.BG != theme.Added.BG {
		t.Fatalf("the far end of an added line is %+v, want the added background", added)
	}
}

func TestADiffPutsBothLineNumbersDownTheLeft(t *testing.T) {
	// A reader looking for what to open needs the number in the text that still
	// exists; one reading the change needs both. A line that is only in one text has a
	// blank where the other number would be.
	d := kit.NewDiff(kit.DiffConfig{Theme: kit.Dark(), Glyphs: kit.Glyphs{}, Hunks: changed("a\nb\nc", "a\nB\nc")})
	d.SetNumbers(true)
	rows := gridtest.Paint(12, d.HeightForWidth(12), func(v grid.View) { d.Draw(v) })
	want := []string{"1 1  a.....", "2   -b.....", "  2 +B.....", "3 3  c....."}
	for i, row := range want {
		if !strings.HasPrefix(rows[i], strings.TrimRight(row, ".")) {
			t.Fatalf("row %d = %q, want it to start %q", i, rows[i], strings.TrimRight(row, "."))
		}
	}
}

func TestADiffWrapsLongLinesWithoutDiscardingTheirTail(t *testing.T) {
	d := kit.NewDiff(kit.DiffConfig{Theme: kit.Dark(), Glyphs: kit.Unicode(), Hunks: []diff.Hunk{{
		Lines: diff.Script{{Kind: diff.Added, Text: "alpha beta gamma"}},
	}}})

	if got := d.HeightForWidth(8); got != 3 {
		t.Fatalf("HeightForWidth(8) = %d, want three wrapped rows", got)
	}
	gridtest.RequireRows(t, gridtest.Paint(8, d.HeightForWidth(8), d.Draw), []string{
		"+alpha..",
		"│beta...",
		"│gamma..",
	})
}

func TestADiffLineNumbersYieldBeforeTheyCrushTheContent(t *testing.T) {
	d := kit.NewDiff(kit.DiffConfig{Theme: kit.Dark(), Glyphs: kit.Unicode(), Hunks: []diff.Hunk{{Lines: diff.Script{{
		Kind: diff.Added, Text: "value", Old: 123, New: 456,
	}}}}})

	d.SetNumbers(true)
	if got := d.HeightForWidth(10); got != 1 {
		t.Fatalf("HeightForWidth(10) = %d, want the content kept on one row", got)
	}
	rows := gridtest.Paint(10, d.HeightForWidth(10), d.Draw)
	if strings.Contains(rows[0], "123") || strings.Contains(rows[0], "456") {
		t.Fatalf("narrow diff retained line numbers: %q", rows[0])
	}
	if !strings.HasPrefix(rows[0], "+value") {
		t.Fatalf("narrow diff = %q, want the complete changed text", rows[0])
	}
}

func TestADiffSaysWhereItLeftLinesOut(t *testing.T) {
	before := strings.Repeat("same\n", 10) + "old" + strings.Repeat("\nsame", 10)
	after := strings.Repeat("same\n", 10) + "new" + strings.Repeat("\nsame", 10)
	one := changed(before, after)
	if got := len(one); got != 1 {
		t.Fatalf("%d hunks, want the unchanged middle left out", got)
	}

	two := kit.NewDiff(kit.DiffConfig{Theme: kit.Dark(), Glyphs: kit.Unicode(), Hunks: changed("a\nx\nb\nc\nd\ne\nf\ny\ng", "a\nX\nb\nc\nd\ne\nf\nY\ng")})

	rows := gridtest.Paint(12, two.HeightForWidth(12), func(v grid.View) { two.Draw(v) })
	if got := len(two.Hunks()); got != 2 {
		t.Fatalf("%d hunks, want two", got)
	}
	joined := strings.Join(rows, "\n")
	if !strings.Contains(joined, kit.Unicode().Ellipsis) {
		t.Fatalf("drawn:\n%s\nwant a break saying lines were left out", joined)
	}
}

func TestADiffIgnoresAZeroWidthGapGlyph(t *testing.T) {
	hunks := append(changed("a", "b"), changed("c", "d")...)
	drawn := make(chan struct{})
	go func() {
		defer close(drawn)
		diffView := kit.NewDiff(kit.DiffConfig{Theme: kit.Theme{}, Glyphs: kit.Glyphs{Ellipsis: "\u0301"}, Hunks: hunks})
		gridtest.Paint(8, diffView.HeightForWidth(8), diffView.Draw)
	}()
	select {
	case <-drawn:
	case <-time.After(time.Second):
		t.Fatal("zero-width gap glyph made drawing stop advancing")
	}
}

func TestADiffTallerThanItsPaneScrolls(t *testing.T) {
	scenes := scenetest.For(t)

	// Which is the whole point of the window being a separate thing: a diff knows how
	// tall it is and nothing else, and something that shows a window onto anything at
	// all does the rest.
	d := kit.NewDiff(kit.DiffConfig{Theme: kit.Dark(), Glyphs: kit.Glyphs{}, Hunks: changed("a\nb\nc\nd", "A\nB\nC\nD")})
	window := base.NewViewport(base.ViewportConfig{Content: scenes.Element(d)})
	scenes.Paint(10, 3, window)
	window.Scroll().ToBottom()
	rows := scenes.Paint(10, 3, window)
	if !strings.Contains(strings.Join(rows, "\n"), "D") {
		t.Fatalf("drawn:\n%s\nwant the end of the change", strings.Join(rows, "\n"))
	}
}

func TestADiffOwnsItsHunksAndInvalidatesLayoutThroughSetHunks(t *testing.T) {
	source := []diff.Hunk{{Lines: diff.Script{{Kind: diff.Added, Text: "before"}}}}
	d := kit.NewDiff(kit.DiffConfig{Theme: kit.Dark(), Glyphs: kit.Unicode(), Hunks: source})
	if got := d.HeightForWidth(12); got != 1 {
		t.Fatalf("HeightForWidth(12) = %d, want one row", got)
	}

	source[0].Lines[0].Text = "changed elsewhere"
	snapshot := d.Hunks()
	snapshot[0].Lines[0].Text = "changed snapshot"
	if got := strings.Join(gridtest.Paint(12, 1, d.Draw), ""); !strings.Contains(got, "before") {
		t.Fatalf("draw after caller and snapshot mutation = %q, want owned text", got)
	}

	copied := *d
	d.SetHunks([]diff.Hunk{{Lines: diff.Script{{Kind: diff.Added, Text: "after wrapping"}}}})
	if got := d.HeightForWidth(8); got != 2 {
		t.Fatalf("HeightForWidth(8) after SetHunks = %d, want invalidated two-row layout", got)
	}
	if got := strings.Join(gridtest.Paint(10, 1, copied.Draw), ""); !strings.Contains(got, "before") {
		t.Fatalf("copy after changing its source = %q", got)
	}
}

func TestMeasuringAPreparedDiffReusesItsRows(t *testing.T) {
	view := kit.NewDiff(kit.DiffConfig{Hunks: changed("old", strings.Repeat("word ", 80))})
	width := 12
	view.HeightForWidth(width)
	if allocs := testing.AllocsPerRun(20, func() { view.HeightForWidth(width) }); allocs != 0 {
		t.Fatalf("measuring the same wrapped diff allocated %g times", allocs)
	}
}

func TestRejectedHunksKeepThePreviousChangeVisible(t *testing.T) {
	view := kit.NewDiff(kit.DiffConfig{Hunks: []diff.Hunk{{Lines: diff.Script{{Kind: diff.Added, Text: "kept"}}}}})
	view.HeightForWidth(12)
	t.Run("reject a later hunk", func(t *testing.T) {
		defer func() {
			err, _ := recover().(error)
			if !errors.Is(err, diff.ErrInvalidKind) {
				t.Fatalf("panic = %v, want invalid line kind", err)
			}
		}()
		view.SetHunks([]diff.Hunk{
			{Lines: diff.Script{{Kind: diff.Removed, Text: "other"}}},
			{Lines: diff.Script{{Kind: diff.Kind(255)}}},
		})
	})
	if got := gridtest.Paint(12, view.HeightForWidth(12), view.Draw); len(got) != 1 || !strings.Contains(got[0], "+kept") {
		t.Fatalf("visible change after rejection = %q", got)
	}
}
