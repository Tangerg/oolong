package kit_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// BenchmarkParagraphClippedDraw keeps the retained content large while the visible
// terminal window stays fixed. A viewport projects a full-height child view through a
// small clip, so steady-state drawing should be paid for by visible rows rather than
// by the rows hidden above and below it.
func BenchmarkParagraphClippedDraw(b *testing.B) {
	const (
		rows    = 10_000
		visible = 40
	)
	paragraph := kit.NewParagraph(strings.Repeat("content\n", rows), grid.Style{})
	height := paragraph.HeightForWidth(80)
	surface := grid.NewSurface(80, visible)
	view := surface.View().Sub(grid.Area(0, -height/2, 80, height))

	b.ReportAllocs()
	b.ReportMetric(visible, "visible-rows/op")
	b.ResetTimer()
	for b.Loop() {
		paragraph.Draw(view)
	}
}

func BenchmarkCappedParagraphReflow(b *testing.B) {
	for _, tc := range []struct{ name, source string }{
		{"many-lines", strings.Repeat("Preview row with some words and a link.\n", 500)},
		{"one-line", strings.Repeat("line one two three four ", 12_000)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			paragraph := kit.NewParagraph(tc.source, grid.Style{})
			paragraph.MaxRows, paragraph.Ellipsis = 3, "…"
			width := 40
			b.ReportAllocs()
			for b.Loop() {
				width = 81 - width // Alternate 40 and 41 to measure a fresh layout.
				if got := paragraph.HeightForWidth(width); got != 3 {
					b.Fatalf("height = %d, want 3", got)
				}
			}
			rows := paragraph.Rows(width)
			if !strings.HasSuffix(rows[2].Content.String(), paragraph.Ellipsis) {
				b.Fatal("last visible row lacks a truncation marker")
			}
		})
	}
}

func BenchmarkParagraphWrappedLinksDraw(b *testing.B) {
	const (
		target  = "https://example.test/reference/0123456789abcdef"
		width   = 40
		visible = 40
	)
	line := make(text.Line, 0, 1024)
	for range 512 {
		line = append(line, text.Span{Text: target}, text.Span{Text: " extra ", Style: grid.Style{Attr: grid.Bold}})
	}
	paragraph := kit.NewParagraph("", grid.Style{})
	paragraph.SetText([]text.Line{line})
	paragraph.SetLinks(kit.LinkConfig{Enabled: true})
	height := paragraph.HeightForWidth(width)
	surface := grid.NewSurface(width, visible)
	view := surface.View().Sub(grid.Area(0, -height/2, width, height))

	b.ReportAllocs()
	for b.Loop() {
		paragraph.Draw(view)
	}
	count := 0
	for y := range visible {
		for x := range width {
			cell, ok := surface.CellAt(x, y)
			if ok && cell.Link == target {
				count++
			}
		}
	}
	if count == 0 {
		b.Fatal("no links in the viewport")
	}
	b.ReportMetric(float64(count), "linked-cells/op")
}

func BenchmarkCodeClippedDraw(b *testing.B) {
	const (
		rows    = 10_000
		visible = 40
	)
	lines := make([]text.Line, rows)
	for i := range lines {
		lines[i] = text.Of("package content", grid.Style{})
	}
	code := kit.NewCode(lines)
	code.Gutter = kit.LineNumbers{Separator: "│"}
	height := code.HeightForWidth(80)
	surface := grid.NewSurface(80, visible)
	view := surface.View().Sub(grid.Area(0, -height/2, 80, height))

	b.ReportAllocs()
	b.ReportMetric(visible, "visible-rows/op")
	b.ResetTimer()
	for b.Loop() {
		code.Draw(view)
	}
}

func BenchmarkPaletteClippedDraw(b *testing.B) {
	const (
		rows    = 10_000
		visible = 40
	)
	found := make([]base.Found, rows)
	for i := range found {
		found[i] = base.Found{
			Command: base.Command{Name: "inspect-session", Title: "Inspect a running session"},
			At:      []int{0, 2, 5},
		}
	}
	palette := kit.Palette{Found: found, Selected: rows / 2}
	surface := grid.NewSurface(80, visible)
	view := surface.View().Sub(grid.Area(0, -rows/2, 80, rows))

	b.ReportAllocs()
	b.ReportMetric(visible, "visible-rows/op")
	b.ResetTimer()
	for b.Loop() {
		palette.Draw(view)
	}
}

func BenchmarkEntryClippedDraw(b *testing.B) {
	const (
		rows    = 10_000
		visible = 40
	)
	entry := kit.Entry{Label: "source", Body: kit.NewParagraph(strings.Repeat("content\n", rows), grid.Style{})}
	height := entry.HeightForWidth(80)
	surface := grid.NewSurface(80, visible)
	view := surface.View().Sub(grid.Area(0, -height/2, 80, height))

	b.ReportAllocs()
	b.ReportMetric(visible, "visible-rows/op")
	b.ResetTimer()
	for b.Loop() {
		entry.Draw(view)
	}
}
