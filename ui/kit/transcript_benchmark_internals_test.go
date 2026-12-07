package kit

import (
	"fmt"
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
	view := grid.NewSurface(80, 24).View()
	root.Draw(view)
	source := model.Layout()
	first, _ := source.Hit(base.Point{})
	last, _ := source.Hit(base.Point{Row: count - 1, Col: 11})
	model.Selection().Set(model.Layout(), base.TextRange{Start: first.Start, End: last.End})
	b.ReportAllocs()
	for b.Loop() {
		root.Draw(view)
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
	start, visible := transcript.MatchesIn(transcript.Layout(), 4, 10)
	if start != 0 || len(visible) != 2 {
		t.Fatalf("visible range = [%d:%d], want [0:2]", start, start+len(visible))
	}
}
