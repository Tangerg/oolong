package term

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Tangerg/oolong/ui/internal/fifo"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// ErrClosed marks refused admission after a clean close, or an accepted frame
// abandoned when the shutdown grace period ran out. When a terminal write caused
// the transition, [Writer.Err] preserves that original failure.
var (
	ErrClosed          = errors.New("term: writer closed")
	ErrQueueFull       = errors.New("term: writer queue is full")
	ErrPayloadTooLarge = errors.New("term: frame exceeds writer payload limit")
)

// WriterConfig bounds both queued and currently written data. Zero budgets use
// finite defaults; teardown retains separate capacity in the same FIFO.
type WriterConfig struct {
	Destination     io.Writer
	MaxFrames       int
	MaxFrameBytes   int
	MaxPendingBytes int
	// CompletionHistory bounds timestamp evidence for buffered input. Once
	// evicted, an earlier timestamp cannot be reinterpreted using newer output.
	CompletionHistory int
}

// ErrDrainTimeout means accepted frames did not settle before their caller's
// deadline. The caller still owns the display: handing it elsewhere would let a
// late frame arrive in the next owner's output.
var ErrDrainTimeout = errors.New("term: writer did not drain")

// ErrFrameRefused is how a destination says it declined a frame rather than failed
// to write one: none of the frame was written, and the next one can still go out. A
// destination wraps it in whatever says why.
//
// Any other error means the destination is gone, and everything queued behind it is
// abandoned — a stream that has taken half a frame cannot be resumed. Both are
// reported by [Writer.Err]. A nonzero write count with this error is a partial
// write, never a clean refusal. Either is a reason to stop, because the display no
// longer shows what the program believes it drew; only one of them also stops the
// sequences that give the terminal back.
var ErrFrameRefused = errors.New("term: destination refused the frame")

var errWriteInterrupted = errors.New("term: destination write interrupted; writer ended")

// DrainGrace bounds shutdown when the destination stops accepting bytes.
// Writer.Close, pending image settlement, and handover drains share this budget.
const DrainGrace = 250 * time.Millisecond

const (
	defaultMaxFrames         = 64
	defaultMaxFrameBytes     = 16 << 20
	defaultMaxPendingBytes   = 32 << 20
	defaultCompletionHistory = 64
	controlFrameLimit        = 4
	controlByteLimit         = 64 << 10
)

// Writer keeps blocking terminal I/O off producer goroutines. Admission assigns
// sequences in FIFO order under one owner; completion uses a watermark signaled
// by Changes. Methods are concurrency-safe. A Writer must not be copied after
// construction. Abnormal worker exits end admission, settle all accepted frames
// and report an interrupted write.
type Writer struct {
	dst io.Writer

	// Admission is nonblocking and charges queued plus in-flight bytes. Control
	// output has separate reserved capacity but shares FIFO wire order.
	queueMu   sync.Mutex
	queue     fifo.Queue[frame]
	wake      chan struct{}
	closed    bool
	admission admission
	sealCause error
	ordinary  frameBudget
	control   frameBudget

	// changes holds at most one pending wake-up: a consumer that has not yet noticed
	// the last advance does not need to be told twice. It has exactly one consumer,
	// and a wake-up taken from it is gone.
	changes chan struct{}

	// Drain needs a broadcast distinct from the single-consumer changes
	// channel; sharing that channel would steal the UI owner's wakeup.
	advanceMu sync.Mutex
	advanced  chan struct{}

	queued     atomic.Uint64
	completion writeHistory
	processed  atomic.Uint64

	// discarding tells the write goroutine to fail queued frames instead of writing
	// them once the grace period has passed. A write already in dst cannot be
	// interrupted, but everything still in the FIFO can be abandoned deterministically.
	discarding atomic.Bool

	mu      sync.Mutex
	failure error

	loopDone  chan struct{}
	closeOnce sync.Once
	closeErr  error
}

type frame struct {
	seq     uint64
	data    []byte
	control bool
}

// frameBudget charges admitted frames until the worker settles them. A frame
// larger than maxFrameBytes can never fit; one that does not fit now may later.
type frameBudget struct {
	frames, bytes                   int
	maxFrames, maxFrameBytes, limit int
}

func (b *frameBudget) admit(n int) error {
	if n > b.maxFrameBytes {
		return ErrPayloadTooLarge
	}
	if b.frames >= b.maxFrames || n > b.limit-b.bytes {
		return ErrQueueFull
	}
	b.frames++
	b.bytes += n
	return nil
}

func (b *frameBudget) settle(n int) {
	b.frames--
	b.bytes -= n
}

// NewWriter starts a writer over cfg.Destination. The caller ends it with [Writer.Close].
// Negative budgets or a frame limit exceeding the pending byte limit panic.
//
// A nil destination is a programmer error and panics here. A writer accepts frames
// from the goroutine that draws them and writes on one of its own, so a nil surfaced
// on first use would report the fault on that second goroutine, in a stack that no
// longer names whoever failed to open the terminal.
func NewWriter(cfg WriterConfig) *Writer {
	if cfg.MaxFrames < 0 || cfg.MaxFrameBytes < 0 || cfg.MaxPendingBytes < 0 || cfg.CompletionHistory < 0 {
		panic("term: negative writer budget")
	}
	cfg.MaxFrames = cmp.Or(cfg.MaxFrames, defaultMaxFrames)
	cfg.MaxFrameBytes = cmp.Or(cfg.MaxFrameBytes, defaultMaxFrameBytes)
	cfg.MaxPendingBytes = cmp.Or(cfg.MaxPendingBytes, defaultMaxPendingBytes)
	cfg.CompletionHistory = cmp.Or(cfg.CompletionHistory, defaultCompletionHistory)
	if cfg.MaxFrameBytes > cfg.MaxPendingBytes {
		panic("term: frame limit exceeds pending byte limit")
	}
	if identity.IsNil(cfg.Destination) {
		panic("term: nil writer")
	}
	w := &Writer{
		dst:        cfg.Destination,
		ordinary:   frameBudget{maxFrames: cfg.MaxFrames, maxFrameBytes: cfg.MaxFrameBytes, limit: cfg.MaxPendingBytes},
		control:    frameBudget{maxFrames: controlFrameLimit, maxFrameBytes: controlByteLimit, limit: controlByteLimit},
		wake:       make(chan struct{}, 1),
		changes:    make(chan struct{}, 1),
		advanced:   make(chan struct{}),
		loopDone:   make(chan struct{}),
		completion: writeHistory{opened: time.Now(), limit: cfg.CompletionHistory},
	}
	go w.run()
	return w
}

// FrameSink admits ordinary frames in FIFO order. Its methods are safe for
// concurrent use. Session control and teardown belong to the writer owner.
type FrameSink interface {
	// Queue transfers the slice only on success and returns a strictly
	// increasing nonzero sequence. Refusal returns zero. ErrQueueFull is
	// transient and leaves Err unchanged.
	Queue(data []byte) (uint64, error)
	// Changes returns one stable, single-consumer channel. Notifications
	// coalesce. Read Written and Err again after a receive. Closure is final.
	Changes() <-chan struct{}
	Written() uint64
	// WrittenAt proves the completed prefix at an input arrival on the same
	// process clock. Return false during a write, at an ambiguous boundary,
	// after transport failure, or outside the provable history.
	WrittenAt(at time.Time) (uint64, bool)
	Err() error
	// Drain waits for the frames accepted before the call to settle.
	Drain(timeout time.Duration) error
}

type framePort struct{ FrameSink }

// Frames returns the ordinary producer capability, including across handovers.
func (w *Writer) Frames() FrameSink { return framePort{w} }

// Queue admits a complete frame without waiting. A refusal retains caller
// ownership and does not advance any watermark. Capacity refusal is recoverable;
// it does not become Writer.Err. Success transfers data to the writer; the caller
// must not mutate or reuse it until Written reaches the returned sequence.
func (w *Writer) Queue(data []byte) (uint64, error) { return w.enqueue(data, false) }

// QueueControl is the session owner's bounded teardown path through the same FIFO.
// It remains available after CloseAdmission; it never overtakes accepted output.
func (w *Writer) QueueControl(data []byte) (uint64, error) { return w.enqueue(data, true) }

// admission is whether ordinary frames are accepted. A handover pauses it and
// gives it back; a seal is permanent, and its cause is what every later refusal
// reports. QueueControl is not subject to it.
type admission uint8

const (
	admitting admission = iota
	handedOver
	sealed
)

// CloseAdmission refuses ordinary data while preserving accepted frames and
// the reserved QueueControl path needed to restore terminal modes.
func (w *Writer) CloseAdmission() { w.seal(ErrClosed) }

// seal ends ordinary admission for good. The first cause is kept: it is the one
// that explains why the display stopped accepting frames.
func (w *Writer) seal(cause error) {
	w.queueMu.Lock()
	defer w.queueMu.Unlock()
	if w.admission != sealed {
		w.admission, w.sealCause = sealed, cause
	}
}

// Pause ordinary admission before taking the drain watermark. Otherwise another
// producer can enqueue between draining the last frame and handing off the PTY.
func (w *Writer) pauseAdmission() error {
	w.queueMu.Lock()
	defer w.queueMu.Unlock()
	if w.admission == sealed {
		return w.sealCause
	}
	w.admission = handedOver
	return nil
}

func (w *Writer) resumeAdmission() {
	w.queueMu.Lock()
	defer w.queueMu.Unlock()
	if w.admission == handedOver {
		w.admission = admitting
	}
}

// fits reports whether one frame of n bytes is within the per-frame budget,
// which is fixed at construction.
func (w *Writer) fits(n int) bool { return n <= w.ordinary.maxFrameBytes }

func (w *Writer) budget(control bool) *frameBudget {
	if control {
		return &w.control
	}
	return &w.ordinary
}

func (w *Writer) refusal() error {
	switch w.admission {
	case handedOver:
		return ErrHandoverActive
	case sealed:
		return w.sealCause
	default:
		return nil
	}
}

func (w *Writer) enqueue(data []byte, control bool) (uint64, error) {
	w.queueMu.Lock()
	defer w.queueMu.Unlock()
	if err := w.refusal(); !control && err != nil {
		return 0, err
	}
	if w.closed || w.discarding.Load() {
		if err := w.Err(); err != nil {
			return 0, err
		}
		return 0, ErrClosed
	}
	if err := w.Err(); err != nil && (!control || (!errors.Is(err, ErrFrameRefused) && !errors.Is(err, ErrClosed))) {
		return 0, err
	}
	if err := w.budget(control).admit(len(data)); err != nil {
		return 0, err
	}
	seq := w.queued.Add(1)
	w.queue.Push(frame{seq: seq, data: data, control: control})
	w.signal()
	return seq, nil
}

func (w *Writer) release(f frame) {
	w.queueMu.Lock()
	w.budget(f.control).settle(len(f.data))
	w.queueMu.Unlock()
}

func (w *Writer) signal() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Changes is the stable, single-consumer notification channel for writer state. A
// receive means [Writer.Written] or [Writer.Err] may have changed; several changes
// coalesce into one wake-up, so the current values must always be read from the writer.
// The channel closes when the worker has settled its last frame.
func (w *Writer) Changes() <-chan struct{} { return w.changes }

// Queued is the highest accepted sequence. Refused admission does not advance it.
func (w *Writer) Queued() uint64 { return w.queued.Load() }

// Written is the highest sequence in the unbroken run of frames that reached the
// terminal. A refused or failed frame stops it there, whatever is written afterwards:
// it is what a caller waits on to know its output arrived, and a later frame cannot
// vouch for an earlier one that never did.
func (w *Writer) Written() uint64 { return w.completion.latest() }

// WrittenAt proves the completed FIFO prefix at at, using the same process clock
// as time.Now. It returns false during a write, after a failed write, before this
// writer existed, for future timestamps, or when the required history was evicted.
// A timestamp equal to creation or a write boundary cannot prove causal order.
// Completion is transport evidence, not proof of physical terminal presentation.
func (w *Writer) WrittenAt(at time.Time) (uint64, bool) {
	return w.completion.at(at, time.Now())
}

// WrittenNow observes a complete prefix at this call, even when the process clock
// has not advanced since its completion. It refuses in-flight or failed delivery.
// Synthetic input can use this causal observation; buffered physical input must
// use WrittenAt to preserve its earlier arrival instead.
func (w *Writer) WrittenNow() (uint64, bool) { return w.completion.now() }

// Err preserves the first delivery failure; admission refusals stay with
// their Queue caller. A clean ErrFrameRefused still permits later restoration
// output, while a broken write ends the stream.
func (w *Writer) Err() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.failure
}

// Drain waits until every frame queued so far has been written or failed, or
// until the timeout passes.
//
// It is what to call before handing the terminal to another program, so that
// program does not find half a frame in front of it. A failed frame counts as
// drained: a broken terminal must not be able to wedge a shutdown.
//
// It takes nothing from [Writer.Changes]. Waiting here must not cost its consumer a
// wake-up it is owed, which is what the broadcast channel is for.
func (w *Writer) Drain(timeout time.Duration) error {
	if !w.drain(w.queued.Load(), timeout) {
		return ErrDrainTimeout
	}
	return nil
}

func (w *Writer) advanceSignal() <-chan struct{} {
	w.advanceMu.Lock()
	defer w.advanceMu.Unlock()
	return w.advanced
}

func (w *Writer) drain(target uint64, timeout time.Duration) bool {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		// The channel is taken before the watermark is read, so that an advance
		// landing between the two closes a channel this is about to wait on rather
		// than one it has already let go of.
		advanced := w.advanceSignal()

		if w.processed.Load() >= target {
			return true
		}
		select {
		case <-advanced:
		case <-w.loopDone:
			return w.processed.Load() >= target
		case <-deadline.C:
			return false
		}
	}
}

// Close drains what it can, stops the goroutine and reports whether anything had
// to be abandoned. It is idempotent.
//
// A write already inside the terminal cannot be interrupted. When the grace period
// ends with one outstanding, Close returns without waiting for the goroutine: it
// finishes on its own, discarding what is left rather than writing it.
func (w *Writer) Close() error {
	w.closeOnce.Do(func() {
		// Closing the admission edge and taking its watermark are one transition.
		// Otherwise a producer can append after Drain's snapshot and have its frame
		// abandoned by a Close that still reports success.
		w.queueMu.Lock()
		w.closed = true
		target := w.queued.Load()
		w.queueMu.Unlock()
		w.signal()

		drained := w.drain(target, DrainGrace)
		if drained {
			<-w.loopDone
		} else {
			w.discarding.Store(true)
			w.signal()
			w.closeErr = fmt.Errorf("term: %d frame(s) never reached the terminal: %w",
				target-min(target, w.Written()), ErrClosed)
		}
	})
	return w.closeErr
}

func (w *Writer) run() {
	completed := false
	defer func() {
		if !completed {
			// An unwound destination cannot return a receipt for the in-flight frame.
			// End admission and settle the entire accepted prefix under the same owner.
			w.queueMu.Lock()
			w.closed = true
			w.queue.Clear()
			w.ordinary.frames, w.ordinary.bytes, w.control.frames, w.control.bytes = 0, 0, 0, 0
			w.finish(w.queued.Load(), errWriteInterrupted, false)
			w.queueMu.Unlock()
		}
		// The goroutine is the only reader of dst. Releasing it before publishing
		// loopDone means a closed Writer cannot retain the terminal transport, while a
		// timed-out Close never clears a writer still inside its Write method.
		w.dst = nil
		close(w.changes)
		close(w.loopDone)
	}()
	for {
		f, ok := w.next()
		if !ok {
			completed = true
			return
		}
		err, refused := ErrClosed, false
		w.completion.begin(f.seq, time.Now())
		if !w.discarding.Load() {
			refused, err = w.writeFrame(f)
		}
		w.release(f)
		w.finish(f.seq, err, refused)
	}
}

// Only a normal, zero-byte refusal leaves a usable stream. A panic or a
// contradictory positive byte count can leave an escape sequence half written.
func (w *Writer) writeFrame(f frame) (refused bool, err error) {
	defer func() {
		if v := recover(); v != nil {
			cause, ok := v.(error)
			if !ok {
				cause = fmt.Errorf("panic: %v", v)
			}
			err = errors.Join(errWriteInterrupted, cause)
		}
	}()
	if dst, ok := w.dst.(interface {
		writeFrame(f frame, history *writeHistory) error
	}); ok && len(f.data) != 0 {
		return false, dst.writeFrame(f, &w.completion)
	}
	n, err := io.Copy(w.dst, bytes.NewReader(f.data))
	if err == nil {
		w.completion.complete(f.seq, time.Now())
	}
	return n == 0 && errors.Is(err, ErrFrameRefused), err
}

// next waits for the next frame. Once closed, it drains the FIFO before stopping.
// If the grace period expires, Close turns on discarding and the remaining frames
// are accounted for without being written.
func (w *Writer) next() (frame, bool) {
	for {
		w.queueMu.Lock()
		if f, ok := w.queue.Pop(); ok {
			w.queueMu.Unlock()
			return f, true
		}
		closed := w.closed
		w.queueMu.Unlock()
		if closed {
			return frame{}, false
		}
		<-w.wake
	}
}

func (w *Writer) finish(seq uint64, err error, refused bool) {
	w.recordFailure(err)
	if err != nil && !refused {
		// Refusal must preserve this cause, and Drain cannot settle this frame before
		// admission knows the destination is unusable.
		w.discarding.Store(true)
	}
	// Only the FIFO worker completes accepted frames. A refused admission has no
	// sequence, so it cannot overtake an older write or require out-of-order settlement.
	// Queue the notification before the watermark so Drain cannot return while that
	// notification is still owed; publish the watermark before waking its waiters.
	w.signalChange()
	w.processed.Store(seq)
	w.advanceMu.Lock()
	settled := w.advanced
	w.advanced = make(chan struct{})
	w.advanceMu.Unlock()
	close(settled)
}

func (w *Writer) recordFailure(err error) {
	if err != nil {
		w.mu.Lock()
		if w.failure == nil {
			w.failure = err
		}
		w.mu.Unlock()
	}
}

func (w *Writer) signalChange() {
	select {
	case w.changes <- struct{}{}:
	default:
	}
}
