package markdown_test

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

type cellReader interface {
	CellAt(x, y int) (grid.Cell, bool)
}

func cellAt(r cellReader, x, y int) grid.Cell {
	cell, ok := r.CellAt(x, y)
	if !ok {
		panic("test read outside grid")
	}
	return cell
}

// look is a set of marks a test can read back out of the rows. The styles are left
// alone: what a heading is drawn in is a decision, and what it says is not.
func look() markdown.Look {
	return markdown.Look{Glyphs: markdown.Glyphs{
		Bullet:    "•",
		Bar:       "│",
		Divider:   "─",
		Checked:   "[x]",
		Unchecked: "[ ]",
	}}
}

// rows draws a document and returns what it came to, one string per row, with
// trailing blanks cut so a test can state the shape rather than the padding.
func rows(t *testing.T, width int, doc grid.Drawable) []string {
	t.Helper()
	height := doc.HeightForWidth(width)
	surface := grid.NewSurface(width, height)
	doc.Draw(surface.View())

	out := make([]string, 0, height)
	for y := range height {
		var b strings.Builder
		for x := range width {
			c := cellAt(surface, x, y)
			if c.Width() == 0 {
				continue
			}
			if c.Content() == "" {
				b.WriteString(" ")
				continue
			}
			b.WriteString(c.Content())
		}
		out = append(out, strings.TrimRight(b.String(), " "))
	}
	return out
}

func equal(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("drawn:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func render(t *testing.T, width int, source string) []string {
	t.Helper()
	return rows(t, width, mustRender(t, source, look()))
}

func TestProseIsWrappedAtTheWidthItIsDrawnIn(t *testing.T) {
	// The whole reason a block is lines rather than rows: what was written has no
	// width, and the width is whatever the pane turns out to be.
	source := "# Title\n\nA sentence long enough to need two rows of a narrow pane."
	equal(t, render(t, 24, source), []string{
		"Title",
		"",
		"A sentence long enough",
		"to need two rows of a",
		"narrow pane.",
	})
}

func TestDocumentRowsSeparateMeaningfulTextFromItsRenderedOffset(t *testing.T) {
	doc := mustRender(t, "- one two", look())
	got := doc.Rows(6)
	if len(got) != 2 {
		t.Fatalf("rows = %+v, want two wrapped rows", got)
	}
	if got[0].Content.String() != "one" || got[0].Offset != 2 || got[0].Joined {
		t.Fatalf("first row = %+v", got[0])
	}
	if got[1].Content.String() != "two" || got[1].Offset != 2 || !got[1].Joined || got[1].Gap != " " {
		t.Fatalf("continuation = %+v", got[1])
	}
}

func TestSnapshotOwnsItsBlocks(t *testing.T) {
	doc := mustRender(t, "original", look())
	blocks := doc.Blocks()
	blocks[0] = markdown.Block{}
	if got := doc.Blocks()[0].Rows(40)[0].Content.String(); got != "original" {
		t.Fatalf("mutating returned blocks changed the snapshot to %q", got)
	}
}

func TestAListIsIndentedPastItsOwnMarks(t *testing.T) {
	// Every row of an item lines up under the first, which is what makes a list of
	// wrapped items readable at all — and what a renderer that put the bullet in the
	// text would lose on the second row.
	source := "- one, which is long enough to wrap\n- two\n  - under two\n\n1. first\n2. second"
	equal(t, render(t, 18, source), []string{
		"• one, which is",
		"  long enough to",
		"  wrap",
		"• two",
		"  • under two",
		"",
		"1. first",
		"2. second",
	})
}

func TestAThematicBreakKeepsTheMarkerOfItsListItem(t *testing.T) {
	// The divider is the item's content, not a reason to discard the item. Keeping
	// the marker is what distinguishes a one-item list containing a rule from a rule
	// at the document root.
	equal(t, render(t, 14, "-   ***"), []string{"• ────────────"})
}

func TestAQuotationKeepsItsBarDownEveryRow(t *testing.T) {
	// Including the rows a wrap produced. A bar beside only the first line is a
	// quotation that stops looking like one exactly where it gets long enough to
	// need the help.
	source := "> quoted text that wraps\n>\n> and carries on"
	equal(t, render(t, 16, source), []string{
		"│ quoted text",
		"│ that wraps",
		"│",
		"│ and carries on",
	})
}

func TestOrderedItemsShareOneContentColumn(t *testing.T) {
	// Numbers of different lengths end in one column, so every item, its wrapped
	// rows and its nested blocks start in the same place.
	for _, test := range []struct {
		source string
		width  int
		want   []string
	}{
		{"9. nine\n10. ten\n11. eleven", 20, []string{" 9. nine", "10. ten", "11. eleven"}},
		{"9. one two three\n10. four", 11, []string{" 9. one two", "    three", "10. four"}},
		{"8. a\n9. b\n   - nested\n10. c", 20, []string{" 8. a", " 9. b", "    • nested", "10. c"}},
		{"> 99. x\n> 100. y", 20, []string{"│  99. x", "│ 100. y"}},
	} {
		equal(t, render(t, test.width, test.source), test.want)
	}
}

func TestAQuotationInATightListKeepsItsOwnSpacing(t *testing.T) {
	// Tightness belongs to a list's items: CommonMark joins the blocks an item
	// holds directly, never the paragraphs of a quotation inside it.
	for source, want := range map[string][]string{
		"- > one\n  >\n  > two":         {"• │ one", "  │", "  │ two"},
		"- > one\n  >\n  > two\n- next": {"• │ one", "  │", "  │ two", "• next"},
		"- item\n  > quoted\n- next":    {"• item", "  │ quoted", "• next"},
	} {
		equal(t, render(t, 20, source), want)
	}
}

func TestAScrolledQuotationDrawsItsBarOnAGapAtTheTopOfTheView(t *testing.T) {
	doc := mustRender(t, "> one\n>\n> two\n>\n> three", look())
	for top, want := range []string{"│ one", "│", "│ two", "│", "│ three"} {
		surface := grid.NewSurface(10, 1)
		doc.Draw(surface.View().Sub(grid.Area(0, -top, 10, doc.HeightForWidth(10))))
		var shown strings.Builder
		for x := range 10 {
			if cell := cellAt(surface, x, 0); cell.Width() > 0 {
				shown.WriteString(cmp.Or(cell.Content(), " "))
			}
		}
		if got := strings.TrimRight(shown.String(), " "); got != want {
			t.Errorf("view from row %d = %q, want %q", top, got, want)
		}
	}
}

func TestOnlyTheQuotationsEnclosingBothNeighboursCrossTheirGap(t *testing.T) {
	for source, want := range map[string][]string{
		"> one\n\n> two":                   {"│ one", "", "│ two"},
		"> > inner\n>\n> outer":            {"│ │ inner", "│", "│ outer"},
		"> > one\n> >\n> > two":            {"│ │ one", "│ │", "│ │ two"},
		"> - one\n>\n> - two":              {"│ • one", "│", "│ • two"},
		"> quoted\n\nplain":                {"│ quoted", "", "plain"},
		"> ```\n> code\n> ```\n>\n> after": {"│ code", "│", "│ after"},
	} {
		equal(t, render(t, 20, source), want)
	}
}

func TestNestedQuotationsAdvanceByOneRailPerLevel(t *testing.T) {
	equal(t, render(t, 20, "> > quoted"), []string{"│ │ quoted"})
}

func TestCodeIsLeftExactlyAsItWasWritten(t *testing.T) {
	source := "before\n\n```go\nfunc main() {\n\n\tprintln(\"hi\")\n}\n```\n\nafter"
	equal(t, render(t, 30, source), []string{
		"before",
		"",
		"func main() {",
		"",
		"        println(\"hi\")",
		"}",
		"",
		"after",
	})
}

func TestATableIsPaddedToItsWidestCell(t *testing.T) {
	source := "| name | size |\n| --- | ---: |\n| a | 1 |\n| longer | 200 |"
	equal(t, render(t, 30, source), []string{
		"name   │ size",
		"────── │ ────",
		"a      │    1",
		"longer │  200",
	})
}

func TestATableBecomesLabeledRecordsWhenColumnsStopReading(t *testing.T) {
	source := "| name | description | state |\n" +
		"| --- | --- | --- |\n" +
		"| alpha | fast | ready |\n" +
		"| beta | slow | idle |"
	equal(t, render(t, 17, source), []string{
		"name: alpha",
		"description: fast",
		"state: ready",
		"",
		"name: beta",
		"description: slow",
		"state: idle",
	})
}

func TestATableWrapsCellsInsideAllocatedColumnsWithoutLosingLinks(t *testing.T) {
	source := "| label | target |\n| --- | --- |\n| row | [documentation](https://example.test) |"
	doc := mustRender(t, source, look())
	const width = 16
	height := doc.HeightForWidth(width)
	surface := grid.NewSurface(width, height)
	doc.Draw(surface.View())

	var linked strings.Builder
	for y := range height {
		for x := range width {
			cell := cellAt(surface, x, y)
			if cell.Link == "https://example.test" && cell.Width() > 0 {
				linked.WriteString(cell.Content())
			}
		}
	}
	if got := linked.String(); got != "documentation" {
		t.Fatalf("linked table text = %q, want documentation", got)
	}
	for i, row := range doc.Rows(width) {
		if got := row.Content.Width(); got > width {
			t.Fatalf("row %d is %d columns wide at width %d: %q", i, got, width, row.Content.String())
		}
	}
}

func TestATableLayoutStaysInsideEveryUsableWidth(t *testing.T) {
	source := "| key | description | status |\n" +
		"| :--- | :---: | ---: |\n" +
		"| 名称 | 東京 and a considerably longer value | ✅ |\n" +
		"| emoji | 👩🏽‍💻 handles grapheme clusters | ready |"
	doc := mustRender(t, source, look())
	for width := 2; width <= 64; width++ {
		for rowIndex, row := range doc.Rows(width) {
			if end := row.Offset + row.Content.Width(); end > width {
				t.Fatalf("width %d row %d ends at %d: %q", width, rowIndex, end, row.Content.String())
			}
		}
		surface := grid.NewSurface(width, doc.HeightForWidth(width))
		doc.Draw(surface.View())
	}
}

func TestTheWordsCarryWhereTheyPoint(t *testing.T) {
	// A hyperlink survives the wrap and reaches the cells, which is what a terminal
	// is told and what makes the words themselves clickable.
	doc := mustRender(t, "see [the docs](http://x/y) for more", look())
	s := grid.NewSurface(40, doc.HeightForWidth(40))
	doc.Draw(s.View())
	if got := cellAt(s, 4, 0).Link; got != "http://x/y" {
		t.Fatalf("the cell under the linked words points at %q", got)
	}
	if got := cellAt(s, 0, 0).Link; got != "" {
		t.Fatalf("a cell outside the link points at %q", got)
	}

	// And the address is not written out beside them, because the words are the
	// link. A look with a style for an address gets it written as well, for output
	// going somewhere that cannot show one.
	equal(t, render(t, 40, "see [the docs](http://x/y) for more"), []string{
		"see the docs for more",
	})
	spelled := look()
	spelled.Target = grid.Style{Attr: grid.Dim}
	equal(t, rows(t, 40, mustRender(t, "see [the docs](http://x/y) for more", spelled)), []string{
		"see the docs (http://x/y) for more",
	})

	// A picture is what it was called and where it is, and the name points at it.
	equal(t, render(t, 40, "![a diagram](d.png)"), []string{"[a diagram]"})
	// A bare address is its own text, and saying it twice would be noise.
	equal(t, render(t, 40, "at <http://x/y> now"), []string{"at http://x/y now"})
}

func TestTheThingsGithubAddedAreReadToo(t *testing.T) {
	// Tables, tasks, strikethrough and bare addresses are what people actually write,
	// whatever the specification says is core.
	equal(t, render(t, 30, "- [x] done\n- [ ] not"), []string{
		"• [x] done",
		"• [ ] not",
	})
	equal(t, render(t, 30, "~~gone~~ and http://x/y"), []string{"gone and http://x/y"})
}

func TestABreakIsAsWideAsTheRoomItSeparates(t *testing.T) {
	// Stretched to the width rather than wrapped to it. A rule that wrapped would come
	// out as several rows of dashes, which is the one thing it must not look like.
	equal(t, render(t, 12, "above\n\n---\n\nbelow"), []string{
		"above",
		"",
		"────────────",
		"",
		"below",
	})
}

func TestAnOrderedListKeepsTheNumberItStartsFrom(t *testing.T) {
	// Zero is a start a document may legitimately write, and renumbering it silently
	// changes what the document says.
	equal(t, render(t, 20, "0. zero\n1. one"), []string{
		"0. zero",
		"1. one",
	})
	equal(t, render(t, 20, "3. three\n4. four"), []string{
		"3. three",
		"4. four",
	})
}

func TestAnEmptyListItemIsStillAnItem(t *testing.T) {
	// Its mark waits for the first block inside it. With no block to attach the mark
	// to, the item would leave the list without a trace of itself.
	got := render(t, 20, "-\n- two")
	if len(got) != 2 {
		t.Fatalf("got %q, want a row for each item", got)
	}
	if strings.TrimRight(got[1], " ") == "" {
		t.Fatalf("got %q, want the second item on the second row", got)
	}
}

func TestATableRuleIsAsWideAsItsColumnAndNoWider(t *testing.T) {
	// The divider is configuration and may be more than one column: two characters,
	// or one a terminal draws double-width. Counting repetitions rather than columns
	// made the rule overrun its own column and push the rest of the row along, which
	// is the one thing a table cannot do.
	wide := look()
	wide.Glyphs.Divider = "──"
	source := "| ab | cd |\n| --- | --- |\n| 1 | 2 |"

	got := rows(t, 40, mustRender(t, source, wide))
	if len(got) < 2 {
		t.Fatalf("drawn:\n%s", strings.Join(got, "\n"))
	}
	narrow := look()
	narrow.Glyphs.Divider = "─"
	want := rows(t, 40, mustRender(t, source, narrow))
	for i := range min(len(got), len(want)) {
		if text.Width(got[i]) != text.Width(want[i]) {
			t.Fatalf("row %d is %d columns with a two-column divider and %d with a one-column one:\n%q\n%q",
				i, text.Width(got[i]), text.Width(want[i]), got[i], want[i])
		}
	}
}

func TestAnAutolinkShowsWhatWasWrittenAndPointsWhereItGoes(t *testing.T) {
	// The label and the destination are two facts. They differ whenever the protocol
	// was inferred rather than written, and for an address they always differ: the
	// address is what the document says, and a mail client needs a scheme.
	for _, tc := range []struct {
		source string
		shown  string
		target string
	}{
		{source: "<https://example.test/a>", shown: "https://example.test/a", target: "https://example.test/a"},
		{source: "<ada@example.test>", shown: "ada@example.test", target: "mailto:ada@example.test"},
	} {
		doc := mustRender(t, tc.source, look())
		s := grid.NewSurface(60, doc.HeightForWidth(60))
		doc.Draw(s.View())

		var shown strings.Builder
		for x := range 60 {
			cell := cellAt(s, x, 0)
			if cell.Width() > 0 && cell.Content() != "" {
				shown.WriteString(cell.Content())
			}
		}
		if got := strings.TrimSpace(shown.String()); got != tc.shown {
			t.Errorf("%s shows %q, want %q", tc.source, got, tc.shown)
		}
		if got := cellAt(s, 0, 0).Link; got != tc.target {
			t.Errorf("%s points at %q, want %q", tc.source, got, tc.target)
		}
	}
}

func TestAQuotationKeepsItsBarThroughAListAndTheOtherWayRound(t *testing.T) {
	// A bar and a mark do not occupy the same columns, and they are not in a fixed
	// order: a list in a quotation is a bar then a bullet, and a quotation in a list
	// item is a bullet then a bar. Letting the mark replace the bar lost the bar from
	// every item of a quoted list and shifted the list left by the width of it.
	for source, want := range map[string][]string{
		"> - one\n> - two":          {"│ • one", "│ • two"},
		"- > quoted":                {"• │ quoted"},
		"> para\n>\n> - a\n>   - b": {"│ para", "│", "│ • a", "│   • b"},
	} {
		if got := render(t, 30, source); !slices.Equal(got, want) {
			t.Errorf("%q drawn as\n%s\nwant\n%s", source, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

func TestAQuotationsBarStandsInTheQuotationsColumnsOnEveryRow(t *testing.T) {
	// The bar belongs to the quotation, so it stands where the quotation does. Hanging
	// it off the left of each row's own text put it in the right place only on the
	// first row of an item, which is the one padded out to the item's indent — so a
	// quoted list item that wrapped drew its bar underneath its own second line, and
	// further in for every level of nesting.
	for source, want := range map[string][]string{
		"> - one two": {"│ • one", "│   two"},
		"- > one two": {"• │ one", "  │ two"},
		"> one two":   {"│ one", "│ two"},
	} {
		if got := render(t, 7, source); !slices.Equal(got, want) {
			t.Errorf("%q at width 7 drawn as\n%s\nwant\n%s",
				source, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

func TestATableRuleFillsItsColumnExactly(t *testing.T) {
	for _, divider := range []string{"界", "\u0301", "a\tb", "🇺"} {
		t.Run(divider, func(t *testing.T) {
			glyphs := look()
			glyphs.Glyphs.Divider = divider
			got := rows(t, 40, mustRender(t, "| abcdefghijklmnopqrs | size |\n| --- | --- |\n| value | data |\n", glyphs))
			if len(got) != 3 {
				t.Fatalf("the table drew %d rows: %q", len(got), got)
			}
			column := func(row string) int {
				before, _, found := strings.Cut(row, "│")
				if !found {
					t.Fatalf("no column separator in %q", row)
				}
				return text.Width(before)
			}
			bar := column(got[0])
			for _, row := range got {
				if at := column(row); at != bar {
					t.Errorf("the column separator is in column %d of %q and %d of %q", at, row, bar, got[0])
				}
			}
		})
	}
}

func TestNestedListAndQuotePrefixesFollowTheSourceOrder(t *testing.T) {
	equal(t, render(t, 20, "- - child\n- next"), []string{"• • child", "• next"})
	equal(t, render(t, 16, "- > - long text goes here"), []string{"• │ • long text", "  │   goes here"})
	equal(t, render(t, 20, "1. > - ```\n   >   data\n   >   ```"), []string{"1. │ • data"})
}
