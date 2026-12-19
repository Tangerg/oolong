package term_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// recorder collects everything written to it.
type recorder struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (r *recorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.b.Write(p)
}

func (r *recorder) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.b.String()
}

func newTestWriter(t *testing.T, dst io.Writer) *term.Writer {
	t.Helper()
	w := term.NewWriter(term.WriterConfig{Destination: dst})
	t.Cleanup(func() { _ = w.Close() })
	return w
}

type batchDestination struct {
	ready <-chan struct{}
	dst   io.Writer
}

func (b batchDestination) Write(frame []byte) (int, error) {
	<-b.ready
	return b.dst.Write(frame)
}

// Faults must occur after admission when a test checks the fate of already
// accepted frames. Otherwise a fast destination can correctly refuse a later Queue.
func queueBeforeDelivery(t *testing.T, dst io.Writer, frames ...string) *term.Writer {
	t.Helper()
	ready := make(chan struct{})
	defer close(ready)
	w := newTestWriter(t, batchDestination{ready: ready, dst: dst})
	for _, frame := range frames {
		if _, err := w.Queue([]byte(frame)); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// blocker holds writes until it is released, standing in for a terminal that has
// stopped accepting bytes.
type blocker struct {
	release chan struct{}
	writes  chan []byte
}

func newBlocker() *blocker {
	return &blocker{release: make(chan struct{}), writes: make(chan []byte, 16)}
}

func (b *blocker) Write(p []byte) (int, error) {
	<-b.release
	b.writes <- append([]byte(nil), p...)
	return len(p), nil
}

// failing fails after letting a number of writes through.
type failing struct {
	mu    sync.Mutex
	ok    int
	calls int
}

var errBroken = errors.New("terminal went away")

func (f *failing) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.ok > 0 {
		f.ok--
		return len(p), nil
	}
	return 0, errBroken
}

// brokenShort violates io.Writer by returning a short count without an error.
type brokenShort struct{ b bytes.Buffer }

func (s *brokenShort) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	return s.b.Write(p[:1])
}

// partial accepts a visible prefix and fails in the same call.
type partial struct {
	b     bytes.Buffer
	calls int
}

func (p *partial) Write(frame []byte) (int, error) {
	p.calls++
	n := min(3, len(frame))
	_, _ = p.b.Write(frame[:n])
	return n, errBroken
}

func TestFramesReachTheTerminalInOrder(t *testing.T) {
	dst := &recorder{}
	w := newTestWriter(t, dst)

	var last uint64
	for _, frame := range []string{"one", "two", "three"} {
		seq, _ := w.Queue([]byte(frame))
		if seq != last+1 {
			t.Fatalf("sequence = %d, want %d", seq, last+1)
		}
		last = seq
	}
	if err := w.Drain(time.Second); err != nil {
		t.Fatalf("frames never drained: %v", err)
	}
	if got := dst.String(); got != "onetwothree" {
		t.Fatalf("terminal received %q", got)
	}
	if got := w.Written(); got != 3 {
		t.Fatalf("watermark = %d, want 3", got)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestANilDestinationIsRejectedBeforeStartingTheWriter(t *testing.T) {
	for _, destination := range []io.Writer{nil, (*bytes.Buffer)(nil)} {
		func() {
			defer func() {
				if got := recover(); got != "term: nil writer" {
					t.Fatalf("destination %T: panic = %v", destination, got)
				}
			}()
			writer := term.NewWriter(term.WriterConfig{Destination: destination})
			_ = writer.Close()
		}()
	}
}

func TestQueueDoesNotWaitForTheTerminal(t *testing.T) {
	dst := newBlocker()
	w := newTestWriter(t, dst)
	defer dst.releaseAll()

	// The whole reason this type exists: a terminal that is not accepting bytes must
	// not stop the loop that draws.
	done := make(chan uint64, 1)
	go func() {
		var last uint64
		for range 64 {
			last, _ = w.Queue([]byte("frame"))
		}
		done <- last
	}()
	select {
	case seq := <-done:
		if seq != 64 {
			t.Fatalf("sequence = %d, want 64", seq)
		}
	case <-time.After(time.Second):
		t.Fatal("Queue blocked on a terminal that was not accepting bytes")
	}
	if got := w.Written(); got != 0 {
		t.Fatalf("watermark = %d, want nothing written yet", got)
	}
}

func (b *blocker) releaseAll() { close(b.release) }

func TestChangesWakesTheLoopWhenTheWatermarkMoves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dst := newBlocker()
		w := newTestWriter(t, dst)

		seq, _ := w.Queue([]byte("frame"))
		synctest.Wait()
		select {
		case <-w.Changes():
			t.Fatal("change reported before anything was written")
		default:
		}

		dst.releaseAll()
		select {
		case <-w.Changes():
		case <-time.After(time.Second):
			t.Fatal("change never reported")
		}
		if got := w.Written(); got != seq {
			t.Fatalf("watermark = %d, want %d", got, seq)
		}
		if err := w.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
	})
}

func TestChangesCoalesce(t *testing.T) {
	// A loop that has not noticed the last advance does not need to be told twice,
	// and a bounded signal is what keeps a burst of frames from queueing wake-ups.
	//
	// This depends on the writer publishing a wake-up before it moves the watermark
	// Drain returns on: the other order leaves the last frame's wake-up in flight
	// after Drain has returned, and one more arrives just after the first is taken.
	// It failed that way once, on a machine that interleaved it differently from
	// eight hundred runs here.
	w := newTestWriter(t, &recorder{})
	for range 5 {
		if _, err := w.Queue([]byte("x")); err != nil {
			t.Error(err)
		}
	}
	if err := w.Drain(time.Second); err != nil {
		t.Fatalf("frames never drained: %v", err)
	}
	<-w.Changes()
	select {
	case <-w.Changes():
		t.Fatal("a second wake-up was queued for the same unobserved advance")
	default:
	}
}

func TestAShortWriteWithoutErrorFailsAndStopsFurtherWrites(t *testing.T) {
	dst := &brokenShort{}
	w := queueBeforeDelivery(t, dst, "hello", "later")
	if err := w.Drain(time.Second); err != nil {
		t.Fatalf("never drained: %v", err)
	}
	if err := w.Err(); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("Err = %v, want io.ErrShortWrite", err)
	}
	if got := dst.b.String(); got != "h" {
		t.Fatalf("terminal received %q after the invalid write, want only its prefix", got)
	}
	if got := w.Written(); got != 0 {
		t.Fatalf("watermark = %d, want no completed frames", got)
	}
}

func TestAFailedWriteIsReportedAndStopsFurtherWrites(t *testing.T) {
	dst := &failing{ok: 1}
	w := queueBeforeDelivery(t, dst, "first", "second", "third")
	if err := w.Drain(time.Second); err != nil {
		t.Fatalf("failed frames never settled: %v", err)
	}

	if err := w.Err(); !errors.Is(err, errBroken) {
		t.Fatalf("Err = %v, want the write failure", err)
	}
	// A terminal that has failed a write does not recover. Continuing would produce
	// the same error over and over, and a partly-written frame after it.
	if dst.calls > 2 {
		t.Fatalf("wrote %d times, want it to have stopped at the failure", dst.calls)
	}
	if got := w.Written(); got != 1 {
		t.Fatalf("watermark = %d, want only the frame that succeeded", got)
	}
}

// refusing declines the frames it was told to and carries the rest untouched.
type refusing struct {
	b    bytes.Buffer
	deny string
}

var errUnsupported = errors.New("this frame is not something I carry")

func (r *refusing) Write(p []byte) (int, error) {
	if string(p) == r.deny {
		return 0, fmt.Errorf("%w: %w", errUnsupported, term.ErrFrameRefused)
	}
	return r.b.Write(p)
}

func TestARefusedFrameIsNotADestinationThatWentAway(t *testing.T) {
	dst := &refusing{deny: "second"}
	w := queueBeforeDelivery(t, dst, "first", "second", "third")
	if err := w.Drain(time.Second); err != nil {
		t.Fatalf("frames never settled: %v", err)
	}

	if err := w.Err(); !errors.Is(err, errUnsupported) {
		t.Fatalf("Err = %v, want the refusal", err)
	}
	if got := dst.b.String(); got != "firstthird" {
		t.Fatalf("terminal received %q, want everything but the refused frame", got)
	}
	if seq, err := w.Queue([]byte("late")); seq != 0 || !errors.Is(err, errUnsupported) {
		t.Fatalf("ordinary admission after refusal = (%d, %v), want the refusal", seq, err)
	}
	if seq, err := w.QueueControl([]byte("restore")); seq != 4 || err != nil {
		t.Fatalf("restoration after refusal = (%d, %v), want (4, nil)", seq, err)
	}
	if err := w.Drain(time.Second); err != nil {
		t.Fatal(err)
	}
	if got := dst.b.String(); got != "firstthirdrestore" {
		t.Fatalf("terminal received %q, want restoration after the accepted frames", got)
	}
	// The refused frame never reached the terminal, so the watermark may not claim
	// it did — it is what a caller waits on to know its output arrived.
	if got := w.Written(); got != 1 {
		t.Fatalf("watermark = %d, want the last frame before the refusal", got)
	}
}

func TestFailureWakesChangesWithoutAdvancingTheWatermark(t *testing.T) {
	w := newTestWriter(t, &failing{})
	if _, err := w.Queue([]byte("doomed")); err != nil {
		t.Error(err)
	}
	if err := w.Drain(time.Second); err != nil {
		t.Fatalf("failed frame never settled: %v", err)
	}
	select {
	case <-w.Changes():
	default:
		t.Fatal("write failure did not publish a writer change")
	}
	if w.Written() != 0 {
		t.Fatal("a failed frame advanced the successful-write watermark")
	}
	if err := w.Err(); !errors.Is(err, errBroken) {
		t.Fatalf("Err = %v, want the write failure", err)
	}
}

func TestFramesQueuedAfterFailureCannotEnterTheAcceptedFIFO(t *testing.T) {
	dst := &failing{}
	w := newTestWriter(t, dst)
	if _, err := w.Queue([]byte("doomed")); err != nil {
		t.Error(err)
	}
	if err := w.Drain(time.Second); err != nil {
		t.Fatalf("failed frame never settled: %v", err)
	}

	for range 100 {
		if seq, err := w.Queue([]byte("too late")); seq != 0 || !errors.Is(err, errBroken) {
			t.Fatalf("unusable destination accepted frame %d", seq)
		}
	}
	if w.Queued() != 1 {
		t.Fatal("refused admission advanced the accepted watermark")
	}
	if err := w.Drain(time.Second); err != nil {
		t.Fatalf("accepted frame did not settle: %v", err)
	}
	if dst.calls != 1 {
		t.Fatalf("terminal Write called %d times, want no calls after the first failure", dst.calls)
	}
	if err := w.Err(); !errors.Is(err, errBroken) {
		t.Fatalf("Err = %v, want original terminal failure", err)
	}
}

func TestDrainCountsFailedFramesAsAccountedFor(t *testing.T) {
	// A broken terminal must not be able to wedge a shutdown.
	w := newTestWriter(t, &failing{})
	if _, err := w.Queue([]byte("doomed")); err != nil {
		t.Error(err)
	}
	if err := w.Drain(time.Second); err != nil {
		t.Fatalf("Drain waited for a frame that had already failed: %v", err)
	}
}

func TestAPartialWriteFailsTheFrameAndStopsLaterWrites(t *testing.T) {
	dst := &partial{}
	w := queueBeforeDelivery(t, dst, "first frame", "second frame")
	if err := w.Drain(time.Second); err != nil {
		t.Fatalf("partially failed frames were not accounted for: %v", err)
	}
	if err := w.Err(); !errors.Is(err, errBroken) {
		t.Fatalf("Err = %v, want partial-write cause", err)
	}
	if got := dst.b.String(); got != "fir" {
		t.Fatalf("terminal received %q, want only the ambiguous prefix", got)
	}
	if dst.calls != 1 {
		t.Fatalf("terminal Write called %d times, want no writes after failure", dst.calls)
	}
	if got := w.Written(); got != 0 {
		t.Fatalf("written watermark = %d, want no complete frame", got)
	}
	if err := w.Close(); !errors.Is(err, errBroken) {
		t.Fatalf("Close = %v, want partial-write cause", err)
	}
}

func TestDrainGivesUpOnATerminalThatNeverAccepts(t *testing.T) {
	dst := newBlocker()
	w := newTestWriter(t, dst)
	defer dst.releaseAll()
	if _, err := w.Queue([]byte("frame")); err != nil {
		t.Error(err)
	}
	if err := w.Drain(30 * time.Millisecond); !errors.Is(err, term.ErrDrainTimeout) {
		t.Fatalf("Drain error = %v, want ErrDrainTimeout", err)
	}
}

func TestCloseReportsAbandonedFrames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dst := newBlocker()
		w := newTestWriter(t, dst)
		if _, err := w.Queue([]byte("first")); err != nil {
			t.Error(err)
		}
		if _, err := w.Queue([]byte("second")); err != nil {
			t.Error(err)
		}

		start := time.Now()
		err := w.Close()
		if err == nil {
			t.Fatal("Close hid the frames it abandoned")
		}
		if !errors.Is(err, term.ErrClosed) {
			t.Fatalf("Close error = %v, want it to be recognisable as term.ErrClosed", err)
		}
		// A write already inside the terminal cannot be interrupted, so Close returns on
		// its grace period rather than waiting for one that never comes back.
		if elapsed := time.Since(start); elapsed != term.DrainGrace {
			t.Fatalf("Close took %v, want the grace period %v", elapsed, term.DrainGrace)
		}
		if err := w.Drain(time.Millisecond); !errors.Is(err, term.ErrDrainTimeout) {
			t.Fatalf("in-flight write settled early: %v", err)
		}
		dst.releaseAll()
		testcheck.NoError(t, w.Drain(time.Second))
		if seq, known := w.WrittenNow(); known {
			t.Fatalf("abandoned frame authorized input at %d", seq)
		}
		time.Sleep(time.Millisecond)
		if seq, known := w.WrittenAt(time.Now()); known {
			t.Fatalf("abandoned frame authorized later physical input at %d", seq)
		}
		if w.Written() != 1 || !errors.Is(w.Err(), term.ErrClosed) || len(dst.writes) != 1 {
			t.Fatalf("written=%d, failure=%v, calls=%d", w.Written(), w.Err(), len(dst.writes))
		}
	})
}

func TestCloseIsIdempotent(t *testing.T) {
	w := newTestWriter(t, &recorder{})
	if _, err := w.Queue([]byte("frame")); err != nil {
		t.Error(err)
	}
	first := w.Close()
	second := w.Close()
	if first != nil || second != nil {
		t.Fatalf("Close returned %v then %v, want neither", first, second)
	}
}

func TestQueueAfterCloseIsRefusedRatherThanFatal(t *testing.T) {
	w := newTestWriter(t, &recorder{})
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// Shutting down while something still wanted to draw is ordinary, and must not
	// take the process down with it.
	seq, err := w.Queue([]byte("too late"))
	if !errors.Is(err, term.ErrClosed) {
		t.Fatal(err)
	}
	if seq != 0 {
		t.Fatal("a refused frame received an accepted sequence")
	}
	if err := w.Drain(time.Second); err != nil {
		t.Fatalf("a refused frame was never accounted for: %v", err)
	}
	if w.Err() != nil {
		t.Fatalf("late admission changed delivery outcome: %v", w.Err())
	}
}

func TestPostCloseRefusalDoesNotAbandonAcceptedFrames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dst := newBlocker()
		w := newTestWriter(t, dst)
		if _, err := w.Queue([]byte("first")); err != nil {
			t.Error(err)
		}
		lastAccepted, _ := w.Queue([]byte("second"))
		synctest.Wait()
		closed := make(chan error, 1)
		go func() { closed <- w.Close() }()
		synctest.Wait()
		if _, err := w.Queue([]byte("refused")); err == nil {
			t.Error("refused operation reported success")
		}
		dst.releaseAll()
		testcheck.NoError(t, <-closed)
		testcheck.NoError(t, w.Drain(time.Second))
		if w.Written() != lastAccepted || w.Err() != nil {
			t.Fatalf("written=%d error=%v", w.Written(), w.Err())
		}
		for _, want := range []string{"first", "second"} {
			select {
			case got := <-dst.writes:
				if string(got) != want {
					t.Fatalf("wrote %q, want %q", got, want)
				}
			default:
				t.Fatalf("accepted frame %q was abandoned", want)
			}
		}
	})
}

type closedDestination struct{ calls int }

func (d *closedDestination) Write([]byte) (int, error) {
	d.calls++
	return 0, fmt.Errorf("destination closed: %w", term.ErrClosed)
}

func TestDestinationClosureStopsLaterWrites(t *testing.T) {
	dst := &closedDestination{}
	w := queueBeforeDelivery(t, dst, "first", "second")
	testcheck.NoError(t, w.Drain(time.Second))
	if dst.calls != 1 || !errors.Is(w.Err(), term.ErrClosed) || w.Err().Error() != "destination closed: term: writer closed" {
		t.Fatalf("calls=%d error=%v", dst.calls, w.Err())
	}
}

func TestARefusedFrameCannotOvertakeABlockedWriteInDrain(t *testing.T) {
	dst := newBlocker()
	w := newTestWriter(t, dst)
	if _, err := w.Queue([]byte("blocked")); err != nil {
		t.Error(err)
	}
	if err := w.Close(); !errors.Is(err, term.ErrClosed) {
		t.Fatalf("Close error = %v, want term.ErrClosed", err)
	}
	if _,

		// Refused admission cannot settle the accepted write still inside the terminal.
		err := w.Queue([]byte("too late")); err == nil {
		t.Error("refused operation reported success")
	}
	if err := w.Drain(30 * time.Millisecond); !errors.Is(err, term.ErrDrainTimeout) {
		t.Fatalf("Drain error = %v, want ErrDrainTimeout while the older write is blocked", err)
	}

	dst.releaseAll()
	if err := w.Drain(time.Second); err != nil {
		t.Fatalf("Drain did not advance after the older write settled: %v", err)
	}
}

func TestManyProducersKeepSequenceAndWriteOrderTogether(t *testing.T) {
	// Sequence order and write order have to agree, or the watermark would release a
	// frame that has not landed.
	dst := &recorder{}
	w := newTestWriter(t, dst)
	const frames = 50
	type queued struct {
		seq  uint64
		data string
	}
	start := make(chan struct{})
	results := make(chan queued, frames)
	var wg sync.WaitGroup
	for i := range frames {
		data := fmt.Sprintf("%02d", i)
		wg.Go(func() {
			<-start
			seq, err := w.Queue([]byte(data))
			if err != nil {
				t.Error(err)
			}
			results <- queued{seq: seq, data: data}
		})
	}
	close(start)
	wg.Wait()
	close(results)
	if err := w.Drain(2 * time.Second); err != nil {
		t.Fatalf("never drained: %v", err)
	}
	if got := w.Written(); got != frames {
		t.Fatalf("watermark = %d, want %d", got, frames)
	}
	ordered := make([]string, frames)
	for result := range results {
		ordered[result.seq-1] = result.data
	}
	if got, want := dst.String(), strings.Join(ordered, ""); got != want {
		t.Fatalf("terminal received %q, want sequence order %q", got, want)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestQueueAndCloseAreSafeTogether(t *testing.T) {
	for range 100 {
		w := newTestWriter(t, &recorder{})
		start := make(chan struct{})
		var wg sync.WaitGroup
		for range 20 {
			wg.Go(func() {
				<-start
				if _, err := w.Queue([]byte("frame")); err != nil && !errors.Is(err, term.ErrClosed) {
					t.Error(err)
				}
			})
		}
		wg.Go(func() {
			<-start
			_ = w.Close()
		})
		close(start)
		wg.Wait()
		if err := w.Drain(time.Second); err != nil {
			t.Fatalf("frames queued around Close were not accounted for: %v", err)
		}
	}
}

func TestDrainDoesNotTakeTheLoopsWakeUp(t *testing.T) {
	// Two things wait for the watermark: the loop, through Changes, and Drain.
	// Changes holds one wake-up and a taken one is gone, so a Drain that waited on
	// it would leave the loop with nothing to wake on — and would do so only on a
	// machine slow enough for Drain to get there first, which is how this hid.
	synctest.Test(t, func(t *testing.T) {
		dst := newBlocker()
		w := newTestWriter(t, dst)
		seq, _ := w.Queue([]byte("frame"))

		// Wait until both the terminal write and Drain are blocked. This is the
		// ordering the fast path never takes, expressed without scheduler timing.
		drained := make(chan error, 1)
		go func() { drained <- w.Drain(2 * time.Second) }()
		synctest.Wait()
		dst.releaseAll()

		if err := <-drained; err != nil {
			t.Fatalf("never drained: %v", err)
		}
		select {
		case <-w.Changes():
		case <-time.After(time.Second):
			t.Fatal("the loop was never woken: Drain took the wake-up it was owed")
		}
		if got := w.Written(); got != seq {
			t.Fatalf("watermark = %d, want %d", got, seq)
		}
		if err := w.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
	})
}

func TestQueuedCountsWhatWasHandedOver(t *testing.T) {
	// The sequence is reserved before the goroutine can see the frame, so the count
	// already accounts for it by the time Queue returns.
	w := newTestWriter(t, &recorder{})
	if got := w.Queued(); got != 0 {
		t.Fatalf("= %d before anything was queued", got)
	}
	for i := 1; i <= 3; i++ {
		if got, _ := w.Queue([]byte("x")); got != uint64(i) {
			t.Fatalf("frame %d was given sequence %d", i, got)
		}
		if got := w.Queued(); got != uint64(i) {
			t.Fatalf("after %d frames the count is %d", i, got)
		}
	}
}

func TestRefusedAdmissionCannotCreateAnAcceptedFrame(t *testing.T) {
	w := newTestWriter(t, &recorder{})
	testcheck.NoError(t, w.Close())
	if sequence, err := w.Queue([]byte("refused")); !errors.Is(err, term.ErrClosed) || sequence != 0 || w.Queued() != 0 {
		t.Fatalf("refused frame claimed acceptance: sequence=%d queued=%d", sequence, w.Queued())
	}
	if w.Err() != nil {
		t.Fatalf("refused admission created a delivery failure: %v", w.Err())
	}
}

func TestAnIdleWriterShutdownWakesTheProgressConsumer(t *testing.T) {
	w := newTestWriter(t, io.Discard)
	testcheck.NoError(t, w.Close())
	select {
	case _, open := <-w.Changes():
		if open {
			t.Fatal("worker ended without closing its progress channel")
		}
	default:
		t.Fatal("an idle frame loop could wait forever after writer shutdown")
	}
}

func TestLateAdmissionCannotHideTheDeliveryFailureOfAnAcceptedFrame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		in, out := io.Pipe()
		defer func() { _ = out.Close() }()
		w := newTestWriter(t, out)
		if _, err := w.Queue([]byte("accepted")); err != nil {
			t.Fatal(err)
		}
		closed := make(chan error, 1)
		go func() { closed <- w.Close() }()
		synctest.Wait()
		if _, err := w.Queue([]byte("late")); !errors.Is(err, term.ErrClosed) {
			t.Fatal(err)
		}
		_ = in.CloseWithError(errBroken)
		if err := <-closed; !errors.Is(err, errBroken) {
			t.Fatalf("Close = %v, want the accepted frame's delivery error", err)
		}
		if !errors.Is(w.Err(), errBroken) {
			t.Fatalf("delivery cause = %v", w.Err())
		}
	})
}

type refusingThenBroken struct{ calls int }

func (w *refusingThenBroken) Write([]byte) (int, error) {
	w.calls++
	if w.calls == 1 {
		return 0, term.ErrFrameRefused
	}
	return 0, errBroken
}

func TestRestorationFailureSurvivesAnEarlierFrameRefusal(t *testing.T) {
	dst := &refusingThenBroken{}
	w := newTestWriter(t, dst)
	_, err := w.Queue([]byte("unsupported"))
	testcheck.NoError(t, err)
	testcheck.NoError(t, w.Drain(time.Second))
	result := w.Err()
	if !errors.Is(result, term.ErrFrameRefused) {
		t.Fatalf("missing frame refusal: %v", w.Err())
	}
	_, err = w.QueueControl([]byte("restore"))
	testcheck.NoError(t, err)
	testcheck.NoError(t, w.Drain(time.Second))
	if failure := w.Err(); !errors.Is(failure, term.ErrFrameRefused) || !errors.Is(failure, errBroken) {
		t.Errorf("refusal and failed restore = %v", failure)
	}
	if seq, lateErr := w.QueueControl([]byte("late")); seq != 0 || !errors.Is(lateErr, errBroken) {
		t.Errorf("late restoration = %d, %v", seq, lateErr)
	}
	if dst.calls != 2 || w.Written() != 0 {
		t.Errorf("destination calls=%d, written=%d", dst.calls, w.Written())
	}
	for range 2 {
		result = term.JoinDelivery(result, w.Err())
	}
	if strings.Count(result.Error(), term.ErrFrameRefused.Error()) != 1 || strings.Count(result.Error(), errBroken.Error()) != 1 {
		t.Fatalf("reported = %v", result)
	}
	independent := errors.New("client error")
	external := errors.Join(independent, w.Err())
	if !errors.Is(term.JoinDelivery(result, external), independent) {
		t.Fatal("lost an independent host error")
	}
}

type refusalError struct{ delivered bool }

func (*refusalError) Error() string { return "frame not supported" }

func (c *refusalError) Is(target error) bool {
	if c.delivered {
		panic("admission called the destination error")
	}
	return target == term.ErrFrameRefused
}

func (c *refusalError) Write(p []byte) (int, error) {
	if string(p) == "first" {
		return 0, c
	}
	return len(p), nil
}

func TestControlAdmissionDoesNotCallDestinationCode(t *testing.T) {
	dst := &refusalError{}
	w := newTestWriter(t, dst)
	_, err := w.Queue([]byte("first"))
	testcheck.NoError(t, err)
	testcheck.NoError(t, w.Drain(time.Second))
	dst.delivered = true
	_, err = w.QueueControl([]byte("restore"))
	testcheck.NoError(t, err)
	testcheck.NoError(t, w.Drain(time.Second))
}

func TestCloseAppendsAtMostOneFinalControlFrame(t *testing.T) {
	dst := &recorder{}
	w := newTestWriter(t, dst)
	_, err := w.Queue([]byte("body"))
	testcheck.NoError(t, err)
	w.CloseAdmission()
	testcheck.NoError(t, w.CloseWithFrame("leave"))
	testcheck.NoError(t, w.CloseWithFrame("again"))
	testcheck.NoError(t, w.Close())
	if got := dst.String(); got != "bodyleave" || w.Written() != 2 {
		t.Fatalf("sent %q, written=%d", got, w.Written())
	}
}

func TestRefusedFinalAdmissionStillSettlesAcceptedOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reader, out := io.Pipe()
		defer func() { _ = out.Close() }()
		w := newTestWriter(t, out)
		_, err := w.Queue([]byte("body"))
		testcheck.NoError(t, err)
		closed := make(chan error, 1)
		go func() { closed <- w.CloseWithFrame(strings.Repeat("x", 1<<20)) }()
		synctest.Wait()
		if _, err := w.QueueControl([]byte("late")); !errors.Is(err, term.ErrClosed) {
			t.Fatalf("late control = %v", err)
		}
		testcheck.NoError(t, reader.CloseWithError(errBroken))
		if err := <-closed; !errors.Is(err, errBroken) || !errors.Is(err, term.ErrPayloadTooLarge) {
			t.Fatalf("close lost admission or delivery error: %v", err)
		}
		if w.Queued() != 1 || w.Written() != 0 || !errors.Is(w.Err(), errBroken) || errors.Is(w.Err(), term.ErrPayloadTooLarge) {
			t.Fatalf("queued=%d written=%d delivery=%v", w.Queued(), w.Written(), w.Err())
		}
	})
}

type rejectedOutput struct{ last error }

func (r rejectedOutput) Write(data []byte) (int, error) {
	if string(data) == "leave" {
		return 0, fmt.Errorf("%w: %w", term.ErrFrameRefused, r.last)
	}
	return 0, fmt.Errorf("%w: %w", term.ErrFrameRefused, errUnsupported)
}

func TestFinalControlRefusalKeptAlongsideEarlierRefusal(t *testing.T) {
	restore := errors.New("terminal mode cannot be restored")
	w := newTestWriter(t, rejectedOutput{restore})
	_, err := w.Queue([]byte("first"))
	testcheck.NoError(t, err)
	testcheck.NoError(t, w.Drain(time.Second))
	earlier := w.Err()
	closed := w.CloseWithFrame("leave")
	if earlier == nil || !errors.Is(closed, earlier) || !errors.Is(closed, restore) || !errors.Is(closed, errUnsupported) {
		t.Fatalf("closure result = %v, earlier = %v", closed, earlier)
	}
	if err := w.Close(); !errors.Is(err, closed) {
		t.Fatalf("repeated close: %v", err)
	}
}
