package base_test

import (
	"context"
	"errors"
	"image"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func transcriptModel(tb testing.TB, cfg base.TranscriptConfig) *base.Transcript {
	tb.Helper()
	m := base.NewTranscript(cfg)
	return m
}

func transcriptBody(source string) grid.Drawable {
	lines := strings.Split(source, "\n")
	styled := make([]text.Line, len(lines))
	for i, line := range lines {
		styled[i] = text.Of(line, grid.Style{})
	}
	return text.NewBlock(text.BlockConfig{Lines: styled, Wrap: true})
}

func transcriptAdd(tb testing.TB, m *base.Transcript, body grid.Drawable) *base.TranscriptItem {
	tb.Helper()
	item, err := m.Add(body)
	testcheck.NoError(tb, err)
	return item
}

func transcriptScene(tb testing.TB, m *base.Transcript) *scene.Root {
	tb.Helper()
	r, err := scene.NewRoot(scene.RootConfig{Element: m.Element()})
	testcheck.NoError(tb, err)
	tb.Cleanup(r.Close)
	return r
}

func transcriptCommit(tb testing.TB, r *scene.Root, width, height int, sequence uint64) *grid.Surface {
	tb.Helper()
	surface := grid.NewSurface(width, height)
	candidate, err := r.Prepare(surface.View())
	testcheck.NoError(tb, err)
	candidate.Commit(sequence)
	r.Wrote(sequence)
	return surface
}

func transcriptDocument(tb testing.TB) *content.StreamDocument {
	tb.Helper()
	d, err := content.NewStreamDocument(content.StreamConfig{})
	testcheck.NoError(tb, err)
	return d
}

func transcriptPrepare(tb testing.TB, d *content.StreamDocument) {
	tb.Helper()
	testcheck.NoError(tb, d.Accept(d.Snapshot().Prepare(context.Background(), func(_ context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
		return transcriptBody(source), nil
	})))
}

func TestTranscriptFrameAbortPreservesGeometryWithoutRollingBackContent(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	first := transcriptAdd(t, m, transcriptBody("one\ntwo"))
	r := transcriptScene(t, m)
	transcriptCommit(t, r, 20, 4, 1)
	if m.Layout().Height() != 2 {
		t.Fatal(m.Layout().Height())
	}
	second := transcriptAdd(t, m, transcriptBody("three\nfour"))
	candidate, err := r.Prepare(grid.NewSurface(8, 4).View())
	testcheck.NoError(t, err)
	if m.Layout().Height() != 2 || m.Layout().Width() != 20 {
		t.Fatal("candidate advanced geometry")
	}
	candidate.Abort()
	if m.Len() != 2 || m.Item(second.ID()).Body() == nil {
		t.Fatal("abort rolled back model facts")
	}
	if m.Layout().Height() != 2 || m.Layout().Width() != 20 {
		t.Fatal("abort changed committed geometry")
	}
	transcriptCommit(t, r, 8, 4, 2)
	if m.Layout().Height() != 4 || m.Layout().Width() != 8 {
		t.Fatal("complete frame did not settle geometry")
	}
	if top, rows, ok := m.Layout().Extent(first.ID()); !ok || top != 0 || rows != 2 {
		t.Fatalf("extent=%d,%d,%v", top, rows, ok)
	}
}

func TestTranscriptOwnsOneCoordinateProjectionAcrossRowsAndDrawing(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{MaxItems: 200})
	for i := range 100 {
		transcriptAdd(t, m, transcriptBody(strings.Repeat("x\n", i%4)+"last"))
	}
	r := transcriptScene(t, m)
	transcriptCommit(t, r, 20, 10, 1)
	projection := m.Layout()
	for row := projection.StartRow(); row < projection.EndRow(); row++ {
		id, offset, ok := projection.At(row)
		if !ok {
			t.Fatalf("missing row %d", row)
		}
		top, height, exists := projection.Extent(id)
		if !exists || offset != row-top || offset >= height {
			t.Fatal("coordinates have competing owners")
		}
		canvas := grid.NewSurface(20, 1)
		projection.Draw(canvas.View(), row)
		meaningful := projection.Rows(row, 1)
		if len(meaningful) != 1 {
			t.Fatal("row projection lost physical count")
		}
		var got strings.Builder
		for x := range 20 {
			cell, _ := canvas.CellAt(x, 0)
			got.WriteString(cell.Content())
		}
		if strings.TrimRight(got.String(), " ") != meaningful[0].Content.String() {
			t.Fatalf("draw and copy differ at %d", row)
		}
	}
}

func TestTranscriptAutomaticallySubscribesFinalizesAndRetiresAfterAdmission(t *testing.T) {
	p, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0), MaxItems: 1})
	testcheck.NoError(t, err)
	m := transcriptModel(t, base.TranscriptConfig{Publisher: p})
	d := transcriptDocument(t)
	item, err := m.AddDocument(d)
	testcheck.NoError(t, err)
	testcheck.NoError(t, d.Append([]byte("answer")))
	transcriptPrepare(t, d)
	if m.Len() != 1 || item.State() != base.ContentLive {
		t.Fatal("provisional document retired")
	}
	testcheck.NoError(t, d.End(nil))
	if m.Len() != 1 {
		t.Fatal("EOF without final parse retired content")
	}
	transcriptPrepare(t, d)
	if m.Len() != 0 || item.State() != base.ContentRetired || admitted(t, item).State != publication.Accepted {
		t.Fatal("accepted final content did not retire")
	}
	next := transcriptAdd(t, m, transcriptBody("next"))
	if m.Len() != 1 || next.State() == base.ContentRetired {
		t.Fatal("full publisher lost caller content")
	}
	p.Commit(p.Prepare(), 1)
	p.Written(1)
	if m.Len() != 1 {
		t.Fatal("writer settlement called subscriber in the commit phase")
	}
	p.FlushNotifications()
	if m.Len() != 0 || next.State() != base.ContentRetired {
		t.Fatal("capacity notification did not resume composition")
	}
	m.Close()
}

func TestTranscriptRetainsPartialUntilPolicyExplicitlyPermitsIt(t *testing.T) {
	for _, publishPartial := range []bool{false, true} {
		p, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0)})
		testcheck.NoError(t, err)
		m := transcriptModel(t, base.TranscriptConfig{Publisher: p, PublishPartial: publishPartial})
		d := transcriptDocument(t)
		item, err := m.AddDocument(d)
		testcheck.NoError(t, err)
		testcheck.NoError(t, d.Append([]byte("useful partial")))
		cause := errors.New("source failed")
		testcheck.NoError(t, d.End(cause))
		transcriptPrepare(t, d)
		if (item.State() == base.ContentRetired) != publishPartial || !errors.Is(item.Err(), cause) {
			t.Fatalf("partial state=%v error=%v", item.State(), item.Err())
		}
		m.Close()
	}
}

type transcriptHuge struct{ rows int }

func (b transcriptHuge) HeightForWidth(int) int { return b.rows }
func (transcriptHuge) Draw(grid.View)           {}

func TestTranscriptRejectsMutationBeforeChangingStateDuringPaint(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	m.Element().SetPaint(func(scene.Frame) { _, _ = m.Add(transcriptBody("illegal")) })
	r := transcriptScene(t, m)
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("mutation during paint was allowed")
			}
		}()
		_, _ = r.Prepare(grid.NewSurface(10, 1).View())
	}()
	if m.Len() != 0 {
		t.Fatal("purity rejection happened after mutation")
	}
}

func TestLogicalSelectionSurvivesWrappingAndCopiesSafeText(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, m, transcriptBody("alpha 中👩‍💻 bravo charlie"))
	r := transcriptScene(t, m)
	transcriptCommit(t, r, 40, 4, 1)
	before := m.Layout()
	selection := m.Selection()
	if !selection.SelectWord(before, base.Point{Row: 0, Col: 14}) {
		t.Fatal("word not found")
	}
	want, err := selection.Text(before)
	testcheck.NoError(t, err)
	transcriptCommit(t, r, 8, 8, 2)
	got, err := selection.Text(m.Layout())
	if err != nil || got != want {
		t.Fatalf("after resize text=%q err=%v, want %q", got, err, want)
	}
	rects, err := selection.RectsIn(m.Layout(), 0, 8)
	if err != nil || len(rects) == 0 {
		t.Fatal("logical range lost its visual projection")
	}
	for _, rect := range rects {
		if rect.Min.X < 0 || rect.Max.X > 8 {
			t.Fatalf("unclipped range=%v", rect)
		}
	}
}

func TestLogicalSelectionDirectionAndRevisionBelongToOneOwner(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	d := transcriptDocument(t)
	_, err := m.AddDocument(d)
	testcheck.NoError(t, err)
	testcheck.NoError(t, d.Append([]byte("one two three")))
	transcriptPrepare(t, d)
	r := transcriptScene(t, m)
	transcriptCommit(t, r, 30, 1, 1)
	a, ok := m.Layout().Hit(base.Point{Row: 0, Col: 8})
	if !ok {
		t.Fatal("hit")
	}
	b, ok := m.Layout().Hit(base.Point{Row: 0, Col: 4})
	if !ok {
		t.Fatal("hit")
	}
	selection := m.Selection()
	selection.Begin(a.End)
	selection.Extend(m.Layout(), b.Start)
	first, last := selection.Range()
	if !reflect.DeepEqual(selection.Anchor(), a.End) || first.Position.Byte != 4 || last.Position.Byte != 9 {
		t.Fatal("range sorting moved anchor")
	}
	testcheck.NoError(t, d.Append([]byte(" changed")))
	transcriptPrepare(t, d)
	if selection.Active() {
		t.Fatal("semantic replacement retained old anchors")
	}
}

func TestTranscriptPointerUsesArrivalFrameLocalProjection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := transcriptModel(t, base.TranscriptConfig{})
		transcriptAdd(t, m, transcriptBody("first\nsecond\nthird\nfourth"))
		m.Scroll().ToTop()
		r := transcriptScene(t, m)
		transcriptCommit(t, r, 20, 2, 1)
		captured := r.CapturePresentedInput(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: image.Pt(0, 0), At: time.Now()}, 1)
		m.Scroll().By(1)
		candidate, err := r.Prepare(grid.NewSurface(20, 2).View())
		testcheck.NoError(t, err)
		candidate.Commit(2)
		if !r.HandleInput(captured) {
			t.Fatal("old written click was refused")
		}
		got, err := m.Selection().Text(m.Layout())
		if err != nil || got != "f" {
			t.Fatalf("old click selected %q: %v", got, err)
		}
		r.Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonRight})
		if !m.Selection().Dragging() {
			t.Fatal("foreign release ended the gesture")
		}
		r.Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonLeft, Pos: image.Pt(999, 999), At: time.Now()})
		if m.Selection().Dragging() {
			t.Fatal("capture did not settle outside viewport")
		}
	})
}

func TestTranscriptSelectionUsesItsConfiguredClickInterval(t *testing.T) {
	for _, test := range []struct {
		name     string
		interval time.Duration
		want     string
	}{
		{name: "default", want: "alpha"},
		{name: "short", interval: 10 * time.Millisecond, want: ""},
		{name: "negative uses default", interval: -time.Second, want: "alpha"},
	} {
		t.Run(test.name, func(t *testing.T) {
			model := transcriptModel(t, base.TranscriptConfig{})
			transcriptAdd(t, model, transcriptBody("alpha beta"))
			root, err := scene.NewRoot(scene.RootConfig{Element: model.Element()})
			testcheck.NoError(t, err)
			t.Cleanup(root.Close)
			transcriptCommit(t, root, 20, 1, 1)
			model.Selection().SetClickInterval(test.interval)
			started := time.Now()
			for _, elapsed := range []time.Duration{0, 50 * time.Millisecond} {
				press := input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: image.Pt(1, 0), At: started.Add(elapsed)}
				if !root.Handle(press) {
					t.Fatal("presented text refused the click")
				}
				press.Action = input.MouseUp
				press.At = press.At.Add(time.Millisecond)
				root.Handle(press)
			}
			got, err := model.Selection().Text(model.Layout())
			if err != nil || got != test.want {
				t.Fatalf("selected %q, want %q: %v", got, test.want, err)
			}
		})
	}
}

func TestTranscriptSearchIteratorOwnsItsVisibleSnapshot(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	matches := make([]base.Match, 10000)
	for i := range matches {
		matches[i] = base.Match{Row: i, Spans: []base.Span{{Width: 1}}}
	}
	// An earlier match ending at the same row as the next one is
	// visible even when its first row is outside the window.
	matches[8999].Spans = append(matches[8999].Spans, base.Span{Col: 1, Width: 1})
	transcriptAdd(t, m, &plain{lines: len(matches)})
	transcriptCommit(t, transcriptScene(t, m), 20, 1, 1)
	testcheck.NoError(t, m.SetMatches(m.Layout(), matches))
	source := m.Layout()
	visible := m.MatchesIn(source, 9000, 9010)
	testcheck.NoError(t, m.SetMatches(source, nil))
	index := 8999
	for id, rect := range visible {
		want := image.Rect(0, index, 1, index+1)
		if index == 8999 {
			want = image.Rect(1, 9000, 2, 9001)
		}
		if id != index || rect != want {
			t.Fatalf("match %d = %v at row %d", id, rect, index)
		}
		index++
	}
	if index != 9010 {
		t.Fatalf("visible matches stopped at %d", index)
	}
	for range visible {
		break
	}
	for range m.MatchesIn(source, 9000, 9010) {
		t.Fatal("cleared results still visible")
	}
}

func TestTranscriptRowsPreserveSlotsForNontextContent(t *testing.T) {
	model := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, model, transcriptBody("before"))
	transcriptAdd(t, model, &plain{lines: 2})
	transcriptAdd(t, model, transcriptBody("after"))
	root := transcriptScene(t, model)
	surface := transcriptCommit(t, root, 20, 4, 1)
	if got, want := rowTexts(model.Layout().Rows(0, 4)), []string{"before", "", "", "after"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("text projection=%q want=%q", got, want)
	}
	window := model.Layout().Rows(1, 3)
	window[2].Content[0].Text = "edited"
	if got := rowTexts(model.Layout().Rows(1, 3)); !reflect.DeepEqual(got, []string{"", "", "after"}) {
		t.Fatalf("changing the returned window altered the committed rows: %q", got)
	}
	if rowText(surface.View(), 3) != "after" {
		t.Fatal("nontext content changed following row coordinates")
	}
}

func TestTranscriptKeepsRecentCompletedContentAndResumesOlderPrefix(t *testing.T) {
	publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0), MaxItems: 1})
	testcheck.NoError(t, err)
	model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher, KeepCompleted: 2, MaxItems: 5})
	t.Cleanup(model.Close)
	first := transcriptAdd(t, model, transcriptBody("first"))
	second := transcriptAdd(t, model, transcriptBody("second"))
	if model.Len() != 2 || first.State() != base.ContentRetained || second.State() != base.ContentRetained {
		t.Fatal("recent completed content left the interactive surface")
	}
	third := transcriptAdd(t, model, transcriptBody("third"))
	if model.Len() != 2 || first.State() != base.ContentRetired || second.State() != base.ContentRetained {
		t.Fatal("only the oldest completed item should transfer")
	}
	fourth := transcriptAdd(t, model, transcriptBody("fourth"))
	if model.Len() != 3 || second.State() != base.ContentRetained || fourth.State() != base.ContentRetained {
		t.Fatal("publication backpressure discarded the remaining prefix")
	}
	publisher.Commit(publisher.Prepare(), 1)
	publisher.Written(1)
	publisher.FlushNotifications()
	if model.Len() != 2 || second.State() != base.ContentRetired || third.State() != base.ContentRetained || fourth.State() != base.ContentRetained {
		t.Fatal("capacity notification did not restore the recent-item bound")
	}
}

func TestTranscriptRecentRetentionNeverPublishesPastAnIncompletePrefix(t *testing.T) {
	publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0)})
	testcheck.NoError(t, err)
	model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher, KeepCompleted: 1})
	t.Cleanup(model.Close)
	document := transcriptDocument(t)
	first, err := model.AddDocument(document)
	testcheck.NoError(t, err)
	second := transcriptAdd(t, model, transcriptBody("second"))
	third := transcriptAdd(t, model, transcriptBody("third"))
	if items, _ := publisher.Pending(); items != 0 {
		t.Fatal("complete suffix overtook an incomplete source")
	}
	testcheck.NoError(t, document.Append([]byte("first")))
	testcheck.NoError(t, document.End(nil))
	transcriptPrepare(t, document)
	if model.Len() != 1 || first.State() != base.ContentRetired || second.State() != base.ContentRetired || third.State() != base.ContentRetained {
		t.Fatal("final preparation did not retire the eligible leading run")
	}
}

func TestTranscriptRecentRetentionLeavesRoomForNewSources(t *testing.T) {
	publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0)})
	testcheck.NoError(t, err)
	for _, cfg := range []base.TranscriptConfig{
		{KeepCompleted: -1},
		{Publisher: publisher, MaxItems: 2, KeepCompleted: 2},
		{Publisher: publisher, KeepCompleted: 64},
	} {
		if err := cfg.Validate(); err == nil {
			t.Fatalf("accepted impossible retention policy: %+v", cfg)
		}
		mustPanic(t, func() { base.NewTranscript(cfg) })
	}
}

func TestTranscriptClosedWhileMountedRevokesRouting(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{Key: "history"})
	transcriptAdd(t, m, transcriptBody("hello"))
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 10, 2, 1)
	m.Close()
	observed, err := root.Observe(scene.Query{RootKey: "history"})
	if err != nil || len(observed.Nodes) != 1 || !observed.Nodes[0].State.Has(scene.StateDisabled) {
		t.Errorf("closed transcript not disabled: %v, %v", observed, err)
	}
	root.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft})
}

func TestVisibleIdentityWindowBelongsToAdmittedLayout(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, m, transcriptBody("first"))
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 10, 1, 1)
	first, last := m.Layout().Visible(20, 1)
	transcriptAdd(t, m, transcriptBody("unpainted"))
	if a, b := m.Layout().Visible(20, 1); a != first || b != last {
		t.Fatalf("unpainted model changed empty frame span from [%d,%d) to [%d,%d)", first, last, a, b)
	}
}

func TestBaseTranscriptPaintsThePinnedRowItHitTests(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	header := transcriptAdd(t, m, transcriptBody("title"))
	transcriptAdd(t, m, transcriptBody("first\nsecond\nthird\nfourth"))
	m.Sticky().Add(header.ID())
	root := transcriptScene(t, m)
	surface := transcriptCommit(t, root, 10, 3, 1)
	cell, _ := surface.View().CellAt(0, 0)
	if cell.Content() != "t" {
		t.Fatalf("pinned header text missing: %+v", cell)
	}
}

type interruptingPublisher struct{ *publication.Publisher }

func (interruptingPublisher) Subscribe(func()) func() {
	return func() { panic("unsubscribe interrupted") }
}

func TestTranscriptCloseRetiresContentEvenWhenUnsubscribePanics(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{Publisher: interruptingPublisher{}})
	doc := transcriptDocument(t)
	item, err := m.AddDocument(doc)
	testcheck.NoError(t, err)
	func() {
		defer func() {
			if got := recover(); got != "unsubscribe interrupted" {
				t.Fatalf("unexpected interruption %v", got)
			}
		}()
		m.Close()
	}()
	if m.Len() != 0 || item.State() != base.ContentRetired {
		t.Fatal("teardown retained the document after Close")
	}
	testcheck.NoError(t, doc.Append([]byte("after close")))
}

func TestTranscriptRejectsTypedNilBeforeAllocatingAnItem(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	var block *text.Block
	if item, err := m.Add(block); err == nil || item != nil || m.Len() != 0 {
		t.Fatalf("typed nil admitted: item=%v error=%v len=%d", item, err, m.Len())
	}
}

func TestTranscriptSkipsBlocksOutsideTheVisibleClip(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	var draws []int
	for i := range 12 {
		transcriptAdd(t, m, transcriptCaptureBlock(func() { draws = append(draws, i) }))
	}
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 5, 2, 1)
	draws = nil
	view := grid.NewSurface(5, 2).View().Sub(grid.Area(0, -6, 5, 12))
	m.Layout().Draw(view, 0)
	if !reflect.DeepEqual(draws, []int{6, 7}) {
		t.Fatalf("clipped draw visited blocks %v", draws)
	}
}

// mustPanic asserts that construction refuses a configuration Validate refuses.
func mustPanic(t *testing.T, construct func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("construction accepted a configuration Validate refuses")
		}
	}()
	construct()
}

func TestALayoutCopiesAsASelectionOverAllOfItWould(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{Key: "history"})
	transcriptAdd(t, m, transcriptBody("first line"))
	transcriptAdd(t, m, transcriptBody("second line"))
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 20, 4, 1)
	layout := m.Layout()
	start, startOK := layout.Hit(base.Point{})
	end, endOK := layout.Hit(base.Point{Row: 1, Col: len("second line") - 1})
	if !startOK || !endOK {
		t.Fatal("fixture text is not hit-testable")
	}
	m.Selection().Set(m.Layout(), base.TextRange{Start: start.Start, End: end.End})
	selected, err := m.Selection().Text(layout)
	testcheck.NoError(t, err)
	if got := layout.Text(); got != selected || got != "first line\nsecond line" {
		t.Fatalf("layout text %q, selection over everything %q", got, selected)
	}
}

func TestResizeTranscriptBudgetPreservesRetainedReferences(t *testing.T) {
	transcript := base.NewTranscript(base.TranscriptConfig{MaxItems: 1})
	defer transcript.Close()
	body := text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of("retained", grid.Style{})}})
	first, err := transcript.Add(body)
	testcheck.NoError(t, err)
	if err = transcript.SetMaxItems(2); err != nil {
		t.Fatal(err)
	}
	second, err := transcript.Add(body)
	testcheck.NoError(t, err)
	if err = transcript.SetMaxItems(1); !errors.Is(err, base.ErrTranscriptCapacity) {
		t.Fatalf("shrink over live references: %v", err)
	}
	if _, err = transcript.Add(body); !errors.Is(err, base.ErrTranscriptCapacity) {
		t.Fatalf("wrong admission after refused shrink: %v", err)
	}
	if first.ID() != transcript.FirstBlock() || transcript.DiscardBefore(second.ID()) != 1 {
		t.Fatal("budget change replaced the reading window")
	}
	if err = transcript.SetMaxItems(1); err != nil {
		t.Fatal(err)
	}
	if _, err = transcript.Add(body); !errors.Is(err, base.ErrTranscriptCapacity) {
		t.Fatalf("new limit not enforced: %v", err)
	}
}

func TestTranscriptDefersRestorationUntilAdmission(t *testing.T) {
	old := transcriptModel(t, base.TranscriptConfig{})
	source := transcriptBody("zero\none\ntwo\nthree\nfour")
	transcriptAdd(t, old, source)
	root := transcriptScene(t, old)
	old.Scroll().ToTop()
	transcriptCommit(t, root, 12, 2, 1)
	old.Scroll().HalfPages(1)
	a, ok := old.ReadingAnchor()
	if !ok || a.Point.Position.Line != 1 {
		t.Fatalf("anchor=%+v", a)
	}
	next := transcriptModel(t, base.TranscriptConfig{})
	head := transcriptAdd(t, next, transcriptBody("a\nb"))
	target := transcriptAdd(t, next, source).ID()
	newRoot := transcriptScene(t, next)
	if !next.RestoreReading(a, target) {
		t.Fatal("valid target refused")
	}
	candidate, err := newRoot.Prepare(grid.NewSurface(12, 2).View())
	testcheck.NoError(t, err)
	candidate.Abort()
	// Another log update can replace the transcript before this one is drawn.
	var search base.TranscriptSearch
	state := search.Capture(next)
	latest := transcriptModel(t, base.TranscriptConfig{})
	dest := transcriptAdd(t, latest, source).ID()
	if !search.Restore(latest, state, map[base.BlockID]base.BlockID{target: dest}) {
		t.Fatal("second replacement lost the unpresented reading anchor")
	}
	frame := transcriptCommit(t, transcriptScene(t, latest), 10, 2, 1)
	if got := rowText(frame.View(), 0); got != "one" {
		t.Fatalf("second replacement started at %q, want one", got)
	}
	transcriptCommit(t, newRoot, 10, 3, 1)
	first, last := next.Visible()
	if first != target || last != target || next.Scroll().Offset() != 3 {
		t.Fatalf("window=%d..%d offset=%d", first, last, next.Scroll().Offset())
	}
	next.RestoreReading(a, head.ID())
	next.Scroll().ToBottom()
	transcriptCommit(t, newRoot, 10, 3, 2)
	if !next.Scroll().FollowingEnd() || next.Scroll().Offset() != 4 {
		t.Fatal("restore overrode manual scroll")
	}
}

func TestLocalRetentionWaitsForPendingPrefix(t *testing.T) {
	var released []base.BlockID
	m := transcriptModel(t, base.TranscriptConfig{KeepCompleted: 1, MaxItems: 3, Retired: func(id base.BlockID) { released = append(released, id) }})
	head, err := m.AddPending(transcriptBody("pending"))
	testcheck.NoError(t, err)
	second := transcriptAdd(t, m, transcriptBody("second"))
	last := transcriptAdd(t, m, transcriptBody("last"))
	before := m.BlockIDs()
	if _, err := m.Add(transcriptBody("more")); !errors.Is(err, base.ErrTranscriptCapacity) {
		t.Fatalf("capacity: %v", err)
	}
	if len(released) != 0 || m.Complete(second.ID()) {
		t.Fatal("retired a blocked prefix")
	}
	testcheck.NoError(t, m.Replace(head.ID(), transcriptBody("done")))
	if !m.Complete(head.ID()) || m.Complete(head.ID()) || m.FirstBlock() != last.ID() || len(released) != 2 {
		t.Fatalf("settled %v retained %v", released, m.BlockIDs())
	}
	m.Close()
	m.Close()
	if !reflect.DeepEqual(before, released) || len(before) != 3 {
		t.Fatalf("retired %v, want %v", released, before)
	}
}
