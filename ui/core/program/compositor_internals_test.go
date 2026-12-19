package program

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type admissionWriter struct {
	mu        sync.Mutex
	refuse    bool
	frames    [][]byte
	changes   chan struct{}
	writtenAt time.Time
}

func (w *admissionWriter) Queue(frame []byte) (uint64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.refuse {
		return 0, term.ErrQueueFull
	}
	w.frames = append(w.frames, frame)
	w.writtenAt = time.Now()
	return uint64(len(w.frames)), nil
}
func (w *admissionWriter) Changes() <-chan struct{} { return w.changes }
func (w *admissionWriter) Written() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return uint64(len(w.frames))
}

func (w *admissionWriter) WrittenAt(at time.Time) (uint64, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return uint64(len(w.frames)), !w.writtenAt.IsZero() && at.After(w.writtenAt) && !at.After(time.Now())
}
func (*admissionWriter) Err() error                { return nil }
func (*admissionWriter) Drain(time.Duration) error { return nil }

type permanentLine string

func (permanentLine) HeightForWidth(int) int   { return 1 }
func (line permanentLine) Draw(view grid.View) { view.Text(0, 0, string(line), grid.Style{}) }

func TestRefusedFrameAdvancesNoneOfTheComposedOwners(t *testing.T) {
	for _, test := range []struct {
		name   string
		width  int
		refuse bool
		cause  error
	}{
		{name: "writer capacity", width: 30, refuse: true, cause: term.ErrQueueFull},
		{name: "unrepresentable atom", width: 1, cause: errors.ErrUnsupported},
	} {
		t.Run(test.name, func(t *testing.T) {
			inline := grid.NewInline(30, 5)
			publisher, err := publication.New(publication.Config{Viewport: inline})
			testcheck.NoError(t, err)
			receipt, err := publisher.TryPublish(permanentLine("permanent界"))
			testcheck.NoError(t, err)
			inline.Resize(test.width, 5)
			root, err := scene.NewRoot(scene.RootConfig{Element: scene.NewElement(scene.ElementConfig{
				Paint: func(frame scene.Frame) { frame.Text(0, 0, "live", grid.Style{}) },
			})})
			testcheck.NoError(t, err)
			writer := &admissionWriter{refuse: test.refuse, changes: make(chan struct{})}
			p := &program{root: root, inline: &inlineBlock{Inline: inline, publisher: publisher}, writer: writer, tasks: newTaskQueue(0, 0)}
			t.Cleanup(p.stopFixture)
			if _, err := p.compose(false); !errors.Is(err, test.cause) {
				t.Fatalf("admission = %v", err)
			}
			if root.Progress().LayoutRevision != 0 || receipt.Snapshot().Sequence != 0 || len(writer.frames) != 0 {
				t.Fatal("refused bytes advanced a scene, publication receipt or writer")
			}
			if items, _ := publisher.Pending(); items != 1 {
				t.Fatalf("pending=%d after refusal", items)
			}
			writer.refuse = false
			inline.Resize(30, 5)
			if _, err := p.compose(false); err != nil {
				t.Fatal(err)
			}
			if root.Progress().WrittenSequence != 1 || receipt.Snapshot().State != publication.Written {
				t.Fatalf("committed progress=%+v receipt=%+v", root.Progress(), receipt.Snapshot())
			}
			if len(writer.frames) != 1 || strings.Count(string(writer.frames[0]), "permanent界") != 1 {
				t.Fatalf("publication bytes=%q", writer.frames)
			}
			if _, err := p.compose(false); err != nil {
				t.Fatal(err)
			}
			if len(writer.frames) != 1 {
				t.Fatal("the accepted contribution was replayed")
			}
		})
	}
}

// A single slot is released only by Drain, so cleanup cannot depend on the
// scheduler making the final frame leave an asynchronous writer quickly enough.
type drainingWriter struct {
	mu       sync.Mutex
	queued   uint64
	written  uint64
	pending  []byte
	frames   [][]byte
	drainErr error
	changes  chan struct{}
}

func (w *drainingWriter) Queue(frame []byte) (uint64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.pending != nil {
		return 0, term.ErrQueueFull
	}
	w.queued++
	w.pending = frame
	return w.queued, nil
}

func (w *drainingWriter) Changes() <-chan struct{}         { return w.changes }
func (*drainingWriter) Err() error                         { return nil }
func (*drainingWriter) WrittenAt(time.Time) (uint64, bool) { return 0, false }

func (w *drainingWriter) Written() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.written
}

func (w *drainingWriter) Drain(time.Duration) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.drainErr != nil {
		return w.drainErr
	}
	if w.pending != nil {
		w.frames = append(w.frames, w.pending)
		w.pending = nil
		w.written = w.queued
		select {
		case w.changes <- struct{}{}:
		default:
		}
	}
	return nil
}

func TestInlineShutdownDrainsItsLastFrameBeforeCleanup(t *testing.T) {
	inline := grid.NewInline(30, 5)
	publisher, err := publication.New(publication.Config{Viewport: inline})
	testcheck.NoError(t, err)
	receipt, err := publisher.TryPublish(permanentLine("permanent"))
	testcheck.NoError(t, err)
	root, err := scene.NewRoot(scene.RootConfig{Element: scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) { frame.Text(0, 0, "live", grid.Style{}) },
	})})
	testcheck.NoError(t, err)
	writer := &drainingWriter{changes: make(chan struct{}, 1)}
	p := &program{root: root, inline: &inlineBlock{Inline: inline, publisher: publisher}, writer: writer, tasks: newTaskQueue(0, 0)}
	t.Cleanup(p.stopFixture)
	testcheck.NoError(t, p.finish(nil))
	if len(writer.frames) != 2 || !strings.Contains(string(writer.frames[0]), "permanent") ||
		!strings.Contains(string(writer.frames[0]), "live") || !strings.HasSuffix(string(writer.frames[1]), "\x1b[?25h") {
		t.Fatalf("shutdown frames=%q", writer.frames)
	}
	if snapshot := receipt.Snapshot(); snapshot.State != publication.Written || snapshot.Sequence != 1 {
		t.Fatalf("shutdown receipt=%+v", snapshot)
	}
	if items, _ := publisher.Pending(); items != 0 {
		t.Fatalf("shutdown left %d accepted contributions pending", items)
	}
}

func TestInlineCleanupPreservesADrainFailure(t *testing.T) {
	writer := &drainingWriter{drainErr: term.ErrDrainTimeout, changes: make(chan struct{}, 1)}
	if _, err := writer.Queue([]byte("accepted")); err != nil {
		t.Fatal(err)
	}
	inline := grid.NewInline(30, 5)
	publisher, err := publication.New(publication.Config{Viewport: inline})
	testcheck.NoError(t, err)
	p := &program{inline: &inlineBlock{Inline: inline, publisher: publisher}, writer: writer}
	if err := p.finishBlock(); !errors.Is(err, ErrFrameTimeout) || !errors.Is(err, term.ErrDrainTimeout) {
		t.Fatalf("cleanup over pending output=%v", err)
	}
	if writer.queued != 1 || string(writer.pending) != "accepted" {
		t.Fatal("failed drain changed the accepted output")
	}
	writer.drainErr = nil
	testcheck.NoError(t, p.finishBlock())
	if writer.queued != 2 || len(writer.pending) == 0 {
		t.Fatal("refused cleanup consumed its retry")
	}
}

func TestTimedOutDrainSettlesTheConfirmedPrefix(t *testing.T) {
	root, err := scene.NewRoot(scene.RootConfig{Element: scene.NewElement(scene.ElementConfig{})})
	testcheck.NoError(t, err)
	inline := grid.NewInline(20, 2)
	publisher, err := publication.New(publication.Config{Viewport: inline})
	testcheck.NoError(t, err)
	writer := &drainingWriter{queued: 2, written: 1, pending: []byte("second"), drainErr: term.ErrDrainTimeout, changes: make(chan struct{}, 1)}
	p := &program{root: root, inline: &inlineBlock{Inline: inline, publisher: publisher}, writer: writer}
	t.Cleanup(p.stopFixture)

	var receipts []publication.Receipt
	for _, sequence := range []uint64{1, 2} {
		receipt, err := publisher.TryPublish(permanentLine("line"))
		testcheck.NoError(t, err)
		publisher.Commit(publisher.Prepare(), sequence)
		receipts = append(receipts, receipt)
		candidate, err := root.Prepare(p.inline.Frame())
		testcheck.NoError(t, err)
		candidate.Commit(sequence)
	}

	if err := p.drainWriter(); !errors.Is(err, ErrFrameTimeout) || !errors.Is(err, term.ErrDrainTimeout) {
		t.Fatalf("drain = %v, want timeout", err)
	}
	if progress := root.Progress(); progress.WrittenSequence != 1 || progress.WrittenFrame != 1 {
		t.Errorf("written prefix after timeout = %+v, want sequence and frame 1", progress)
	}
	if first, second := receipts[0].Snapshot(), receipts[1].Snapshot(); first.State != publication.Written || second.State != publication.Accepted {
		t.Errorf("receipts after timeout = %+v, %+v, want written and accepted", first, second)
	}
	writer.drainErr = nil
	testcheck.NoError(t, p.drainWriter())
	if progress, second := root.Progress(), receipts[1].Snapshot(); progress.WrittenSequence != 2 || second.State != publication.Written {
		t.Errorf("after draining the suffix, progress = %+v, receipt = %+v", progress, second)
	}
}

func TestOrderedRepaintCannotReportUnadmittedOutput(t *testing.T) {
	root, err := scene.NewRoot(scene.RootConfig{Element: scene.NewElement(scene.ElementConfig{Paint: func(f scene.Frame) { f.Text(0, 0, "repaint", grid.Style{}) }})})
	testcheck.NoError(t, err)
	t.Cleanup(root.Close)
	writer := &admissionWriter{refuse: true, changes: make(chan struct{}, 1)}
	p := &program{root: root, screen: grid.NewScreen(10, 1), writer: writer}
	var replied bool
	err = p.answerRepaint(&repaintRequest{reply: func(_, _ int, result error) {
		replied = true
		if !errors.Is(result, term.ErrQueueFull) {
			t.Errorf("repaint receipt=%v", result)
		}
	}})
	if !replied || !errors.Is(err, term.ErrQueueFull) || root.Progress().LayoutRevision != 0 {
		t.Fatalf("unadmitted repaint: replied=%v err=%v layout=%d", replied, err, root.Progress().LayoutRevision)
	}
}

func TestClaimedRepaintAnswersWhenPaintDoesNotReturn(t *testing.T) {
	for _, exit := range []string{"panic", "Goexit"} {
		t.Run(exit, func(t *testing.T) {
			root, err := scene.NewRoot(scene.RootConfig{Element: scene.NewElement(scene.ElementConfig{Paint: func(scene.Frame) {
				if exit == "Goexit" {
					runtime.Goexit()
				}
				panic("interrupt repaint")
			}})})
			testcheck.NoError(t, err)
			t.Cleanup(root.Close)
			p := &program{root: root, screen: grid.NewScreen(10, 1), writer: &admissionWriter{}}
			var receipt error
			var recovered any
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer func() { recovered = recover() }()
				_ = p.answerRepaint(&repaintRequest{reply: func(w, h int, failure error) {
					if w != 0 || h != 0 {
						t.Errorf("aborted paint reported %dx%d", w, h)
					}
					receipt = failure
				}})
			}()
			<-done
			if !errors.Is(receipt, ErrInvocationAborted) || !p.frameFailed || (exit == "panic") != (recovered == "interrupt repaint") {
				t.Fatalf("receipt=%v frameFailed=%t recovered=%v", receipt, p.frameFailed, recovered)
			}
		})
	}
}

func TestStopSettlesEveryPublisherWhenUserCleanupUnwinds(t *testing.T) {
	for _, stopAt := range []string{"detach", "subscriber"} {
		for _, exit := range []string{"panic", "Goexit"} {
			t.Run(stopAt+"/"+exit, func(t *testing.T) {
				interrupt := func() {
					if exit == "Goexit" {
						runtime.Goexit()
					}
					panic("cleanup")
				}
				root, err := scene.NewRoot(scene.RootConfig{Element: scene.NewElement(scene.ElementConfig{Detached: func() {
					if stopAt == "detach" {
						interrupt()
					}
				}})})
				testcheck.NoError(t, err)
				pub, err := publication.New(publication.Config{Viewport: grid.NewSurface(8, 0)})
				testcheck.NoError(t, err)
				receipt, err := pub.TryPublish(permanentLine("pending"))
				testcheck.NoError(t, err)
				n := 0
				pub.Subscribe(func() {
					if stopAt == "subscriber" {
						interrupt()
					}
				})
				pub.Subscribe(func() { n++ })
				finished := make(chan struct{})
				go func() {
					defer close(finished)
					defer func() {
						v := recover()
						if (exit == "panic" && v != "cleanup") || (exit == "Goexit" && v != nil) {
							t.Errorf("wrong exit: %v", v)
						}
					}()
					p := program{root: root, inline: &inlineBlock{publisher: pub}}
					p.stopFixture()
					t.Error("cleanup swallowed the interruption")
				}()
				<-finished
				if status := receipt.Snapshot(); status.State != publication.Failed || !errors.Is(status.Err, ErrStopped) || n != 1 {
					t.Errorf("status=%+v, final notifications=%d", status, n)
				}
			})
		}
	}
}

func TestTransportFailureCannotTurnIntoCapacityBackpressure(t *testing.T) {
	cause := fmt.Errorf("transport: %w", term.ErrQueueFull)
	w := &refusingWriter{cause: cause}
	p := &program{writer: w}
	if _, err := p.queue([]byte("body"), publication.Batch{}); !errors.Is(err, cause) || !p.outputFailed {
		t.Fatalf("failure=%v, stopped output=%v", err, p.outputFailed)
	}
}

type refusedThenDisconnected struct{}

func (refusedThenDisconnected) Write(data []byte) (int, error) {
	if string(data) == "body" {
		return 0, term.ErrFrameRefused
	}
	return 0, io.ErrClosedPipe
}

func TestFinalDrainRetainsOnlyNewDeliveryFailures(t *testing.T) {
	root, err := scene.NewRoot(scene.RootConfig{Element: scene.NewElement(scene.ElementConfig{})})
	testcheck.NoError(t, err)
	t.Cleanup(root.Close)
	w := term.NewWriter(term.WriterConfig{Destination: refusedThenDisconnected{}})
	t.Cleanup(func() { _ = w.Close() })
	p := &program{root: root, writer: w.Frames()}
	_, err = w.Queue([]byte("body"))
	testcheck.NoError(t, err)
	testcheck.NoError(t, w.Drain(time.Second))
	first := p.writerChanged(true)
	if !errors.Is(first, term.ErrFrameRefused) {
		t.Fatal(first)
	}
	_, err = w.QueueControl([]byte("restore"))
	testcheck.NoError(t, err)
	contextErr := errors.New("source stopped")
	result := p.finish(errors.Join(contextErr, first))
	if !errors.Is(result, contextErr) || !errors.Is(result, first) || !errors.Is(result, io.ErrClosedPipe) || strings.Count(result.Error(), first.Error()) != 1 {
		t.Fatalf("result = %v", result)
	}
}

type invalidFrameSink struct {
	refusingWriter
	sequence uint64
}

func (w *invalidFrameSink) Queue([]byte) (uint64, error) {
	return w.sequence, term.ErrPayloadTooLarge
}

func TestIndependentAdmissionAndDeliveryErrorsSurviveTogether(t *testing.T) {
	for _, seq := range []uint64{0, 1} {
		w := &invalidFrameSink{sequence: seq}
		w.cause = io.ErrClosedPipe
		p := &program{writer: w}
		_, err := p.queue([]byte("oversize"), publication.Batch{})
		if !errors.Is(err, io.ErrClosedPipe) || !errors.Is(err, term.ErrPayloadTooLarge) || errors.Is(err, ErrInvalidFrameSequence) != (seq != 0) || !p.outputFailed {
			t.Fatalf("sequence %d: output failure %v, err=%v", seq, p.outputFailed, err)
		}
	}
}
