package publication_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type block struct {
	text string
	view *grid.View
	rows int
}

func (b *block) HeightForWidth(int) int {
	if b.rows != 0 {
		return b.rows
	}
	return 1
}

func (b *block) Draw(v grid.View) {
	v.Text(0, 0, b.text, grid.Style{})
	if b.view != nil {
		*b.view = v
	}
}

func newPublisher(t *testing.T, cfg publication.Config) *publication.Publisher {
	t.Helper()
	if cfg.Viewport == nil {
		cfg.Viewport = grid.NewSurface(12, 0)
	}
	p, err := publication.New(cfg)
	testcheck.NoError(t, err)
	return p
}

func TestCapturesReadTheViewportAtAdmission(t *testing.T) {
	for _, missing := range []publication.Viewport{nil, (*grid.Surface)(nil)} {
		if _, err := publication.New(publication.Config{Viewport: missing}); err == nil {
			t.Fatal("missing viewport accepted")
		}
	}
	canvas := grid.NewInline(30, 4)
	p := newPublisher(t, publication.Config{Viewport: canvas})
	if _, err := p.TryPublish(&block{text: "first"}); err != nil {
		t.Fatalf("p.TryPublish: %v", err)
	}
	canvas.Resize(0, 4)
	if _, err := p.TryPublish(&panicBody{}); err == nil {
		t.Fatal("capture accepted without a width")
	}
	canvas.Resize(8, 4)
	ground := grid.Ground{BG: grid.RGBColor(1, 2, 3)}
	canvas.SetGround(ground)
	if _, err := p.TryPublish(callbackBody{draw: func(v grid.View) {
		if width, _ := v.Size(); width != 8 || v.Ground() != ground {
			t.Errorf("capture used width %d and ground %v", width, v.Ground())
		}
		v.Text(0, 0, "second", grid.Style{})
	}}); err != nil {
		t.Fatalf("p.TryPublish: %v", err)
	}
	contents := p.Prepare().Contents()
	if len(contents) != 2 || contents[0].Width() != 30 || contents[1].Width() != 8 {
		t.Fatal("resize changed an accepted capture or failed to reach the next capture")
	}
}

func TestAdmissionFreezesContentAndWaitsForActualWrite(t *testing.T) {
	p := newPublisher(t, publication.Config{})
	b := &block{text: "original"}
	r, err := p.TryPublish(b)
	testcheck.NoError(t, err)
	b.text = "changed"
	batch := p.Prepare()
	contents := batch.Contents()
	rows, err := contents[0].Rows(12)
	testcheck.NoError(t, err)
	if rows[0][0].Content() != "o" {
		t.Fatal("accepted content was mutable")
	}
	rows[0][0].Link = "caller mutation"
	contents[0] = grid.Frozen{}
	rows, err = batch.Contents()[0].Rows(12)
	testcheck.NoError(t, err)
	if rows[0][0].Link != "" {
		t.Fatal("snapshot leaked writable storage")
	}
	p.Commit(batch, 9)
	if got := r.Snapshot(); got.State != publication.Accepted || got.Sequence != 9 || got.ID == publication.ID(got.Sequence) {
		t.Fatalf("admitted result=%+v", got)
	}
	p.Written(8)
	if r.Snapshot().State != publication.Accepted {
		t.Fatal("queued output counted as written")
	}
	p.Written(9)
	if r.Snapshot().State != publication.Written {
		t.Fatal("writer progress did not settle receipt")
	}
	if items, bytes := p.Pending(); items != 0 || bytes != 0 {
		t.Fatalf("retained %d items %d bytes", items, bytes)
	}
}

func TestCapacityIncludesInflightOutput(t *testing.T) {
	p := newPublisher(t, publication.Config{MaxItems: 1})
	if _, err := p.TryPublish(&block{text: "first"}); err != nil {
		t.Fatalf("p.TryPublish: %v", err)
	}
	p.Commit(p.Prepare(), 1)
	if _, err := p.TryPublish(&block{text: "second"}); !errors.Is(err, publication.ErrCapacity) {
		t.Fatalf("capacity error=%v", err)
	}
	p.Written(1)
	if _, err := p.TryPublish(&block{text: "second"}); err != nil {
		t.Fatalf("p.TryPublish: %v", err)
	}
}

func TestOversizeAndUnsupportedRefuseBeforeIdentityAndOwnership(t *testing.T) {
	p := newPublisher(t, publication.Config{MaxItemBytes: 1 << 10})
	if _, err := p.TryPublish(&block{rows: 1 << 10}); !errors.Is(err, grid.ErrCaptureLimit) {
		t.Fatalf("oversize=%v", err)
	}
	if items, _ := p.Pending(); items != 0 {
		t.Fatal("refused item consumed capacity")
	}
	r, err := p.TryPublish(&block{text: "fits"})
	testcheck.NoError(t, err)
	if r.Snapshot().ID != 1 {
		t.Fatal("refusal advanced accepted identity")
	}
}

func TestFailureDistinguishesPendingFromUnknownPartial(t *testing.T) {
	p := newPublisher(t, publication.Config{})
	first, err := p.TryPublish(&block{text: "first"})
	testcheck.NoError(t, err)
	p.Commit(p.Prepare(), 7)
	second, err := p.TryPublish(&block{text: "second"})
	testcheck.NoError(t, err)
	cause := errors.New("short transport write")
	p.Close(cause)
	if first.Snapshot().State != publication.UnknownPartial || second.Snapshot().State != publication.Failed {
		t.Fatalf("failure states: %+v %+v", first.Snapshot(), second.Snapshot())
	}
	if !errors.Is(first.Snapshot().Err, cause) {
		t.Fatal("lost transport cause")
	}
	if _, err := p.TryPublish(&block{}); !errors.Is(err, publication.ErrClosed) {
		t.Fatal("closed publisher accepted retry")
	}
}

func TestNotificationsRunOnlyAfterAllOwnersCommit(t *testing.T) {
	p := newPublisher(t, publication.Config{})
	calls := 0
	cancel := p.Subscribe(func() {
		calls++
		if calls == 1 {
			if _, err := p.TryPublish(&block{text: "next"}); err != nil {
				t.Fatalf("p.TryPublish: %v", err)
			}
			if p.FlushNotifications() {
				t.Fatal("recursive notification")
			}
		}
	})
	if _, err := p.TryPublish(&block{text: "first"}); err != nil {
		t.Fatalf("p.TryPublish: %v", err)
	}
	p.Commit(p.Prepare(), 1)
	p.Written(1)
	if calls != 0 {
		t.Fatal("compositor settlement called application code")
	}
	if !p.FlushNotifications() || calls != 1 {
		t.Fatalf("notification calls=%d", calls)
	}
	if !p.FlushNotifications() || calls != 2 {
		t.Fatal("callback transition did not wait for a later turn")
	}
	cancel()
	p.Close(nil)
	p.FlushNotifications()
	if calls != 2 {
		t.Fatal("canceled listener ran")
	}
}

func TestReceiptCanBeObservedWhileWriterProgressSettles(t *testing.T) {
	p := newPublisher(t, publication.Config{})
	r, err := p.TryPublish(&block{text: "x"})
	testcheck.NoError(t, err)
	p.Commit(p.Prepare(), 1)
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 1000 {
			_ = r.Snapshot()
		}
	})
	p.Written(1)
	wg.Wait()
	if r.Snapshot().State != publication.Written {
		t.Fatal("receipt did not settle")
	}
}

func TestCloseAdmissionPreservesAcceptedWorkUntilFinalDrain(t *testing.T) {
	p := newPublisher(t, publication.Config{})
	first, err := p.TryPublish(&block{text: "inflight"})
	testcheck.NoError(t, err)
	p.Commit(p.Prepare(), 3)
	second, err := p.TryPublish(&block{text: "pending"})
	testcheck.NoError(t, err)
	cause := errors.New("session closing")
	notifications := 0
	p.Subscribe(func() { notifications++ })
	p.CloseAdmission(cause)
	if _, err := p.TryPublish(&panicBody{}); !errors.Is(err, publication.ErrClosed) || !errors.Is(err, cause) {
		t.Fatalf("admission refusal=%v", err)
	}
	if first.Snapshot().State != publication.Accepted || second.Snapshot().State != publication.Accepted || p.Prepare().Len() != 1 {
		t.Fatal("closing admission discarded accepted work")
	}
	p.Commit(p.Prepare(), 4)
	p.Written(3)
	if first.Snapshot().State != publication.Written || second.Snapshot().State != publication.Accepted {
		t.Fatal("first watermark settled the wrong responsibility")
	}
	p.Written(4)
	p.Close(nil)
	if second.Snapshot().State != publication.Written {
		t.Fatal("terminal close replaced a successful result")
	}
	if notifications != 0 {
		t.Fatal("closing state called user code during settlement")
	}
	p.FlushNotifications()
	if notifications != 1 {
		t.Fatalf("final notification count=%d", notifications)
	}
	p.Written(100)
	p.FlushNotifications()
	if notifications != 1 {
		t.Fatal("terminally closed publisher retained subscriber")
	}
}

type panicBody struct{}

func (*panicBody) HeightForWidth(int) int { panic("closed owner called producer") }
func (*panicBody) Draw(grid.View)         { panic("closed owner drew producer") }

type emptyBody struct{}

func (emptyBody) HeightForWidth(int) int { return 0 }
func (emptyBody) Draw(grid.View)         { panic("empty content drawn") }

func TestEmptyContentHasAWrittenNoOpReceiptEvenAtCapacity(t *testing.T) {
	p := newPublisher(t, publication.Config{MaxItems: 1})
	accepted, err := p.TryPublish(&block{text: "full"})
	testcheck.NoError(t, err)
	for _, body := range []grid.Drawable{nil, emptyBody{}} {
		receipt, err := p.TryPublish(body)
		testcheck.NoError(t, err)
		if got := receipt.Snapshot(); got.State != publication.Written || got.Sequence != 0 || got.ID <= accepted.Snapshot().ID {
			t.Fatalf("empty receipt=%+v", got)
		}
	}
	if items, _ := p.Pending(); items != 1 {
		t.Fatal("empty content consumed admission capacity")
	}
}

func TestInvalidBatchCannotAdvanceReceiptsOrCapacity(t *testing.T) {
	for _, name := range []string{"zero sequence", "foreign batch", "stale batch", "nonmonotonic sequence"} {
		t.Run(name, func(t *testing.T) {
			p := newPublisher(t, publication.Config{})
			receipt, err := p.TryPublish(&block{text: "first"})
			testcheck.NoError(t, err)
			batch := p.Prepare()
			sequence := uint64(1)
			owner := p
			switch name {
			case "zero sequence":
				sequence = 0
			case "foreign batch":
				owner = newPublisher(t, publication.Config{})
				if _, err = owner.TryPublish(&block{text: "other"}); err != nil {
					t.Fatalf("owner.TryPublish: %v", err)
				}
			case "stale batch":
				p.Commit(batch, 1)
				p.Written(1)
				if _, err = p.TryPublish(&block{text: "replacement"}); err != nil {
					t.Fatalf("p.TryPublish: %v", err)
				}
				sequence = 2
			case "nonmonotonic sequence":
				p.Commit(batch, 5)
				p.Written(5)
				receipt, err = p.TryPublish(&block{text: "second"})
				testcheck.NoError(t, err)
				batch = p.Prepare()
				sequence = 5
			}
			before := receipt.Snapshot()
			count, size := p.Pending()
			func() {
				defer func() {
					if recover() == nil {
						t.Error("invalid batch accepted")
					}
				}()
				owner.Commit(batch, sequence)
			}()
			after := receipt.Snapshot()
			nextCount, nextSize := p.Pending()
			if before != after || count != nextCount || size != nextSize {
				t.Fatal("invalid batch changed accepted state")
			}
		})
	}
}

func TestKnownFailureRefusesBeforeContentCallbacksAndPreservesCause(t *testing.T) {
	p := newPublisher(t, publication.Config{})
	cause := errors.New("writer failed")
	p.Close(cause)
	if _, err := p.TryPublish(&panicBody{}); !errors.Is(err, cause) || !errors.Is(err, publication.ErrClosed) {
		t.Fatalf("refusal lost cause=%v", err)
	}
}

func TestClosedRefusalsKeepTheTransitionIdentity(t *testing.T) {
	for _, tc := range []struct {
		name  string
		close func(*publication.Publisher, error)
	}{
		{name: "admission", close: (*publication.Publisher).CloseAdmission},
		{name: "failure", close: func(p *publication.Publisher, err error) { p.Close(err) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPublisher(t, publication.Config{})
			cause := errors.New("output closed")
			tc.close(p, cause)
			_, first := p.TryPublish(&panicBody{})
			if !errors.Is(first, publication.ErrClosed) || !errors.Is(first, cause) {
				t.Fatalf("refusal lost its state or cause: %v", first)
			}
			for range 2 {
				_, next := p.TryPublish(&panicBody{})
				if next != first { //nolint:errorlint // The refusal must be the same value, not merely an equivalent one.
					t.Fatal("reading a closed publisher created another refusal identity")
				}
			}
		})
	}
}

func TestCaptureReentryCannotAdvancePublisher(t *testing.T) {
	p := newPublisher(t, publication.Config{})
	body := callbackBody{draw: func(v grid.View) {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("capture reentered its owner")
				}
			}()
			p.CloseAdmission(nil)
		}()
		v.Text(0, 0, "kept", grid.Style{})
	}}
	receipt, err := p.TryPublish(body)
	testcheck.NoError(t, err)
	p.Commit(p.Prepare(), 1)
	p.Written(1)
	if receipt.Snapshot().State != publication.Written {
		t.Fatal("refused reentry damaged outer admission")
	}
}

type callbackBody struct{ draw func(grid.View) }

func (callbackBody) HeightForWidth(int) int { return 1 }
func (b callbackBody) Draw(v grid.View)     { b.draw(v) }

func TestCloseFromListenerStillPublishesTheFinalState(t *testing.T) {
	p := newPublisher(t, publication.Config{})
	r, err := p.TryPublish(&block{text: "x"})
	testcheck.NoError(t, err)
	var seen []publication.State
	p.Subscribe(func() {
		seen = append(seen, r.Snapshot().State)
		p.Close(nil)
	})
	p.FlushNotifications()
	p.FlushNotifications()
	if len(seen) != 2 || seen[0] != publication.Accepted || seen[1] != publication.Failed {
		t.Fatalf("subscriber missed the final outcome: %v", seen)
	}
}

func TestInterruptedFinalNotificationResumesWithTheNextSubscriber(t *testing.T) {
	p := newPublisher(t, publication.Config{})
	var order []int
	p.Subscribe(func() { order = append(order, 1); panic("interrupted") })
	p.Subscribe(func() { order = append(order, 2) })
	p.Close(nil)
	func() {
		defer func() {
			if recover() != "interrupted" {
				t.Error("callback panic did not propagate")
			}
		}()
		p.FlushNotifications()
	}()
	if !p.FlushNotifications() || len(order) != 2 || order[0] != 1 || order[1] != 2 || p.FlushNotifications() {
		t.Fatalf("terminal delivery = %v; want both subscribers exactly once", order)
	}
}

func TestCompletionBeforeBatchCommitCannotBeLost(t *testing.T) {
	p := newPublisher(t, publication.Config{})
	r, err := p.TryPublish(&block{text: "delivered"})
	testcheck.NoError(t, err)
	b := p.Prepare()
	p.Written(7)
	p.Written(5)
	p.Commit(b, 7)
	items, size := p.Pending()
	p.Close(nil)
	if got := r.Snapshot(); got.State != publication.Written || got.Sequence != 7 || items != 0 || size != 0 {
		t.Fatalf("accepted completed output = %+v, pending = (%d, %d)", got, items, size)
	}
}
