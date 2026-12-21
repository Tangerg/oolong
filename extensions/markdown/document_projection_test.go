package markdown_test

import (
	"context"
	"math"
	"reflect"
	"sync"
	"testing"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

type measuringChild func(int) int

func (child measuringChild) HeightForWidth(width int) int { return child(width) }
func (measuringChild) Draw(grid.View)                     {}

func TestEmptyDocumentProjectsNothing(t *testing.T) {
	var doc markdown.Snapshot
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

func TestDocumentRejectsUnrepresentableRowsWithoutReplacingItsLayout(t *testing.T) {
	measured := 0
	var appearance markdown.Look
	appearance.RenderCode = func(context.Context, string, string) (grid.Drawable, error) {
		return measuringChild(func(width int) int {
			measured++
			if width == 1 {
				return math.MaxInt
			}
			return 1
		}), nil
	}
	doc := mustRender(t, "~~~custom\nblock\n~~~\n\nend", appearance)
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
	body, err := markdown.Look{}.Renderer()(t.Context(), "one two", nil)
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
		doc := mustRender(t, "---", markdown.Look{Glyphs: markdown.Glyphs{Divider: glyph}})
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
		doc := mustRender(t, tc.source, look)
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

// Code is copied a source line at a time, so each row of a wrapped code line
// says which line of the block it shows and how it rejoins the row above.
func TestCodeRowsNameTheirLineInTheBlock(t *testing.T) {
	doc := mustRender(t, "```\nab cd\nef\n```", markdown.Look{})
	want := []text.Row{
		{Content: text.Of("ab", grid.Style{}), SourceLine: 1},
		{Content: text.Of("cd", grid.Style{}), SourceLine: 1, Joined: true, Gap: " "},
		{Content: text.Of("ef", grid.Style{}), SourceLine: 2},
	}
	if got := doc.Rows(3); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows = %+v, want %+v", got, want)
	}
}

func TestEmptyTableStillBudgetsItsSeparators(t *testing.T) {
	doc := mustRender(t, "|||\n|-|-|\n|||", markdown.Look{Glyphs: markdown.Glyphs{Bar: "|"}})
	for _, row := range doc.Rows(1) {
		if row.Content.String() != "" {
			t.Fatalf("empty cells at width one project decoration past the edge: %q", row.Content.String())
		}
	}
}

func TestTableDelimiterFixesRecordWidth(t *testing.T) {
	const head = "| name | count |\n| --- | ---: |\n"
	got := mustRender(t, head+"| tea |\n| 水 | 2 | extra |", markdown.Look{})
	want := mustRender(t, head+"| tea | |\n| 水 | 2 |", markdown.Look{})
	for _, width := range []int{5, 32} {
		if !reflect.DeepEqual(got.Rows(width), want.Rows(width)) {
			t.Errorf("missing and excess cells changed the declared columns at width %d", width)
		}
	}
}

func TestPreparedMarkdownRetainsSelectableRowsWhenTheSourceChangesWidth(t *testing.T) {
	doc := mustRender(t, "abcdef", markdown.Look{})
	if err := doc.PrepareWidth(t.Context(), 3); err != nil {
		t.Fatal(err)
	}
	pinned, ok := doc.PreparedLayout(3)
	if !ok {
		t.Fatal("missing prepared width")
	}
	if err := doc.PrepareWidth(t.Context(), 20); err != nil {
		t.Fatal(err)
	}
	projector, ok := pinned.(text.Projector)
	if !ok {
		t.Fatal("prepared Markdown lost its row projection")
	}
	rows := projector.Rows(20)
	if len(rows) != 2 || rows[1].Content.String() != "def" {
		t.Fatalf("reflowed pinned rows: %v", rows)
	}
	rows[1].Content = text.Line{}
	if got := projector.Rows(1)[1].Content.String(); got != "def" {
		t.Fatalf("caller changed the pinned rows: %q", got)
	}
}
