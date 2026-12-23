package text_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/persistent"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
)

type shownAtom struct {
	column  int
	content string
	width   int
	style   grid.Style
	link    string
}

func shownAtoms(t *testing.T, line text.Line) []shownAtom {
	t.Helper()
	width := max(1, line.Width())
	surface := grid.NewSurface(width, 1)
	if advanced := line.Draw(surface.View(), 0, 0); advanced != line.Width() {
		t.Fatalf("Draw advanced %d, Width reports %d", advanced, line.Width())
	}
	var atoms []shownAtom
	for column := range width {
		cell := gridtest.CellAt(surface, column, 0)
		if cell.Content() != "" {
			atoms = append(atoms, shownAtom{column, cell.Content(), cell.Width(), cell.Style, cell.Link})
		}
	}
	return atoms
}

func TestFilteredDisplayKeepsAtomGeometryAndAppearance(t *testing.T) {
	first := grid.Style{Attr: grid.Bold}
	last := grid.Style{Attr: grid.Italic}
	const firstLink = "https://example.test/first"
	const lastLink = "https://example.test/last"
	for _, tc := range []struct {
		name, prefix, suffix string
		want                 []shownAtom
	}{
		{"regional indicators", "🇦", "🇧🇨", []shownAtom{{0, "🇦🇧", 2, first, firstLink}, {2, "🇨", 1, last, lastLink}}},
		{"emoji joiner", "👩\u200d", "💻", []shownAtom{{0, "👩‍💻", 2, first, firstLink}}},
		{"Indic linker", "क्", "क", []shownAtom{{0, "क्क", 2, first, firstLink}}},
		{"Hangul", "ᄀ", "ᅡ", []shownAtom{{0, "가", 2, first, firstLink}}},
	} {
		for _, separator := range []string{"\x00", "\xff"} {
			t.Run(tc.name+separator, func(t *testing.T) {
				line := text.Line{
					{Text: tc.prefix + separator, Style: first, Link: firstLink},
					{Text: tc.suffix, Style: last, Link: lastLink},
				}
				width := line.Width() + 1
				wrapped := line.Wrap(width)
				if len(wrapped) != 1 {
					t.Fatalf("fitting line wrapped into %d rows", len(wrapped))
				}
				for name, projected := range map[string]text.Line{
					"direct":   line,
					"wrap":     wrapped[0].Line,
					"truncate": line.Truncate(width, "…"),
					"suffix":   line.WithSuffix(width, ""),
					"field":    line.Field(),
				} {
					t.Run(name, func(t *testing.T) {
						if got := shownAtoms(t, projected); !slices.Equal(got, tc.want) {
							t.Fatalf("atoms = %+v, want %+v", got, tc.want)
						}
					})
				}
				for _, wrap := range []bool{false, true} {
					block := text.NewBlock(text.BlockConfig{Lines: []text.Line{line}, Wrap: wrap})
					rows := block.Rows(width)
					if len(rows) != 1 || rows[0].Content.String() != tc.prefix+tc.suffix {
						t.Fatalf("Block.Rows(%t) = %+v", wrap, rows)
					}
				}
			})
		}
	}
}

func TestLineDoesNotBorrowCellsForStandaloneModifiers(t *testing.T) {
	base := grid.Style{Attr: grid.Bold}
	const target = "https://example.test/existing"
	for _, tc := range []struct {
		name, value  string
		origin, left int
		advance      int
	}{
		{"line start", "\ufe0fx", 1, 0, 1},
		{"tab gap", "\t\ufe0fx", 0, text.TabStop - 1, text.TabStop + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			surface := grid.NewSurface(text.TabStop+3, 1)
			view := surface.View()
			view.Text(tc.left, 0, "❤", base)
			view.Link(tc.left, 0, 1, target)
			before := gridtest.CellAt(surface, tc.left, 0)
			line := text.Of(tc.value, grid.Style{Attr: grid.Italic})
			if got := line.Draw(view, tc.origin, 0); got != tc.advance || got != line.Width() {
				t.Fatalf("advance = %d, width = %d, want %d", got, line.Width(), tc.advance)
			}
			if got := gridtest.CellAt(surface, tc.left, 0); got != before {
				t.Fatalf("independent cell changed from %+v to %+v", before, got)
			}
			if got := gridtest.CellAt(surface, tc.origin+tc.advance-1, 0).Content(); got != "x" {
				t.Fatalf("following character = %q, want x", got)
			}
		})
	}
}

func TestFilteredClustersRetainOriginalBytePositions(t *testing.T) {
	const source = "🇦\x00🇧🇨"
	rows := text.Of(source, grid.Style{}).Wrap(2)
	if len(rows) != 2 || rows[0].Line.String() != "🇦🇧" || rows[1].Line.String() != "🇨" {
		t.Fatalf("rows = %+v", rows)
	}
	const second = len("🇦\x00🇧")
	if rows[0].From != 0 || rows[0].To != second || rows[1].From != second || rows[1].To != len(source) {
		t.Fatalf("source intervals = %+v", rows)
	}
	for _, tc := range []struct{ offset, column int }{{0, 0}, {len("🇦"), 2}, {second, 2}, {len(source), 3}} {
		if got := text.ColumnOf(source, tc.offset); got != tc.column {
			t.Errorf("ColumnOf(%d) = %d, want %d", tc.offset, got, tc.column)
		}
	}
	for _, tc := range []struct{ column, offset int }{{0, 0}, {1, 0}, {2, second}, {3, len(source)}} {
		if got := text.OffsetAt(source, tc.column); got != tc.offset {
			t.Errorf("OffsetAt(%d) = %d, want %d", tc.column, got, tc.offset)
		}
	}
	surface := grid.NewSurface(3, 1)
	text.Of(source, grid.Style{}).Draw(surface.View(), 0, 0)
	if column, width := text.StampLink(surface.View(), 0, 0, source, second, len(source), "https://example.test/last"); column != 2 || width != 1 {
		t.Fatalf("last cluster's link occupies [%d,%d), want [2,3)", column, column+width)
	}
}

func TestHighlightUsesTheFilteredDisplayCluster(t *testing.T) {
	const source = "🇦\x00🇧🇨"
	normal, matched := grid.Style{}, grid.Style{Attr: grid.Bold}
	for _, tc := range []struct {
		name    string
		offsets []int
		first   grid.Style
	}{
		{"retained byte", []int{len("🇦\x00")}, matched},
		{"discarded byte", []int{len("🇦")}, normal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := text.Highlight(source, tc.offsets, normal, matched)
			if line.String() != source {
				t.Fatalf("Highlight changed source bytes: %q", line.String())
			}
			want := []shownAtom{{0, "🇦🇧", 2, tc.first, ""}, {2, "🇨", 1, normal, ""}}
			if got := shownAtoms(t, line); !slices.Equal(got, want) {
				t.Fatalf("atoms = %+v, want %+v", got, want)
			}
		})
	}
}

func FuzzDisplayFilteringKeepsAtomOwnership(f *testing.F) {
	for _, value := range []string{"🇦\x00🇧🇨", "🇦\xff🇧🇨", "🇨\xac🇧0", "👩\u200d\x00💻", "क्\x00क", "ᄀ\xffᅡ", "\ufe0fx", "❤\n\ufe0fX", "a  b"} {
		f.Add(value, len(value)/2)
	}
	f.Fuzz(func(t *testing.T, value string, split int) {
		// Tab expansion intentionally changes unpainted gaps into printable spaces.
		if len(value) > 256 || strings.ContainsRune(value, '\t') {
			return
		}
		split = min(max(0, split), len(value))
		line := text.Line{{Text: value[:split], Style: grid.Style{Attr: grid.Bold}, Link: "https://example.test/first"}, {Text: value[split:], Style: grid.Style{Attr: grid.Italic}, Link: "https://example.test/last"}}
		want := shownAtoms(t, line)
		width := line.Width() + 1
		wrapped := line.Wrap(0)
		for _, projected := range []text.Line{wrapped[0].Line, line.Truncate(width, "…"), line.WithSuffix(width, "")} {
			if got := shownAtoms(t, projected); !slices.Equal(got, want) {
				t.Fatalf("projected atoms %+v, want %+v for %q split at %d", got, want, value, split)
			}
		}
	})
}

func TestFilteredSeparatorCanChangeTheWidthOfAnASCIIPrefix(t *testing.T) {
	const source = "a\x00🏽!"
	want := grid.ClusterWidth("a🏽")
	if got := text.ColumnOf(source, 1); got != want {
		t.Fatalf("column at dropped separator = %d, want %d after the joined cluster", got, want)
	}
}

func FuzzFilteredCoordinatesFollowDisplay(f *testing.F) {
	f.Add("a\x00🏽!")
	for _, value := range []string{"🇦\x00🇧🇨", "🇨\xac🇧0", "👩\u200d\x00💻", "क्\x00क", "ᄀ\xffᅡ", "\ufe0fx", "❤\n\ufe0fX", "a\tb", "\x00", "a\x00"} {
		f.Add(value)
	}
	f.Fuzz(func(t *testing.T, value string) {
		if len(value) > 256 {
			return
		}
		width := text.Width(value)
		if end := text.ColumnOf(value, len(value)); end != width {
			t.Fatalf("source end maps to %d, display width is %d", end, width)
		}
		columns := make([]int, len(value)+1)
		for at := range columns {
			columns[at] = at
		}
		text.Of(value, grid.Style{}).MapColumns(columns)
		previous := 0
		for at, mapped := range columns {
			column := text.ColumnOf(value, at)
			if column != mapped {
				t.Fatalf("ColumnOf(%q, %d) = %d, mapped = %d", value, at, column, mapped)
			}
			if column < previous || column > width {
				t.Fatalf("ColumnOf(%q, %d) = %d outside [%d,%d]", value, at, column, previous, width)
			}
			previous = column
		}
		previous = 0
		for column := 0; column <= width; column++ {
			at := text.OffsetAt(value, column)
			if at < previous || at > len(value) || text.ColumnOf(value, at) > column {
				t.Fatalf("OffsetAt(%q, %d) = %d outside the preceding display boundary", value, column, at)
			}
			previous = at
		}
	})
}

func TestRowCloneOwnsSpansAndPreservesItsSourceCoordinates(t *testing.T) {
	source := text.Row{
		Content:    text.Line{{Text: "label", Link: "link", BreakBefore: true}},
		SourceLine: 3, Offset: 2, Joined: true, Gap: " ",
	}
	row := source.Clone()
	source.Content[0] = text.Span{Text: "changed"}
	if row.Content[0] != (text.Span{Text: "label", Link: "link", BreakBefore: true}) ||
		row.SourceLine != 3 || row.Offset != 2 || !row.Joined || row.Gap != " " {
		t.Fatalf("clone = %+v", row)
	}
}

type overprojecting []text.Row

func (overprojecting) HeightForWidth(int) int { return 1 }
func (overprojecting) Draw(grid.View)         {}
func (o overprojecting) Rows(int) []text.Row  { return text.CloneRows(o) }

type unprojected struct{}

func (unprojected) HeightForWidth(int) int { return 2 }
func (unprojected) Draw(grid.View)         {}

// A composition reports exactly the rows a part draws: its text where it has some,
// never more rows than it draws, and blank rows for a part with no text at all.
func TestProjectedRowsAlignTextWithTheDrawnHeight(t *testing.T) {
	source := overprojecting{{Joined: true, Gap: " ", Content: text.Of("kept", grid.Style{})}, {Content: text.Of("extra", grid.Style{})}}
	cut := text.ProjectedRows(source, 10, 1)
	if len(cut) != 1 || cut[0].Content.String() != "kept" {
		t.Fatalf("over-long projection = %+v, want only the drawn row", cut)
	}
	if cut[0].Joined || cut[0].Gap != "" {
		t.Fatal("a projected part must start a new line")
	}
	padded := text.ProjectedRows(source[:1], 10, 3)
	if len(padded) != 3 || padded[0].Content.String() != "kept" || padded[2].Content != nil {
		t.Fatalf("short projection = %+v, want blank rows after the text", padded)
	}
	if blank := text.ProjectedRows(unprojected{}, 10, 2); len(blank) != 2 || blank[1].Content != nil {
		t.Fatalf("unprojected rows = %+v", blank)
	}
	if none := text.ProjectedRows(unprojected{}, 10, 0); none != nil {
		t.Fatalf("a part that draws nothing projected %+v", none)
	}
}

// Shared storage proves equal content. Everything else a row says about that
// content has to match as well, and equal rows built apart prove nothing.
func TestSharedRowsStopAtTheFirstRowThatDiffers(t *testing.T) {
	const rows, changed = 70, 66
	var first persistent.Builder[text.Row]
	for range rows {
		first.Append(text.Row{Content: text.Of("row", grid.Style{}), Offset: 1, SourceLine: 1, Joined: true, Gap: " "})
	}
	base := first.Sequence()
	for name, tc := range map[string]struct {
		change func(*text.Row)
		want   int
	}{
		"nothing":     {func(*text.Row) {}, rows},
		"content":     {func(r *text.Row) { r.Content = text.Of("row", grid.Style{}) }, changed},
		"length":      {func(r *text.Row) { r.Content = r.Content[:0] }, changed},
		"offset":      {func(r *text.Row) { r.Offset++ }, changed},
		"source line": {func(r *text.Row) { r.SourceLine++ }, changed},
		"joined":      {func(r *text.Row) { r.Joined = false }, changed},
		"gap":         {func(r *text.Row) { r.Gap = "" }, changed},
	} {
		next := base.Keep(changed)
		for i, row := range base.From(changed) {
			if i == changed {
				tc.change(&row)
			}
			next.Append(row)
		}
		if got := text.SharedRows(next.Sequence(), base); got != tc.want {
			t.Errorf("%s: %d rows shared, want %d", name, got, tc.want)
		}
	}
}
