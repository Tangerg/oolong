package kit_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestParagraphHeightFollowsWidth(t *testing.T) {
	p := kit.NewParagraph("one two three four", grid.Style{})
	if got := p.HeightForWidth(9); got != 3 {
		t.Fatalf("height at 9 = %d, want 3", got)
	}
	if got := p.HeightForWidth(4); got != 5 {
		t.Fatalf("height at 4 = %d, want 5", got)
	}
	// And what it reports is what it draws, or a container's layout is a guess.
	rows := gridtest.Paint(9, p.HeightForWidth(9), func(v grid.View) { p.Draw(v) })
	gridtest.RequireRows(t, rows, []string{"one two..", "three....", "four....."})
}

func TestParagraphMeasuresContentBeforeItHasDrawableWidth(t *testing.T) {
	p := kit.NewParagraph("one two\nthree", grid.Style{})
	p.Indent = 3
	want := p.HeightForWidth(p.Indent + 1)
	for _, width := range []int{-1, 0, 1, p.Indent} {
		if got := p.HeightForWidth(width); got != want {
			t.Errorf("height at width %d = %d, want one-column height %d", width, got, want)
		}
	}
}

func TestParagraphKeepsNewlinesAsLineBreaks(t *testing.T) {
	p := kit.NewParagraph("first\rsecond\r\nthird\n", grid.Style{})
	rows := gridtest.Paint(6, p.HeightForWidth(6), p.Draw)
	gridtest.RequireRows(t, rows, []string{"first.", "second", "third.", "......"})
}

func TestParagraphIndentsEveryRow(t *testing.T) {
	p := kit.NewParagraph("one two three", grid.Style{})
	p.Indent = 2
	rows := gridtest.Paint(7, 3, func(v grid.View) { p.Draw(v) })
	gridtest.RequireRows(t, rows, []string{"..one..", "..two..", "..three"})
}

func TestParagraphCapsItsHeight(t *testing.T) {
	p := kit.NewParagraph("one two three four five", grid.Style{})
	p.Ellipsis = kit.Unicode().Ellipsis
	p.MaxRows = 2
	if got := p.HeightForWidth(6); got != 2 {
		t.Fatalf("height = %d, want the cap", got)
	}
	rows := gridtest.Paint(6, 2, func(v grid.View) { p.Draw(v) })
	// The last surviving row usually fits, so truncating it would say nothing. It
	// still has to tell the reader there is more.
	if !strings.Contains(rows[1], "…") {
		t.Fatalf("last row = %q, want it to say it was cut", rows[1])
	}
}

func TestParagraphRewrapsWhenItsRowCapChanges(t *testing.T) {
	p := kit.NewParagraph("one two three four five", grid.Style{})
	if got := p.HeightForWidth(6); got <= 2 {
		t.Fatalf("uncapped height = %d, want more than two rows", got)
	}
	p.MaxRows = 2
	if got := p.HeightForWidth(6); got != 2 {
		t.Fatalf("height after changing the cap = %d, want 2", got)
	}
}

func TestParagraphCapAtALogicalLineBoundary(t *testing.T) {
	for _, tc := range []struct{ source, last string }{
		{"one\ntwo", "two..."},
		{"one\ntwo\n", "two….."},
	} {
		p := kit.NewParagraph(tc.source, grid.Style{})
		p.MaxRows, p.Ellipsis = 2, "…"
		rows := gridtest.Paint(6, p.HeightForWidth(6), p.Draw)
		gridtest.RequireRows(t, rows, []string{"one...", tc.last})
	}
}

func TestParagraphRewrapsWhenItsTextChanges(t *testing.T) {
	// The wrap is memoised because it is asked for twice a frame. A memo that
	// outlived its content would show the old text forever.
	p := kit.NewParagraph("short", grid.Style{})
	if got := p.HeightForWidth(20); got != 1 {
		t.Fatalf("height = %d", got)
	}
	p.SetText(kit.NewParagraph("one\ntwo\nthree", grid.Style{}).Lines())
	if got := p.HeightForWidth(20); got != 3 {
		t.Fatalf("height after the text changed = %d, want 3", got)
	}
}

func TestParagraphOwnsItsTextAndReturnsSnapshots(t *testing.T) {
	lines := []text.Line{text.Of("original", grid.Style{})}
	var paragraph kit.Paragraph
	paragraph.SetText(lines)
	lines[0][0].Text = "changed input"
	if got := paragraph.Lines()[0].String(); got != "original" {
		t.Fatalf("paragraph text = %q after caller mutation", got)
	}

	snapshot := paragraph.Lines()
	snapshot[0][0].Text = "changed snapshot"
	if got := paragraph.Lines()[0].String(); got != "original" {
		t.Fatalf("paragraph text = %q after snapshot mutation", got)
	}
}

// linkedCells is the target on every column of a row, so a test can state exactly
// which columns became clickable.
func linkedCells(v grid.View, y, width int) []string {
	out := make([]string, width)
	for x := range width {
		out[x] = gridtest.CellAt(v, x, y).Link
	}
	return out
}

func TestParagraphMakesURLsClickable(t *testing.T) {
	s := grid.NewSurface(30, 3)
	p := kit.NewParagraph("go to https://a.test now", grid.Style{})
	p.SetLinks(kit.LinkConfig{Enabled: true})
	p.Draw(s.View())

	got := linkedCells(s.View(), 0, 30)
	for x := range len("go to ") {
		if got[x] != "" {
			t.Errorf("column %d, before the URL, is linked to %q", x, got[x])
		}
	}
	for x := len("go to "); x < len("go to https://a.test"); x++ {
		if got[x] != "https://a.test" {
			t.Errorf("column %d = %q, want the URL", x, got[x])
		}
	}
	if after := len("go to https://a.test"); got[after] != "" {
		t.Errorf("the space after the URL is linked to %q", got[after])
	}
}

func TestParagraphLeavesTextAloneUnlessAsked(t *testing.T) {
	// Text a program composed itself has no URLs worth finding, and scanning every
	// line on every width change is not free.
	s := grid.NewSurface(30, 3)
	kit.NewParagraph("go to https://a.test now", grid.Style{}).Draw(s.View())
	for x, target := range linkedCells(s.View(), 0, 30) {
		if target != "" {
			t.Fatalf("column %d is linked without being asked: %q", x, target)
		}
	}
}

// TestParagraphKeepsAWrappedURLWhole is the case that makes detecting on the logical
// line necessary. Read row by row, the first half of a split URL is a shorter address
// that resolves somewhere else, and a hyperlink to the wrong page is worse than none.
func TestParagraphKeepsAWrappedURLWhole(t *testing.T) {
	const url = "https://example.com/a/long/path"
	s := grid.NewSurface(12, 6)
	p := kit.NewParagraph(url, grid.Style{})
	p.SetLinks(kit.LinkConfig{Enabled: true})
	p.Draw(s.View())

	v, rows := s.View(), 0
	for y := range 6 {
		linked := 0
		for _, target := range linkedCells(v, y, 12) {
			if target == "" {
				continue
			}
			linked++
			if target != url {
				t.Fatalf("row %d links to %q, want the whole URL", y, target)
			}
		}
		if linked > 0 {
			rows++
		}
	}
	if rows < 3 {
		t.Fatalf("the URL was linked on %d rows, want it split across several", rows)
	}
}

func TestParagraphAnswersAClick(t *testing.T) {
	s := grid.NewSurface(30, 3)
	p := kit.NewParagraph("go to https://a.test now", grid.Style{})
	p.SetLinks(kit.LinkConfig{Enabled: true})
	p.Draw(s.View())

	if got, ok := p.LinkAt(8, 0, 30); !ok || got.Target != "https://a.test" {
		t.Errorf("a click inside the URL found %+v (%v)", got, ok)
	}
	if _, ok := p.LinkAt(1, 0, 30); ok {
		t.Error("a click before the URL found one")
	}
	if _, ok := p.LinkAt(8, 1, 30); ok {
		t.Error("a click on an empty row found one")
	}
}

func TestParagraphHitTestingReadsCurrentTextWithoutDrawHistory(t *testing.T) {
	// A passive block has no committed geometry cache: replacing its content changes
	// the pure layout query immediately and does not require a clearing draw.
	s := grid.NewSurface(30, 3)
	p := kit.NewParagraph("go to https://a.test now", grid.Style{})
	p.SetLinks(kit.LinkConfig{Enabled: true})
	p.Draw(s.View())
	if _, ok := p.LinkAt(8, 0, 30); !ok {
		t.Fatal("no link was recorded to begin with")
	}

	p.SetText(nil)
	if got, ok := p.LinkAt(8, 0, 30); ok {
		t.Errorf("a click still finds %+v after the text was replaced", got)
	}
}

// TestParagraphDoesNotLinkATruncatedRow: a row cut off with an ellipsis no longer
// draws the text its range describes, so a link stamped from that range would land
// on the ellipsis rather than on any address.
func TestParagraphDoesNotLinkATruncatedRow(t *testing.T) {
	s := grid.NewSurface(20, 2)
	p := kit.NewParagraph("first line here\nhttps://a.test is on the second row", grid.Style{})
	p.SetLinks(kit.LinkConfig{Enabled: true})
	p.MaxRows = 2
	p.Draw(s.View())

	v := s.View()
	for y := range 2 {
		for x, target := range linkedCells(v, y, 20) {
			if target == "" {
				continue
			}
			if c := gridtest.CellAt(v, x, y); c.Content() == "…" {
				t.Errorf("the ellipsis at (%d,%d) is linked to %q", x, y, target)
			}
		}
	}
}

// TestParagraphCopiesAsAParagraph is the end of the chain that began with the wrap
// recording where each row came from. What the user copies out of a narrow window
// has to paste as the text that was written, not as a column of fragments.
func TestParagraphCopiesAsAParagraph(t *testing.T) {
	transcript := base.NewTranscript(base.TranscriptConfig{})
	source := "the quick brown fox jumps over it\nand a second line"
	if _, err := transcript.Add(kit.NewParagraph(source, grid.Style{})); err != nil {
		t.Fatal(err)
	}
	stageContent(t, transcript, 12)
	if transcript.Layout().Height() < 4 {
		t.Fatalf("wrapped rows=%d", transcript.Layout().Height())
	}
	first, ok := transcript.Layout().Hit(base.Point{Row: 0, Col: 0})
	if !ok {
		t.Fatal("first rendered cell has no logical text")
	}
	lastRow := transcript.Layout().Rows(transcript.Layout().EndRow()-1, 1)[0]
	last, ok := transcript.Layout().Hit(base.Point{Row: transcript.Layout().EndRow() - 1, Col: lastRow.Offset + lastRow.Content.Width() - 1})
	if !ok {
		t.Fatal("last rendered cell has no logical text")
	}
	var selection base.Selection
	selection.Set(transcript.Layout(), base.TextRange{Start: first.Start, End: last.End})
	if got, err := selection.Text(transcript.Layout()); err != nil || got != source {
		t.Fatalf("copy=%q err=%v", got, err)
	}
}

func TestParagraphCopiesAWordItHadToBreak(t *testing.T) {
	const word = "supercalifragilisticexpialidocious"
	transcript := base.NewTranscript(base.TranscriptConfig{})
	if _, err := transcript.Add(kit.NewParagraph(word, grid.Style{})); err != nil {
		t.Fatal(err)
	}
	stageContent(t, transcript, 10)
	first, ok := transcript.Layout().Hit(base.Point{Row: 0, Col: 0})
	if !ok {
		t.Fatal("first rendered cell has no logical text")
	}
	lastRow := transcript.Layout().Rows(transcript.Layout().EndRow()-1, 1)[0]
	last, ok := transcript.Layout().Hit(base.Point{Row: transcript.Layout().EndRow() - 1, Col: lastRow.Offset + lastRow.Content.Width() - 1})
	if !ok {
		t.Fatal("last rendered cell has no logical text")
	}
	var selection base.Selection
	selection.Set(transcript.Layout(), base.TextRange{Start: first.Start, End: last.End})
	if got, err := selection.Text(transcript.Layout()); err != nil || got != word {
		t.Fatalf("copy=%q err=%v", got, err)
	}
}

// TestParagraphMakesAPathClickable. In program output the file is the commoner
// destination, and the line number after it is the useful half.
func TestParagraphMakesAPathClickable(t *testing.T) {
	s := grid.NewSurface(40, 3)
	p := kit.NewParagraph("failed at src/main.go:42 just now", grid.Style{})
	lookups := 0
	p.SetLinks(kit.LinkConfig{
		Enabled: true,
		Exists: func(path string) bool {
			lookups++
			return path == "src/main.go"
		},
	})
	detected := lookups
	p.HeightForWidth(40)
	p.Draw(s.View())

	destination, ok := p.LinkAt(len("failed at "), 0, 40)
	if !ok {
		t.Fatal("the path was not recorded")
	}
	if destination.Target != "src/main.go" || destination.Line != 42 {
		t.Errorf("a click found %+v, want the path at line 42", destination)
	}
	if lookups != detected {
		t.Fatalf("HeightForWidth, Draw or LinkAt performed %d new filesystem lookups", lookups-detected)
	}
	// A relative path gets no OSC 8: the terminal knows the directory and offers to
	// open it in the editor the user actually uses.
	for x := range 40 {
		if c := gridtest.CellAt(s.View(), x, 0); c.Link != "" {
			t.Errorf("column %d carries the hyperlink %q", x, c.Link)
			break
		}
	}
}

func TestParagraphFileHyperlinksUseTheSourcePath(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{`/Applications/Demo App.app`, "file:///Applications/Demo%20App.app"},
		{`C:\Build Logs\报告.log`, "file:///C:/Build%20Logs/%E6%8A%A5%E5%91%8A.log"},
		{`d:/logs/report.txt`, "file:///d:/logs/report.txt"},
		{`\\server\shared logs\report.txt`, "file://server/shared%20logs/report.txt"},
		{`\\?\UNC\server\share\a#b.txt`, "file://server/share/a%23b.txt"},
		{`\logs\report.txt`, ""},
		{`C:logs\report.txt`, ""},
		{`\\.\pipe\events`, ""},
	} {
		t.Run(tc.path, func(t *testing.T) {
			const width = 80
			surface := grid.NewSurface(width, 1)
			p := kit.NewParagraph(`"`+tc.path+`":42`, grid.Style{})
			p.SetLinks(kit.LinkConfig{Enabled: true, Exists: func(candidate string) bool { return candidate == tc.path }})
			p.Draw(surface.View())
			hit, ok := p.LinkAt(1, 0, width)
			if !ok || hit.Target != tc.path || hit.Line != 42 {
				t.Fatalf("hit = %+v, %v", hit, ok)
			}
			if got := gridtest.CellAt(surface.View(), 1, 0).Link; got != tc.want {
				t.Errorf("painted hyperlink = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParagraphStillHyperlinksAURL(t *testing.T) {
	s := grid.NewSurface(40, 3)
	p := kit.NewParagraph("see https://a.test now", grid.Style{})
	p.SetLinks(kit.LinkConfig{Enabled: true})
	p.Draw(s.View())

	if c := gridtest.CellAt(s.View(), len("see "), 0); c.Link != "https://a.test" {
		t.Errorf("the first column of the URL carries %+v", c)
	}
}

func TestACappedParagraphStillSaysWhatTheWrapSwallowed(t *testing.T) {
	// Rows exist so a copy can put a paragraph back together: each one carries what
	// the wrap consumed at the break above it, because neither a swallowed space nor
	// a split word is recoverable from the rows afterwards. The row a cap ends with
	// is still a row with a break above it.
	p := kit.NewParagraph("one two three four five", grid.Style{})
	p.Ellipsis = kit.Unicode().Ellipsis
	p.MaxRows = 2

	rows := p.Rows(6)
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want the cap", len(rows))
	}
	if !strings.Contains(rows[1].Content.String(), "…") {
		t.Fatalf("last row = %q, want it to say it was cut", rows[1].Content.String())
	}
	if rows[1].Gap != " " {
		t.Fatalf("the capped row reports gap %q, want the space the wrap swallowed", rows[1].Gap)
	}
}

func TestParagraphLinksUseTheTabsLogicalLineOriginAfterWrapping(t *testing.T) {
	const width = 6
	p := kit.NewParagraph("xxxxx y\t/a.c", grid.Style{})
	p.SetLinks(kit.LinkConfig{Enabled: true})
	if _, ok := p.LinkAt(0, 7, 0); ok {
		t.Fatal("a zero-width paragraph has no clickable cells")
	}
	s := grid.NewSurface(width, 3)
	p.Draw(s.View())
	for x, cell := range linkedCells(s.View(), 1, width) {
		_, hit := p.LinkAt(x, 1, width)
		want := x >= 2
		if hit != want || (cell == "file:///a.c") != want {
			t.Errorf("column %d: clicked=%t, terminal link=%q, want linked=%t", x, hit, cell, want)
		}
	}
}
