package docprep_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/publication"
)

type widthBody struct {
	width   atomic.Int64
	calls   atomic.Int32
	started chan int
	gate    <-chan struct{}
	err     error
}

func (body *widthBody) PrepareWidth(ctx context.Context, width int) error {
	body.calls.Add(1)
	if body.started != nil {
		body.started <- width
	}
	if body.gate != nil {
		<-body.gate
	}
	if body.err != nil {
		return body.err
	}
	if err := context.Cause(ctx); err != nil {
		return err
	}
	body.width.Store(int64(width))
	return nil
}

func (body *widthBody) PreparedLayout(width int) (grid.Drawable, bool) {
	return frozenWidth(width), body.width.Load() == int64(width)
}
func (*widthBody) HeightForWidth(int) int { panic("mutable body reached publication") }
func (*widthBody) Draw(grid.View)         { panic("mutable body reached publication") }

type frozenWidth int

func (width frozenWidth) HeightForWidth(int) int { return int(width) }
func (frozenWidth) Draw(grid.View)               {}

type queueViewport struct{ *program.Runtime }

func (v queueViewport) Ground() grid.Ground { return v.Environment().Ground() }

func (f *queueFixture) publisher(t *testing.T) *publication.Publisher {
	t.Helper()
	p, err := publication.New(publication.Config{Viewport: queueViewport{f.runtime}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestWarmCompletionRetriesColdPublicationAfterReleasingTheWorker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newQueueFixture(t, 0)
		gate, release := newGate(t)
		body := &widthBody{gate: gate, started: make(chan int, 1)}
		publisher := fixture.publisher(t)
		var transcript *base.Transcript
		fixture.apply(t, func() error {
			transcript = base.NewTranscript(base.TranscriptConfig{Publisher: publisher})
			if _, err := transcript.Add(body); err != nil {
				return err
			}
			if frameReady(t, fixture.queue, 40, transcript) || publisher.Prepare().Len() != 0 {
				t.Error("cold body was captured")
			}
			if _, err := publisher.TryPublish(body); !errors.Is(err, publication.ErrLayoutNotReady) {
				t.Errorf("active layout capture=%v", err)
			}
			return nil
		})
		if width := <-body.started; width != 40 {
			t.Fatal(width)
		}
		release()
		synctest.Wait()
		fixture.apply(t, func() error {
			if captures := publisher.Prepare().Contents(); len(captures) != 1 || transcript.Len() != 0 || captures[0].RowCount() != 40 {
				t.Errorf("captures=%v retained=%d", captures, transcript.Len())
			}
			fixture.queue.Close()
			transcript.Close()
			return nil
		})
	})
}

func TestAnUnrelatedLayoutCannotBlockReadyOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newQueueFixture(t, 0)
		gate, release := newGate(t)
		defer release()
		body := &widthBody{gate: gate, started: make(chan int, 1)}
		publisher := fixture.publisher(t)
		var cold *base.Transcript
		fixture.apply(t, func() error {
			cold = base.NewTranscript(base.TranscriptConfig{Publisher: publisher})
			if _, err := cold.Add(body); err != nil {
				return err
			}
			frameReady(t, fixture.queue, 40, cold)
			return nil
		})
		<-body.started
		fixture.apply(t, func() error {
			ready := base.NewTranscript(base.TranscriptConfig{Publisher: publisher})
			defer ready.Close()
			if _, err := ready.Add(frozenWidth(7)); err != nil {
				return err
			}
			if captures := publisher.Prepare().Contents(); ready.Len() != 0 || len(captures) != 1 || captures[0].RowCount() != 7 {
				t.Error("an already prepared item waited for another transcript's worker")
			}
			return nil
		})
		release()
		synctest.Wait()
		fixture.apply(t, func() error {
			defer cold.Close()
			if captures := publisher.Prepare().Contents(); cold.Len() != 0 || len(captures) != 2 || captures[1].RowCount() != 40 {
				t.Error("the newly prepared transcript did not resume its own publication")
			}
			return nil
		})
	})
}

func TestResizePreparesLatestWidthAndIdleFramesStartNoWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newQueueFixture(t, 0)
		body := &widthBody{}
		transcript := base.NewTranscript(base.TranscriptConfig{})
		fixture.apply(t, func() error {
			if _, err := transcript.Add(body); err != nil {
				return err
			}
			frameReady(t, fixture.queue, 40, transcript)
			return nil
		})
		synctest.Wait()
		if !fixture.host.Resize(20, 8) {
			t.Fatal("host refused resize")
		}
		synctest.Wait()
		fixture.apply(t, func() error {
			if frameReady(t, fixture.queue, 20, transcript) {
				t.Error("old width was treated as ready")
			}
			return nil
		})
		synctest.Wait()
		fixture.apply(t, func() error {
			for range 100 {
				if !frameReady(t, fixture.queue, 20, transcript) {
					t.Error("prepared frame became cold")
				}
			}
			fixture.scope.Close()
			if !frameReady(t, fixture.queue, 20, transcript) {
				t.Error("scope cancellation denied an already prepared shutdown frame")
			}
			return nil
		})
		time.Sleep(time.Second)
		if body.calls.Load() != 2 {
			t.Errorf("layout calls=%d, want exactly initial and resize", body.calls.Load())
		}
	})
}

func TestLayoutFailureDoesNotPollAfterCallerCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newQueueFixture(t, 0)
		cause := errors.New("cannot prepare width")
		body := &widthBody{err: cause}
		transcript := base.NewTranscript(base.TranscriptConfig{})
		fixture.apply(t, func() error {
			if _, err := transcript.Add(body); err != nil {
				return err
			}
			frameReady(t, fixture.queue, 40, transcript)
			return nil
		})
		synctest.Wait()
		fixture.apply(t, func() error {
			fixture.queue.Clear()
			for range 20 {
				ready, err := fixture.queue.Ready(40, transcript)
				if ready || !errors.Is(err, cause) {
					t.Errorf("failed layout readiness=%v, %v", ready, err)
				}
			}
			return nil
		})
		synctest.Wait()
		fixture.apply(t, func() error {
			if body.calls.Load() != 1 || len(fixture.failures) != 0 {
				t.Errorf("calls=%d failures=%v", body.calls.Load(), fixture.failures)
			}
			return nil
		})
	})
}

func TestNewPreparedBodyAtTheSameIdentityCanRecoverFromLayoutFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newQueueFixture(t, 0)
		cause := errors.New("old layout failed")
		old, replacement := &widthBody{err: cause}, &widthBody{}
		document := newDocument(t, "old", false)
		transcript := base.NewTranscript(base.TranscriptConfig{})
		var identity base.BlockID
		var revision uint64
		fixture.apply(t, func() error {
			if err := document.Accept(document.Snapshot().Prepare(context.Background(), func(context.Context, string, grid.Drawable) (grid.Drawable, error) { return old, nil })); err != nil {
				return err
			}
			item, err := transcript.AddDocument(document)
			if err != nil {
				return err
			}
			identity, revision = item.ID(), transcript.ContentRevision()
			frameReady(t, fixture.queue, 40, transcript)
			return nil
		})
		synctest.Wait()
		fixture.apply(t, func() error {
			if ready, err := fixture.queue.Ready(40, transcript); ready || !errors.Is(err, cause) {
				t.Errorf("failed readiness=%v, %v", ready, err)
			}
			if err := document.Append([]byte(" replacement")); err != nil {
				return err
			}
			if ready, err := fixture.queue.Ready(40, transcript); ready || !errors.Is(err, cause) {
				t.Errorf("pending source lost the displayed body's layout failure: ready=%v, err=%v", ready, err)
			}
			if err := document.Accept(document.Snapshot().Prepare(context.Background(), func(context.Context, string, grid.Drawable) (grid.Drawable, error) { return replacement, nil })); err != nil {
				return err
			}
			if transcript.FirstBlock() != identity || transcript.ContentRevision() == revision {
				t.Error("fixture did not replace content at the same retained identity")
			}
			if frameReady(t, fixture.queue, 40, transcript) {
				t.Error("replacement was already prepared")
			}
			return nil
		})
		synctest.Wait()
		fixture.apply(t, func() error {
			if !frameReady(t, fixture.queue, 40, transcript) || old.calls.Load() != 1 || replacement.calls.Load() != 1 {
				t.Error("old failure blocked the replacement")
			}
			return nil
		})
	})
}

func TestLayoutAdmissionFailureReturnsFromReadyWithoutAWorkerWakeup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newQueueFixture(t, 1)
		body := &widthBody{}
		transcript := base.NewTranscript(base.TranscriptConfig{})
		fixture.apply(t, func() error {
			if _, err := transcript.Add(body); err != nil {
				return err
			}
			ready, err := fixture.queue.Ready(40, transcript)
			if ready || !errors.Is(err, program.ErrCapacity) || body.calls.Load() != 0 || len(fixture.failures) != 0 {
				t.Errorf("ready=%v err=%v runs=%d failures=%v", ready, err, body.calls.Load(), fixture.failures)
			}
			return nil
		})
	})
}

func TestQueuedResizePublishesOnlyTheLatestImmutableWidth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newQueueFixture(t, 0)
		gate, release := newGate(t)
		body := &widthBody{gate: gate, started: make(chan int, 2)}
		publisher := fixture.publisher(t)
		var transcript *base.Transcript
		fixture.apply(t, func() error {
			transcript = base.NewTranscript(base.TranscriptConfig{Publisher: publisher})
			if _, err := transcript.Add(body); err != nil {
				return err
			}
			frameReady(t, fixture.queue, 40, transcript)
			return nil
		})
		if width := <-body.started; width != 40 {
			t.Fatal(width)
		}
		if !fixture.host.Resize(20, 8) {
			t.Fatal("host refused resize")
		}
		synctest.Wait()
		fixture.apply(t, func() error {
			if frameReady(t, fixture.queue, 20, transcript) || publisher.Prepare().Len() != 0 {
				t.Error("resize captured a cold or changing cache")
			}
			return nil
		})
		release()
		synctest.Wait()
		if width := <-body.started; width != 20 {
			t.Fatal(width)
		}
		fixture.apply(t, func() error {
			if captures := publisher.Prepare().Contents(); len(captures) != 1 || transcript.Len() != 0 || captures[0].RowCount() != 20 || body.calls.Load() != 2 {
				t.Errorf("captures=%v retained=%d runs=%d", captures, transcript.Len(), body.calls.Load())
			}
			return nil
		})
	})
}

func TestReturningToTheReadyWidthRevokesAQueuedLayout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newQueueFixture(t, 0)
		gate, release := newGate(t)
		document := newDocument(t, "rendering", true)
		body := &widthBody{}
		body.width.Store(40)
		transcript := base.NewTranscript(base.TranscriptConfig{})
		fixture.apply(t, func() error {
			if _, err := transcript.Add(body); err != nil {
				return err
			}
			return fixture.queue.Prepare(document, func(ctx context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
				<-gate
				return plain(ctx, source, nil)
			}, nil)
		})
		if !fixture.host.Resize(20, 8) {
			t.Fatal("host refused resize")
		}
		synctest.Wait()
		fixture.apply(t, func() error {
			if frameReady(t, fixture.queue, 20, transcript) {
				t.Error("narrower layout was unexpectedly ready")
			}
			return nil
		})
		if !fixture.host.Resize(40, 8) {
			t.Fatal("host refused resize")
		}
		synctest.Wait()
		fixture.apply(t, func() error {
			if !frameReady(t, fixture.queue, 40, transcript) {
				t.Error("returning to the ready width delayed the frame")
			}
			return nil
		})
		release()
		synctest.Wait()
		if width, calls := body.width.Load(), body.calls.Load(); width != 40 || calls != 0 {
			t.Fatalf("superseded layout ran after returning to width 40: width=%d calls=%d", width, calls)
		}
	})
}

type noncooperativeLayout struct {
	widthBody
	started chan struct{}
}

func (body *noncooperativeLayout) PrepareWidth(_ context.Context, width int) error {
	body.width.Store(int64(width))
	close(body.started)
	<-body.gate
	return nil
}

func TestRevokedDeliveryWaitsForActualLayoutExitBeforeTheShutdownFrame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newQueueFixture(t, 0)
		gate, release := newGate(t)
		body := &noncooperativeLayout{gate: gate, started: make(chan struct{})}
		transcript := base.NewTranscript(base.TranscriptConfig{})
		fixture.apply(t, func() error {
			if _, err := transcript.Add(body); err != nil {
				return err
			}
			frameReady(t, fixture.queue, 40, transcript)
			return nil
		})
		<-body.started
		fixture.apply(t, func() error {
			fixture.queue.Clear()
			if frameReady(t, fixture.queue, 40, transcript) {
				t.Error("Clear was mistaken for worker exit")
			}
			fixture.scope.Close()
			return nil
		})
		synctest.Wait()
		fixture.apply(t, func() error {
			if frameReady(t, fixture.queue, 40, transcript) {
				t.Error("revoked delivery was mistaken for worker exit")
			}
			if err := fixture.queue.Prepare(newDocument(t, "cancelled", true), plain, nil); !errors.Is(err, program.ErrScopeClosed) {
				t.Errorf("cancelled scope admitted source: %v", err)
			}
			return nil
		})
		release()
		synctest.Wait()
		fixture.apply(t, func() error {
			if !frameReady(t, fixture.queue, 40, transcript) {
				t.Error("completed, revoked worker stranded an already hot shutdown frame")
			}
			return nil
		})
	})
}
