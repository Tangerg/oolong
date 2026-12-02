package markdown_test

import (
	"math"
	"sync"
	"testing"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
)

type measuringChild func(int) int

func (child measuringChild) HeightForWidth(width int) int { return child(width) }
func (measuringChild) Draw(grid.View)                     {}

func TestEmptyDocumentProjectsNothing(t *testing.T) {
	var doc markdown.Doc
	if got := doc.HeightForWidth(80); got != 0 {
		t.Fatalf("empty document height = %d, want 0", got)
	}
	surface := grid.NewSurface(2, 1)
	view := surface.View()
	view.Text(0, 0, "x", grid.Style{})
	doc.Draw(view)
	if cell, _ := surface.CellAt(0, 0); cell.Content() != "x" {
		t.Fatalf("empty document altered the surface: %q", cell.Content())
	}
	if rows := doc.Rows(2); len(rows) != 0 {
		t.Fatalf("empty document projected %d rows", len(rows))
	}
}

func TestAbsentSnapshotIsAlreadyEmpty(t *testing.T) {
	var snapshot *markdown.Snapshot
	if err := snapshot.PrepareWidth(t.Context(), 80); err != nil {
		t.Fatal(err)
	}
	body, ready := snapshot.PreparedLayout(80)
	if !ready || body.HeightForWidth(80) != 0 {
		t.Fatal("absent snapshot did not report a ready empty layout")
	}
}

func TestLayoutCannotPublishAgainstReplacedBlocks(t *testing.T) {
	var doc markdown.Doc
	replacement := mustRender(t, "replacement\n\nnext", markdown.Look{})
	var appearance markdown.Look
	appearance.SetRenderer(markdown.FencedCode, func(string, string) (grid.Drawable, error) {
		return measuringChild(func(int) int {
			doc.SetBlocks(replacement)
			return 2
		}), nil
	})
	doc.SetBlocks(mustRender(t, "~~~custom\nold\n~~~", appearance))
	if height := doc.HeightForWidth(20); height != 2 {
		t.Fatal("measurement did not finish against its original block sequence")
	}
	rows := doc.Rows(20)
	if doc.Len() != 2 || len(rows) != 3 || rows[0].Content.String() != "replacement" || rows[2].Content.String() != "next" {
		t.Fatalf("after replacement: %d logical blocks, rows %+v", doc.Len(), rows)
	}
}

func TestDocumentRejectsUnrepresentableRowsWithoutReplacingItsLayout(t *testing.T) {
	measured := 0
	var appearance markdown.Look
	appearance.SetRenderer(markdown.FencedCode, func(string, string) (grid.Drawable, error) {
		return measuringChild(func(width int) int {
			measured++
			if width == 1 {
				return math.MaxInt
			}
			return 1
		}), nil
	})
	var doc markdown.Doc
	doc.SetBlocks(mustRender(t, "~~~custom\nblock\n~~~\n\nend", appearance))
	if height := doc.HeightForWidth(10); height != 3 {
		t.Fatalf("wide layout height = %d, want 3", height)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("accepted overflowing Markdown coordinates")
			}
		}()
		doc.HeightForWidth(1)
	}()
	if height := doc.HeightForWidth(10); height != 3 || measured != 2 {
		t.Fatalf("wide layout after refusal: height %d, measurements %d", height, measured)
	}
}

func TestPreparedWidthsCanBeReadConcurrently(t *testing.T) {
	body, err := markdown.NewRenderer(markdown.RendererConfig{})(t.Context(), "one two")
	if err != nil {
		t.Fatal(err)
	}
	var readers sync.WaitGroup
	for _, tc := range []struct {
		width, rows int
		last        string
	}{{3, 2, "t"}, {7, 1, "o"}} {
		readers.Go(func() {
			for range 100 {
				if got := body.HeightForWidth(tc.width); got != tc.rows {
					t.Errorf("width %d: height %d, want %d", tc.width, got, tc.rows)
					return
				}
				view := grid.NewSurface(tc.width, tc.rows)
				body.Draw(view.View())
				cell, _ := view.CellAt(0, tc.rows-1)
				if cell.Content() != tc.last {
					t.Errorf("width %d: last row starts with %q, want %q", tc.width, cell.Content(), tc.last)
					return
				}
			}
		})
	}
	readers.Wait()
}

func TestThematicBreakProjectsDecorationWithinTheVisibleClip(t *testing.T) {
	for _, glyph := range []string{"-", "ab", "界"} {
		var doc markdown.Doc
		doc.SetBlocks(mustRender(t, "---", markdown.Look{Glyphs: markdown.Glyphs{Divider: glyph}}))
		if got := doc.HeightForWidth(math.MaxInt); got != 1 {
			t.Fatalf("height = %d", got)
		}
		if rows := doc.Rows(math.MaxInt); len(rows) != 1 || rows[0].Content.String() != "" {
			t.Fatal("a thematic break must occupy one semantic row without inventing document text")
		}
		screen := grid.NewSurface(2, 1)
		doc.Draw(screen.View().Sub(grid.Area(-4, 0, math.MaxInt, 1)))
		first, _ := screen.CellAt(0, 0)
		if got := first.Content(); got != string([]rune(glyph)[0]) {
			t.Fatalf("%q clipped at column 4: %q", glyph, got)
		}
	}
}

func TestNarrowPrefixLeavesRoomForTheBody(t *testing.T) {
	look := markdown.Look{Glyphs: markdown.Glyphs{Bar: "|", Bullet: "-", Divider: "="}}
	for _, tc := range []struct{ source, first string }{
		{"> > word", "w"}, {"- code", "c"}, {"> ```\n> code\n> ```", "c"}, {"> ---", "="},
	} {
		var doc markdown.Doc
		doc.SetBlocks(mustRender(t, tc.source, look))
		surface := grid.NewSurface(1, 1)
		doc.Draw(surface.View())
		if first := cellAt(surface, 0, 0).Content(); first != tc.first {
			t.Errorf("%q: drew %q, want %q", tc.source, first, tc.first)
		}
		rows := doc.Rows(1)
		if len(rows) == 0 || rows[0].Offset != 0 {
			t.Errorf("%q: no projected body in the visible column: %+v", tc.source, rows)
		}
	}
}

func TestEmptyTableStillBudgetsItsSeparators(t *testing.T) {
	var doc markdown.Doc
	doc.SetBlocks(mustRender(t, "|||\n|-|-|\n|||", markdown.Look{Glyphs: markdown.Glyphs{Bar: "|"}}))
	for _, row := range doc.Rows(1) {
		if row.Content.String() != "" {
			t.Fatalf("empty cells at width one project decoration past the edge: %q", row.Content.String())
		}
	}
}
