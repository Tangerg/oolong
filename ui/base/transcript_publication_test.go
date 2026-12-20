package base_test

import (
	"bytes"
	"context"
	"errors"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type transcriptCaptureBlock func()

func (transcriptCaptureBlock) HeightForWidth(int) int { return 1 }

func (b transcriptCaptureBlock) Draw(view grid.View) {
	view.Text(0, 0, "content", grid.Style{})
	if b != nil {
		b()
	}
}

func TestTranscriptCaptureRejectsEveryOwnedReadingMutation(t *testing.T) {
	for _, attachment := range []string{"detached", "mounted"} {
		for _, operation := range []string{"append", "close", "scroll", "wheel", "selection", "click interval", "sticky", "stage transcript", "stage scroll"} {
			t.Run(attachment+"/"+operation, func(t *testing.T) {
				publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0)})
				testcheck.NoError(t, err)
				model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher})
				t.Cleanup(model.Close)
				if attachment == "mounted" {
					transcriptScene(t, model)
				}
				model.Scroll().ToTop()
				anchor := base.TextPoint{Content: model.FirstBlock(), Revision: 1}
				model.Selection().Begin(anchor)
				model.Sticky().Add(anchor.Content)
				mutate := func() {
					switch operation {
					case "append":
						_, _ = model.Add(transcriptBody("unexpected"))
					case "close":
						model.Close()
					case "scroll":
						model.Scroll().ToBottom()
					case "wheel":
						model.Scroll().HandleWheel(input.Mouse{Action: input.WheelDown})
					case "selection":
						model.Selection().Clear()
					case "click interval":
						model.Selection().SetClickInterval(time.Second)
					case "sticky":
						model.Sticky().SetBlocks(nil)
					case "stage transcript", "stage scroll":
						foreign, err := scene.NewRoot(scene.RootConfig{Element: scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
							if operation == "stage transcript" {
								model.Stage(frame, 10)
							} else {
								model.Scroll().Stage(frame, 10, 1)
							}
						}})})
						if err != nil {
							panic(err)
						}
						defer foreign.Close()
						candidate, err := foreign.Prepare(grid.NewSurface(10, 1).View())
						if err != nil {
							panic(err)
						}
						candidate.Commit(1)
					}
				}
				body := transcriptCaptureBlock(func() {
					if mutate != nil {
						mutate()
					}
				})
				func() {
					defer func() {
						if got, ok := recover().(error); !ok || !errors.Is(got, scene.ErrBusy) {
							t.Errorf("capture mutation panic=%v", got)
						}
					}()
					_, _ = model.Add(body)
				}()
				if model.Len() != 1 || model.Item(anchor.Content).Body() == nil || model.Scroll().FollowingEnd() ||
					!model.Selection().Active() || model.Selection().Anchor() != anchor || model.Sticky().Len() != 1 {
					t.Fatal("capture changed retained content or its reading owners before rejection")
				}
				if items, _ := publisher.Pending(); items != 0 {
					t.Fatal("failed capture transferred publication responsibility")
				}
				mutate = nil
				next := transcriptAdd(t, model, transcriptBody("next"))
				if model.Len() != 0 || next.State() != base.ContentRetired {
					t.Fatal("capture failure prevented a later valid publication")
				}
			})
		}
	}
}

type reflowedCaptureBlock struct {
	measurements int
	onDraw       func()
}

func (b *reflowedCaptureBlock) HeightForWidth(width int) int {
	b.measurements++
	if width < 20 {
		return 4
	}
	return 2
}

func (b *reflowedCaptureBlock) Draw(view grid.View) {
	view.Text(0, 0, "first", grid.Style{})
	if b.onDraw != nil {
		b.onDraw()
	}
}

func TestTranscriptCaptureCannotReplaceItsCommittedReadingProjection(t *testing.T) {
	publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0), MaxItems: 1})
	testcheck.NoError(t, err)
	if _, err := publisher.TryPublish(transcriptBody("occupied")); err != nil {
		t.Fatal(err)
	}
	model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher})
	t.Cleanup(model.Close)
	body := &reflowedCaptureBlock{}
	first := transcriptAdd(t, model, body)
	suffix := transcriptAdd(t, model, transcriptBody("live"))
	root := transcriptScene(t, model)
	transcriptCommit(t, root, 20, 1, 1)
	model.Selection().Begin(base.TextPoint{Content: first.ID(), Revision: 1})
	body.onDraw = func() {
		foreign, err := scene.NewRoot(scene.RootConfig{Element: scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
			projection := model.Stage(frame, 10)
			model.Scroll().Stage(frame, projection.Height(), 1)
		}})})
		if err != nil {
			panic(err)
		}
		defer foreign.Close()
		defer func() {
			got, _ := recover().(error)
			if !errors.Is(got, scene.ErrBusy) {
				t.Errorf("capture replaced its frame projection: panic=%v", got)
			}
		}()
		candidate, err := foreign.Prepare(grid.NewSurface(10, 1).View())
		if err != nil {
			panic(err)
		}
		candidate.Commit(1)
	}
	body.measurements = 0
	publisher.Commit(publisher.Prepare(), 1)
	publisher.Written(1)
	publisher.FlushNotifications()
	if body.measurements != 1 {
		t.Fatal("foreign projection called measurement before refusing its owner")
	}
	if first.State() != base.ContentRetired || suffix.State() != base.ContentRetained || model.Len() != 1 || model.Selection().Active() {
		t.Fatal("refusing foreign geometry prevented accepted-prefix settlement")
	}
	if model.Scroll().Offset() != 0 || model.Layout().Width() != 20 || model.Layout().Height() != 3 {
		t.Fatal("retirement read a geometry owner replaced from capture")
	}
	transcriptCommit(t, root, 20, 1, 2)
	if model.Layout().StartRow() != 2 || model.Layout().Height() != 1 || model.Layout().EndRow() != 3 {
		t.Fatal("later valid frame lost the accepted prefix's coordinate origin")
	}
}

func TestTranscriptRetirementSurvivesCaptureAbnormalExit(t *testing.T) {
	for _, exit := range []string{"panic", "Goexit"} {
		t.Run(exit, func(t *testing.T) {
			publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0), MaxItems: 2})
			testcheck.NoError(t, err)
			for range 2 {
				if _, err := publisher.TryPublish(transcriptBody("occupied")); err != nil {
					t.Fatal(err)
				}
			}
			model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher})
			t.Cleanup(model.Close)
			first := transcriptAdd(t, model, transcriptBody("first\nsecond"))
			fail := false
			second := transcriptAdd(t, model, transcriptCaptureBlock(func() {
				if fail {
					if exit == "Goexit" {
						runtime.Goexit()
					}
					panic("capture interrupted")
				}
			}))
			third := transcriptAdd(t, model, transcriptBody("last"))
			root := transcriptScene(t, model)
			transcriptCommit(t, root, 20, 1, 1)
			span, ok := model.Layout().Hit(base.Point{})
			if !ok {
				t.Fatal("first content has no selectable text")
			}
			model.Selection().Set(model.Layout(), span)
			model.Sticky().Add(first.ID())
			publisher.Commit(publisher.Prepare(), 1)
			publisher.Written(1)
			fail = true
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer func() {
					got := recover()
					if exit == "panic" && got != "capture interrupted" || exit == "Goexit" && got != nil {
						t.Errorf("capture exit=%v", got)
					}
				}()
				publisher.FlushNotifications()
				t.Error("abnormal capture returned")
			}()
			<-done
			if first.State() != base.ContentRetired || admitted(t, first).State != publication.Accepted ||
				second.State() != base.ContentRetained || third.State() != base.ContentRetained || model.Len() != 2 {
				t.Fatal("abnormal capture undid an accepted prefix or retired unaccepted content")
			}
			if model.Item(first.ID()) != nil || first.Body() != nil || model.FirstBlock() != second.ID() ||
				model.Selection().Active() || model.Sticky().Len() != 0 || model.Scroll().Offset() != 1 {
				t.Fatal("accepted prefix did not settle its original reading owners")
			}
			if items, _ := publisher.Pending(); items != 1 {
				t.Fatalf("capture failure published %d items, want the accepted prefix only", items)
			}
			fail = false
			transcriptCommit(t, root, 20, 1, 2)
			if model.Layout().StartRow() != 2 || model.Layout().Height() != 2 || model.Layout().EndRow() != 4 {
				t.Fatal("replacement frame lost the settled prefix origin")
			}
			publisher.Commit(publisher.Prepare(), 2)
			publisher.Written(2)
			publisher.FlushNotifications()
			if admitted(t, first).State != publication.Written || model.Len() != 0 ||
				second.State() != base.ContentRetired || third.State() != base.ContentRetired {
				t.Fatal("safe pre-admission failure could not resume the remaining suffix")
			}
			pending := publisher.Prepare()
			var output bytes.Buffer
			testcheck.NoError(t, grid.NewInline(20, 4).Flush(&output, pending.Contents()...))
			content := bytes.Index(output.Bytes(), []byte("content"))
			last := bytes.Index(output.Bytes(), []byte("last"))
			if pending.Len() != 2 || content < 0 || last <= content || admitted(t, second).ID >= admitted(t, third).ID {
				t.Fatalf("retry duplicated or reordered content: %q", output.Bytes())
			}
		})
	}
}

// Publication settings without a publisher would be stored and never read, so
// the transcript refuses them instead of silently keeping every item interactive.
func TestTranscriptPublicationSettingsRequirePublication(t *testing.T) {
	for _, cfg := range []base.TranscriptConfig{
		{PublishPartial: true},
	} {
		if err := cfg.Validate(); err == nil {
			t.Fatalf("accepted publication settings without publication: %+v", cfg)
		}
		mustPanic(t, func() { base.NewTranscript(cfg) })
	}
}

func TestTranscriptRejectsATypedNilPublisher(t *testing.T) {
	var publisher *publication.Publisher
	cfg := base.TranscriptConfig{Publisher: publisher}
	if err := cfg.Validate(); err == nil {
		t.Fatal("accepted a missing publication dependency")
	}
	mustPanic(t, func() { base.NewTranscript(cfg) })
}

func TestTranscriptPublicationFailureWakesSceneWithoutChangingContent(t *testing.T) {
	publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0), MaxItems: 1})
	testcheck.NoError(t, err)
	if _, err = publisher.TryPublish(transcriptBody("occupied")); err != nil {
		t.Fatal(err)
	}
	model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher})
	t.Cleanup(model.Close)
	item := transcriptAdd(t, model, transcriptBody("waiting"))
	root := transcriptScene(t, model)
	transcriptCommit(t, root, 20, 4, 1)
	span, ok := model.Layout().Hit(base.Point{})
	if !ok {
		t.Fatal("retained content has no selectable text")
	}
	model.Selection().Set(model.Layout(), span)
	changed := root.Changes()
	before := root.Progress().ModelRevision
	cause := errors.New("terminal output failed")
	publisher.Close(cause)
	publisher.FlushNotifications()
	if !errors.Is(item.Err(), cause) {
		t.Fatalf("publication error not retained: %v", item.Err())
	}
	select {
	case <-changed:
	default:
		t.Fatal("publication error changed the retained item without waking the scene")
	}
	if root.Progress().ModelRevision <= before {
		t.Fatal("error notification did not advance the observable scene")
	}
	transcriptCommit(t, root, 20, 4, 2)
	if _, ok := model.Layout().Caret(span.Start); !ok {
		t.Fatal("publication error replaced the retained text revision")
	}
	if selected, err := model.Selection().Text(model.Layout()); err != nil || selected != "w" {
		t.Fatalf("publication error disturbed selection: %q, %v", selected, err)
	}
	changed = root.Changes()
	if publisher.FlushNotifications() {
		t.Fatal("settled publisher manufactured another notification")
	}
	select {
	case <-changed:
		t.Fatal("settled failure kept invalidating the scene")
	default:
	}
	before = root.Progress().ModelRevision
	refusal := item.Err()
	transcriptAdd(t, model, transcriptBody("another retained item"))
	if root.Progress().ModelRevision != before+1 {
		t.Fatal("retrying a settled refusal announced a second error change")
	}
	if !errors.Is(item.Err(), refusal) {
		t.Fatal("retrying publication replaced the unchanged refusal identity")
	}
}

type transcriptRefusalPublisher struct {
	err    error
	notify func()
}

func (p *transcriptRefusalPublisher) TryPublish(grid.Drawable) (publication.Receipt, error) {
	return publication.Receipt{}, p.err
}

func (p *transcriptRefusalPublisher) Subscribe(notify func()) func() {
	p.notify = notify
	return func() { p.notify = nil }
}

type transcriptPublicationError []byte

func (e transcriptPublicationError) Error() string { return string(e) }

func TestTranscriptOnlyPublishesChangedRefusals(t *testing.T) {
	publisher := &transcriptRefusalPublisher{err: publication.ErrCapacity}
	model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher})
	t.Cleanup(model.Close)
	item := transcriptAdd(t, model, transcriptBody("waiting"))
	root := transcriptScene(t, model)
	transcriptCommit(t, root, 20, 4, 1)
	cause := errors.New("publication refused")
	for _, test := range []struct {
		name    string
		err     error
		changed bool
	}{
		{name: "capacity", err: publication.ErrCapacity},
		{name: "first refusal", err: cause, changed: true},
		{name: "same refusal", err: cause},
		{name: "another cause added", err: errors.Join(cause, grid.ErrCaptureLimit), changed: true},
		{name: "another cause removed", err: cause, changed: true},
		{name: "different cause with same message", err: errors.New(cause.Error()), changed: true},
		{name: "noncomparable error", err: transcriptPublicationError("unavailable"), changed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := root.Changes()
			publisher.err = test.err
			publisher.notify()
			select {
			case <-changed:
				if !test.changed {
					t.Fatal("unchanged refusal invalidated the scene")
				}
			default:
				if test.changed {
					t.Fatal("new refusal did not invalidate the scene")
				}
			}
			if test.changed && item.Err().Error() != test.err.Error() {
				t.Fatalf("retained error = %v, want %v", item.Err(), test.err)
			}
		})
	}
}

func TestTranscriptKeepsTerminalFailuresThatIncludeAWaitReason(t *testing.T) {
	for _, reason := range []error{publication.ErrCapacity, publication.ErrLayoutNotReady} {
		publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0)})
		testcheck.NoError(t, err)
		publisher.Close(reason)
		model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher})
		t.Cleanup(model.Close)
		item := transcriptAdd(t, model, transcriptBody("waiting"))
		if !errors.Is(item.Err(), publication.ErrClosed) || !errors.Is(item.Err(), reason) {
			t.Errorf("terminal failure including %v became a wait: %v", reason, item.Err())
		}
	}
}

type transcriptClosedError []byte

func (e transcriptClosedError) Error() string { return string(e) }
func (transcriptClosedError) Unwrap() error   { return publication.ErrClosed }

func TestTranscriptDoesNotRepublishUncomparableClosedRefusal(t *testing.T) {
	for _, tc := range []struct {
		name  string
		close func(*publication.Publisher, error)
	}{
		{name: "admission", close: (*publication.Publisher).CloseAdmission},
		{name: "failure", close: func(p *publication.Publisher, err error) { p.Close(err) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0)})
			testcheck.NoError(t, err)
			tc.close(publisher, transcriptClosedError("output closed"))
			model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher})
			t.Cleanup(model.Close)
			item := transcriptAdd(t, model, transcriptBody("waiting"))
			if !errors.Is(item.Err(), publication.ErrClosed) {
				t.Fatalf("retained refusal lost the closed state: %v", item.Err())
			}
			root := transcriptScene(t, model)
			transcriptCommit(t, root, 20, 4, 1)
			before := root.Progress().ModelRevision
			transcriptAdd(t, model, transcriptBody("another retained item"))
			if got := root.Progress().ModelRevision - before; got != 1 {
				t.Fatalf("adding one item advanced scene revision by %d; unchanged terminal refusal was republished", got)
			}
		})
	}
}

func admitted(t *testing.T, item *base.TranscriptItem) publication.Status {
	t.Helper()
	receipt, ok := item.Receipt()
	if !ok {
		t.Fatal("transcript item was not admitted for publication")
	}
	return receipt.Snapshot()
}

func TestPublicationRefusalBelongsToOnePreparedBody(t *testing.T) {
	publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(30, 4), MaxItemBytes: 1})
	testcheck.NoError(t, err)
	model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher})
	t.Cleanup(model.Close)
	document, err := content.NewStreamDocument(content.StreamConfig{})
	testcheck.NoError(t, err)
	item, err := model.AddDocument(document)
	testcheck.NoError(t, err)
	testcheck.NoError(t, document.Finish("ready"))
	testcheck.NoError(t, document.Accept(document.Snapshot().Prepare(t.Context(), func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
		return transcriptBody("ready"), nil
	})))
	if !errors.Is(item.Err(), grid.ErrCaptureLimit) || !errors.Is(model.PublicationError(), grid.ErrCaptureLimit) {
		t.Fatalf("expected the final body to be refused, got %v", item.Err())
	}
	renderErr := errors.New("renderer failed")
	testcheck.NoError(t, document.Accept(document.Refresh().Failed(renderErr)))
	if !errors.Is(item.Err(), renderErr) || errors.Is(item.Err(), grid.ErrCaptureLimit) || model.PublicationError() != nil {
		t.Fatalf("new result still reports the old capture refusal: %v", item.Err())
	}
}

func TestTranscriptReportsOnlyTheCurrentCaptureRefusal(t *testing.T) {
	// One column wraps the text into forty rows, each with its own row storage;
	// forty columns hold it in one row within the item budget.
	const wrapped = 40
	for _, width := range []int{0, 1} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			canvas := grid.NewSurface(width, 1)
			publisher, err := publication.New(publication.Config{Viewport: canvas, MaxItems: 1, MaxItemBytes: 1 << 10})
			testcheck.NoError(t, err)
			model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher})
			t.Cleanup(model.Close)
			item := transcriptAdd(t, model, transcriptBody(strings.Repeat("x", wrapped)))
			root := transcriptScene(t, model)
			transcriptCommit(t, root, 20, 4, 1)
			if item.Err() == nil {
				t.Fatal("invalid capture did not expose its refusal")
			}
			before := root.Progress().ModelRevision
			model.RetryPublication()
			if root.Progress().ModelRevision != before {
				t.Error("retrying unchanged geometry published the same failure again")
			}
			canvas.Resize(wrapped, 1)
			if _, err := publisher.TryPublish(transcriptBody("a")); err != nil {
				t.Fatal(err)
			}
			model.RetryPublication()
			if item.Err() != nil || model.PublicationError() != nil || model.Len() != 1 {
				t.Fatalf("content waiting for capacity retained the old failure: %v", item.Err())
			}
			before = root.Progress().ModelRevision
			model.RetryPublication()
			if root.Progress().ModelRevision != before {
				t.Error("capacity wait repeatedly invalidated the retained content")
			}
			canvas.Resize(width, 1)
			model.RetryPublication()
			if item.Err() == nil || root.Progress().ModelRevision == before {
				t.Error("the capture refusal returned without notifying the scene")
			}
			canvas.Resize(wrapped, 1)
			publisher.Commit(publisher.Prepare(), 1)
			publisher.Written(1)
			publisher.FlushNotifications()
			if model.Len() != 0 || model.PublicationError() != nil || admitted(t, item).State != publication.Accepted {
				t.Error("capacity recovery did not publish the retained item")
			}
		})
	}
}

// A reply many rows taller than one screen of a wide terminal still reaches
// permanent output under the default budget, and does not hold back what follows.
func TestTranscriptPublishesContentTallerThanTheViewport(t *testing.T) {
	publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(200, 50)})
	testcheck.NoError(t, err)
	model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher})
	t.Cleanup(model.Close)
	tall := transcriptAdd(t, model, transcriptBody(strings.Repeat("a line of a long reply\n", 400)))
	next := transcriptAdd(t, model, transcriptBody("next"))
	if err := tall.Err(); err != nil {
		t.Fatalf("tall content refused: %v", err)
	}
	if admitted(t, tall).ID != 1 || admitted(t, next).ID != 2 || model.Len() != 0 {
		t.Fatal("tall content held back publication")
	}
}
