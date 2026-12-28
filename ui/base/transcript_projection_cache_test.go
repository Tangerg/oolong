package base_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func BenchmarkTranscriptReplaceLastFrame(b *testing.B) {
	const blocks = 1024
	m := transcriptModel(b, base.TranscriptConfig{MaxItems: blocks})
	for i := range blocks - 1 {
		transcriptAdd(b, m, transcriptBody(fmt.Sprintf("Message %d in the retained history", i)))
	}
	labels := [2]string{"Preparing reply", "Updated reply"}
	tail := [2]grid.Drawable{transcriptBody(labels[0]), transcriptBody(labels[1])}
	id := transcriptAdd(b, m, tail[0]).ID()
	root := scenetest.For(b).Mount(m.Element())
	screen := grid.NewScreen(80, 24)
	view := screen.Frame()
	root.Draw(view)
	var i int
	b.ReportAllocs()
	for b.Loop() {
		i = 1 - i
		testcheck.NoError(b, m.Replace(id, tail[i]))
		view = screen.Frame()
		root.Draw(view)
	}
	if got, want := rowText(view, 23), labels[i]; got != want {
		b.Fatalf("last painted row = %q, want %q", got, want)
	}
}

func BenchmarkTranscriptLastCaret(b *testing.B) {
	const rows = 10_000
	m := transcriptModel(b, base.TranscriptConfig{})
	transcriptAdd(b, m, transcriptBody(strings.Repeat("row\n", rows-1)+"row"))
	transcriptCommit(b, transcriptScene(b, m), 80, 24, 1)
	source := m.Layout()
	last, ok := source.Hit(base.Point{Row: rows - 1, Col: 2})
	if !ok {
		b.Fatal("missing last row")
	}
	want := base.Point{Row: rows - 1, Col: 3}
	b.ReportAllocs()
	for b.Loop() {
		if got, found := source.Caret(last.End); !found || got != want {
			b.Fatalf("caret = %v (%v), want %v", got, found, want)
		}
	}
}

func TestTranscriptKeepsTheDisplayedProjectionUntilPreparationArrives(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	history := newCountedTextProjection("history")
	transcriptAdd(t, m, history)
	d := transcriptDocument(t)
	live, err := m.AddDocument(d)
	testcheck.NoError(t, err)
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 20, 3, 1)
	testcheck.NoError(t, d.Accept(d.Snapshot().Prepare(t.Context(), func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
		return transcriptBody("waiting"), nil
	})))
	transcriptCommit(t, root, 20, 3, 2)
	shown := m.Layout()
	if got, ok := shown.BlockText(live.ID()); !ok || got != "waiting" {
		t.Fatalf("initial preparation displayed %q, %t", got, ok)
	}
	testcheck.NoError(t, m.SetMatches(shown, []base.Match{{Row: 1, Spans: []base.Span{{Width: 7}}}}))
	m.SelectMatch(0)
	revision := m.ContentRevision()
	testcheck.NoError(t, d.Append([]byte("ready")))
	testcheck.NoError(t, d.End(nil))
	transcriptCommit(t, root, 20, 3, 3)
	if m.ContentRevision() != revision || !m.Layout().SameProjection(shown) || m.CurrentMatch(m.Layout()) != 0 {
		t.Error("source arrival or EOF invalidated search against the displayed preview")
	}
	transcriptPrepare(t, d)
	transcriptCommit(t, root, 20, 3, 4)
	if got, _ := m.Layout().BlockText(live.ID()); got != "ready" || m.CurrentMatch(m.Layout()) != -1 || m.ContentRevision() == revision {
		t.Error("accepted content did not replace the preview and retire its search")
	}
	if history.projections != 1 || history.measurements != 1 {
		t.Fatalf("unchanged history measured %d times and projected %d times", history.measurements, history.projections)
	}
}

type countedTextProjection struct {
	*text.Block
	measurements, projections int
}

func newCountedTextProjection(source string) *countedTextProjection {
	return &countedTextProjection{Block: text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of(source, grid.Style{})}, Wrap: true})}
}

func (b *countedTextProjection) HeightForWidth(width int) int {
	b.measurements++
	return b.Block.HeightForWidth(width)
}

func (b *countedTextProjection) Rows(width int) []text.Row {
	b.projections++
	return b.Block.Rows(width)
}

func TestTranscriptUnchangedFramesReuseTextProjection(t *testing.T) {
	model := transcriptModel(t, base.TranscriptConfig{})
	body := newCountedTextProjection("alpha beta")
	transcriptAdd(t, model, body)
	root := transcriptScene(t, model)
	for sequence := uint64(1); sequence <= 3; sequence++ {
		transcriptCommit(t, root, 20, 2, sequence)
		if rows := model.Layout().Rows(0, 1); len(rows) != 1 || rows[0].Content.String() != "alpha beta" {
			t.Fatalf("unchanged projection returned %v", rows)
		}
	}
	if body.measurements != 1 || body.projections != 1 {
		t.Fatalf("unchanged content measured %d times and projected %d times", body.measurements, body.projections)
	}
}

func TestTranscriptDocumentChangeReplacesCachedProjection(t *testing.T) {
	model := transcriptModel(t, base.TranscriptConfig{})
	document := transcriptDocument(t)
	if _, err := model.AddDocument(document); err != nil {
		t.Fatalf("model.AddDocument: %v", err)
	}
	root := transcriptScene(t, model)
	transcriptCommit(t, root, 20, 2, 1)
	before := model.ContentRevision()
	testcheck.NoError(t, document.Append([]byte("new text")))
	body := newCountedTextProjection(document.Snapshot().Text())
	prepared := document.Snapshot().Prepare(t.Context(), func(context.Context, string, grid.Drawable) (grid.Drawable, error) { return body, nil })
	testcheck.NoError(t, document.Accept(prepared))
	if model.ContentRevision() == before {
		t.Fatal("accepted document content did not advance its public revision")
	}
	for sequence := uint64(2); sequence <= 3; sequence++ {
		transcriptCommit(t, root, 20, 2, sequence)
		if rows := model.Layout().Rows(0, 1); len(rows) != 1 || rows[0].Content.String() != "new text" {
			t.Fatalf("changed document kept old projection: %v", rows)
		}
	}
	if body.measurements != 1 || body.projections != 1 {
		t.Fatal("settled document projection was not reused")
	}
}

func TestTranscriptAbortedResizeKeepsCommittedProjection(t *testing.T) {
	model := transcriptModel(t, base.TranscriptConfig{})
	body := newCountedTextProjection("abcdefghij")
	transcriptAdd(t, model, body)
	root := transcriptScene(t, model)
	transcriptCommit(t, root, 20, 3, 1)
	before := model.Layout()
	contentRevision := model.ContentRevision()
	candidate, err := root.Prepare(grid.NewSurface(4, 3).View())
	testcheck.NoError(t, err)
	candidate.Abort()
	if model.Layout().Width() != 20 || model.Layout().Height() != 1 {
		t.Fatal("aborted width replaced the committed text projection")
	}
	transcriptCommit(t, root, 20, 3, 2)
	if body.measurements != 2 || body.projections != 2 {
		t.Fatal("aborted candidate displaced the reusable committed projection")
	}
	transcriptCommit(t, root, 4, 3, 3)
	transcriptCommit(t, root, 4, 3, 4)
	if model.ContentRevision() != contentRevision {
		t.Fatal("a layout width advanced the content revision")
	}
	if model.Layout().Width() != 4 || model.Layout().Height() != 3 || body.measurements != 3 || body.projections != 3 {
		t.Fatalf("resize projection: width=%d height=%d measurements=%d projections=%d", model.Layout().Width(), model.Layout().Height(), body.measurements, body.projections)
	}
	if rows := before.Rows(0, 1); len(rows) != 1 || rows[0].Content.String() != "abcdefghij" {
		t.Fatal("new width mutated the earlier immutable projection")
	}
}

func TestTranscriptRetirementRemovesReusableProjection(t *testing.T) {
	publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0), MaxItems: 1})
	testcheck.NoError(t, err)
	if _, err := publisher.TryPublish(transcriptBody("occupied")); err != nil {
		t.Fatalf("publisher.TryPublish: %v", err)
	}
	model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher})
	t.Cleanup(model.Close)
	item := transcriptAdd(t, model, transcriptBody("retained"))
	root := transcriptScene(t, model)
	transcriptCommit(t, root, 20, 2, 1)
	transcriptCommit(t, root, 20, 2, 2)
	before := model.Layout()
	publisher.Commit(publisher.Prepare(), 1)
	publisher.Written(1)
	publisher.FlushNotifications()
	if item.State() != base.ContentRetired {
		t.Fatal("publication did not retire content")
	}
	transcriptCommit(t, root, 20, 2, 3)
	if model.Layout().Block(item.ID()) != nil || model.Layout().Height() != 0 || len(model.Layout().Rows(0, 2)) != 0 {
		t.Fatal("retirement left content in the reusable projection")
	}
	if before.Block(item.ID()) == nil {
		t.Fatal("retirement mutated a caller's immutable snapshot")
	}
}
