package text_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
)

func TestVisibleTextMatchesDrawnCells(t *testing.T) {
	for _, tc := range []struct {
		line text.Line
		want string
	}{
		{text.Line{{Text: "a\u2066b\u2069\u200bc"}}, "abc"},
		{text.Line{{Text: "\u0301x\u200d"}, {Text: "y\x01z"}}, "x\u200dyz"},
		{text.Line{{Text: "界\t"}, {Text: "\u0301🙂"}}, "界      🙂"},
		{text.Line{{Text: "a"}, {Text: "\u0301", BreakBefore: true}}, "a"},
		{text.Line{{Text: "a"}, {Text: "\u0301"}}, "a\u0301"},
	} {
		surface := grid.NewSurface(tc.line.Width(), 1)
		tc.line.Draw(surface.View(), 0, 0)
		var cells strings.Builder
		for x := range tc.line.Width() {
			cell := gridtest.CellAt(surface, x, 0)
			if cell.Blank() {
				cells.WriteByte(' ')
			} else {
				cells.WriteString(cell.Content())
			}
		}
		if got := tc.line.VisibleText(); got != tc.want || got != cells.String() {
			t.Errorf("VisibleText(%q) = %q, cells %q, want %q", tc.line, got, cells.String(), tc.want)
		}
	}
}

func TestExpandTabsOwnsSpansAndKeepsSpacesOutsideLinks(t *testing.T) {
	style := grid.Style{Attr: grid.Bold}
	for _, value := range []string{"name", "a\tb"} {
		span := text.Span{Text: value, Style: style, Link: "https://example.test"}
		source := text.Line{span}
		row := source.ExpandTabs()
		if value == "a\tb" {
			want := text.Line{
				{Text: "a", Style: style, Link: span.Link},
				{Text: strings.Repeat(" ", text.TabStop-1), Style: style},
				{Text: "b", Style: style, Link: span.Link},
			}
			if !slices.Equal(row, want) {
				t.Fatalf("expanded = %+v, want %+v", row, want)
			}
		}
		row[0].Text = "edited"
		if source[0] != span {
			t.Fatalf("expanded row changed %q", value)
		}
	}
}

func TestTabExpansionCannotGiveInvisibleAtomsASpaceBase(t *testing.T) {
	for _, modifier := range []string{"\u0301", "\ufe0f", "\u200d", "\u200b\u0301"} {
		for _, prefix := range []string{"", "a", "界", "a\tb"} {
			source := prefix + "\t" + modifier + "XY"
			t.Run(source, func(t *testing.T) {
				line := text.Of(source, grid.Style{})
				for budget := 1; budget <= line.Width(); budget++ {
					want := grid.Render(budget, 1, func(view grid.View) { line.Draw(view, 0, 0) })
					for name, projected := range map[string]text.Line{
						"truncate": line.Truncate(budget, ""),
						"suffix":   line.WithSuffix(budget, ""),
						"wrap":     line.Wrap(0)[0].Line,
						"expanded": line.ExpandTabs(),
					} {
						got := grid.Render(budget, 1, func(view grid.View) { projected.Draw(view, 0, 0) })
						if !slices.Equal(got, want) {
							t.Fatalf("%s at width %d shows %q, want %q", name, budget, got, want)
						}
					}
				}
			})
		}
	}
}

func TestTabExpansionPreservesFollowingAppearanceAndSourceIntervals(t *testing.T) {
	const source = "\t\u0301X Y"
	const target = "https://example.test/following"
	style := grid.Style{Attr: grid.Bold}
	line := text.Line{{Text: "\t"}, {Text: "\u0301X Y", Style: style, Link: target}}
	rows := line.Wrap(text.TabStop + 1)
	if len(rows) != 2 || rows[0].Line.String() != strings.Repeat(" ", text.TabStop)+"\u0301X" || rows[1].Line.String() != "Y" {
		t.Fatalf("wrapped rows = %+v", rows)
	}
	if rows[0].From != 0 || rows[0].To != len("\t\u0301X") || rows[0].Joined || rows[0].Gap != "" ||
		rows[1].From != len("\t\u0301X ") || rows[1].To != len(source) || !rows[1].Joined || rows[1].Gap != " " {
		t.Fatalf("wrapped source intervals = %+v", rows)
	}
	for name, projected := range map[string]text.Line{
		"truncate": line.Truncate(text.TabStop+1, ""),
		"suffix":   line.WithSuffix(text.TabStop+1, ""),
		"wrap":     rows[0].Line,
	} {
		surface := grid.NewSurface(text.TabStop+1, 1)
		projected.Draw(surface.View(), 0, 0)
		if cell := gridtest.CellAt(surface, text.TabStop, 0); cell.Content() != "X" || cell.Style != style || cell.Link != target {
			t.Fatalf("%s: following cell = %+v", name, cell)
		}
		if cell := gridtest.CellAt(surface, text.TabStop-1, 0); cell.Content() != " " || cell.Link != "" {
			t.Fatalf("%s: expanded tab cell = %+v", name, cell)
		}
	}
}
