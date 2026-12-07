package kit

import (
	"fmt"
	"image"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type transcriptSearchRows int

func (r transcriptSearchRows) HeightForWidth(int) int { return int(r) }
func (transcriptSearchRows) Draw(grid.View)           {}

func BenchmarkTranscriptSelectedFrame(b *testing.B) {
	const count = 10_000
	lines := make([]text.Line, count)
	for i := range lines {
		lines[i] = text.Of("selected row", grid.Style{})
	}
	reader := NewTranscript(TranscriptConfig{})
	model := reader.Controller()
	_, err := model.Add(text.NewBlock(text.BlockConfig{Lines: lines}))
	testcheck.NoError(b, err)
	root := scenetest.For(b).Mount(reader.Element())
	screen := grid.NewScreen(80, 24)
	view := screen.Frame()
	root.Draw(view)
	source := model.Layout()
	first, _ := source.Hit(base.Point{})
	last, _ := source.Hit(base.Point{Row: count - 1, Col: 11})
	model.Selection().Set(model.Layout(), base.TextRange{Start: first.Start, End: last.End})
	b.ReportAllocs()
	for b.Loop() {
		view = screen.Frame()
		root.Draw(view)
	}
	if cell, ok := view.CellAt(0, 0); !ok || cell.Style != reader.appearance.palette().Selection {
		b.Fatal("first visible row lost its selection")
	}
}

func BenchmarkTranscriptMatchedFrame(b *testing.B) {
	const rows = 100_000
	for _, overlap := range []bool{false, true} {
		b.Run(fmt.Sprintf("overlap=%t", overlap), func(b *testing.B) {
			reader := NewTranscript(TranscriptConfig{})
			model := reader.Controller()
			_, err := model.Add(transcriptSearchRows(rows))
			testcheck.NoError(b, err)
			root := scenetest.For(b).Mount(reader.Element())
			screen := grid.NewScreen(80, 24)
			view := screen.Frame()
			root.Draw(view)
			spans := make([]base.Span, rows)
			for i := range spans {
				spans[i].Width = 1
			}
			matches := []base.Match{{Spans: spans}}
			if overlap {
				for i := range rows {
					matches = append(matches, base.Match{Row: i, Spans: spans[i : i+1]})
				}
			}
			testcheck.NoError(b, model.SetMatches(model.Layout(), matches))
			model.Scroll().ToBottom()
			b.ReportAllocs()
			for b.Loop() {
				view = screen.Frame()
				root.Draw(view)
			}
			if cell, ok := view.CellAt(0, 23); !ok || cell.Style != reader.appearance.palette().Selection {
				b.Fatal("last visible row lost its match")
			}
		})
	}
}

// BenchmarkTranscriptMarkCommittedHistory asks the performance-model question
// directly: does drawing a fixed viewport become more expensive as search matches
// accumulate entirely before it?
func BenchmarkTranscriptMarkCommittedHistory(b *testing.B) {
	for _, count := range []int{1_000, 100_000} {
		b.Run(fmt.Sprintf("matches=%d", count), func(b *testing.B) {
			scenes := scenetest.For(b)

			matches := make([]base.Match, count)
			for i := range matches {
				matches[i] = base.Match{Row: i, Spans: []base.Span{{Width: 1}}}
			}
			transcript := NewTranscript(TranscriptConfig{})
			if _, err := transcript.Controller().Add(transcriptSearchRows(count)); err != nil {
				b.Fatal(err)
			}
			scenes.Mount(transcript.Element()).Draw(grid.NewSurface(80, 24).View())
			testcheck.NoError(b, transcript.Controller().SetMatches(transcript.Controller().Layout(), matches))
			view := grid.NewSurface(80, 24).View()
			from := count + 100

			b.ResetTimer()
			for range b.N {
				transcript.mark(view, from, transcript.Controller().Layout())
			}
		})
	}
}

func TestVisibleMatchesIncludesTheOneCrossingTheViewportEdge(t *testing.T) {
	scenes := scenetest.For(t)

	matches := []base.Match{
		{Row: 2, Spans: make([]base.Span, 3)}, // reaches row 4
		{Row: 6, Spans: []base.Span{{Width: 1}}},
		{Row: 20, Spans: []base.Span{{Width: 1}}},
	}
	transcript := base.NewTranscript(base.TranscriptConfig{})
	if _, err := transcript.Add(transcriptSearchRows(21)); err != nil {
		t.Fatal(err)
	}
	scenes.Mount(transcript.Element()).Draw(grid.NewSurface(20, 2).View())
	testcheck.NoError(t, transcript.SetMatches(transcript.Layout(), matches))
	var indices []int
	var rects []image.Rectangle
	for index, rect := range transcript.MatchesIn(transcript.Layout(), 4, 10) {
		indices = append(indices, index)
		rects = append(rects, rect)
	}
	if !slices.Equal(indices, []int{0, 1}) || !slices.Equal(rects, []image.Rectangle{image.Rect(0, 4, 0, 5), image.Rect(0, 6, 1, 7)}) {
		t.Fatalf("visible search spans = %v %v", indices, rects)
	}
}
