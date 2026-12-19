package term

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"sync"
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
	mu        sync.Mutex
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

	// A drain or image waiter must not take the interface loop's notification.
	// Only allocate a broadcast when someone needs the next transition.
	advanced          chan struct{}
	queued, processed uint64
	failure           error

	completion writeHistory
	loopDone   chan struct{}
	closeOnce  sync.Once
	closeErr   error
}

// Only the worker can extend a delivery failure. A receipt already in use
// by a caller remains immutable when the final restoration also fails.
type deliveryError struct {
	previous, cause error
}

func (e *deliveryError) Error() string {
	if e.previous == nil {
		return e.cause.Error()
	}
	return e.previous.Error() + "\n" + e.cause.Error()
}

func (e *deliveryError) Unwrap() []error {
	if e.previous == nil {
		return []error{e.cause}
	}
	return []error{e.previous, e.cause}
}

// JoinDelivery adds an observation from [FrameSink.Err] to a session result.
// A later observation may include a prior refusal and a new failure while
// returning the display. Either may already have reached the session.
func JoinDelivery(result, delivery error) error {
	if result == nil {
		return delivery
	}
	if delivery == nil || errors.Is(result, delivery) {
		return result
	}
	//nolint:errorlint // Only a bare receipt can be split. A host wrapper may carry independent failures.
	if e, ok := delivery.(*deliveryError); ok && e.previous != nil && errors.Is(result, e.previous) {
		return JoinDelivery(result, e.cause)
	}
	return errors.Join(result, delivery)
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

func (b *frameBudget) admit(n int) (bool, error) {
	if n > b.maxFrameBytes {
		return false, ErrPayloadTooLarge
	}
	if b.frames >= b.maxFrames || n > b.limit-b.bytes {
		return false, nil
	}
	b.frames++
	b.bytes += n
	return true, nil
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
		queue:      fifo.Buffered[frame](min(cfg.MaxFrames, defaultMaxFrames) + controlFrameLimit),
		dst:        cfg.Destination,
		ordinary:   frameBudget{maxFrames: cfg.MaxFrames, maxFrameBytes: cfg.MaxFrameBytes, limit: cfg.MaxPendingBytes},
		control:    frameBudget{maxFrames: controlFrameLimit, maxFrameBytes: controlByteLimit, limit: controlByteLimit},
		wake:       make(chan struct{}, 1),
		changes:    make(chan struct{}, 1),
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
	// increasing nonzero sequence. Refusal returns zero. Retry ErrQueueFull
	// only while Err is nil. A failed transport may wrap the same error.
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

// MaxFrameBytes is the fixed byte limit for one ordinary frame, including
// any protocol framing. A frame that fits may still encounter backpressure
// at [Writer.Queue].
func (w *Writer) MaxFrameBytes() int { return w.ordinary.maxFrameBytes }

// Queue admits a complete frame without waiting. A refusal retains caller
// ownership and does not advance any watermark. Capacity refusal is recoverable;
// it does not become Writer.Err. Success transfers data to the writer; the caller
// must not mutate or reuse it until Written reaches the returned sequence.
func (w *Writer) Queue(data []byte) (uint64, error) { return queueResult(w.tryQueue(data, false)) }

// QueueControl is the session owner's bounded teardown path through the same FIFO.
// It remains available after CloseAdmission; it never overtakes accepted output.
func (w *Writer) QueueControl(data []byte) (uint64, error) {
	return queueResult(w.tryQueue(data, true))
}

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
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.admission != sealed {
		w.admission, w.sealCause = sealed, cause
	}
}

// Pause ordinary admission before taking the drain watermark. Otherwise another
// producer can enqueue between draining the last frame and handing off the PTY.
func (w *Writer) pauseAdmission() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.unavailable(false); err != nil {
		return err
	}
	w.admission = handedOver
	return nil
}

func (w *Writer) resumeAdmission() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.unavailable(false); err != nil {
		return err
	}
	w.admission = admitting
	return nil
}

func (w *Writer) budget(control bool) *frameBudget {
	if control {
		return &w.control
	}
	return &w.ordinary
}

// Progress can be staged across a temporary handover but never after
// permanent loss of ordinary admission.
func (w *Writer) ordinaryError() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.unavailable(false)
}

func (w *Writer) unavailable(control bool) error {
	if !control && w.admission == sealed {
		return w.sealCause
	}
	if w.failure != nil && (!control || w.closed) {
		return w.failure
	}
	if w.closed {
		return ErrClosed
	}
	return nil
}

func queueResult(seq uint64, err error) (uint64, error) {
	if seq == 0 && err == nil {
		return 0, ErrQueueFull
	}
	return seq, err
}

// A zero sequence with no error is temporary backpressure. Keep that decision
// separate from the destination's error tree: a transport may itself wrap
// ErrQueueFull even though no more frames can ever reach it.
func (w *Writer) tryQueue(data []byte, control bool) (uint64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.unavailable(control); err != nil {
		return 0, err
	}
	if !control && w.admission == handedOver {
		return 0, ErrHandoverActive
	}
	if ok, err := w.budget(control).admit(len(data)); !ok {
		return 0, err
	}
	w.push(data, control)
	w.signal()
	return w.queued, nil
}

func (w *Writer) push(data []byte, control bool) {
	w.queued++
	w.queue.Push(frame{seq: w.queued, data: data, control: control})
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
func (w *Writer) Queued() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.queued
}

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

// Err reports the first delivery failure and any later loss of the transport
// or refusal of the final control frame.
// A clean ErrFrameRefused permits restoration output until a write breaks the
// stream. Refused admissions stay with their caller.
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
	w.mu.Lock()
	target := w.queued
	if w.processed == target {
		w.mu.Unlock()
		return nil
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for w.processed < target {
		advanced := w.advanceLocked()
		w.mu.Unlock()
		select {
		case <-advanced:
			w.mu.Lock()
		case <-timer.C:
			return ErrDrainTimeout
		}
	}
	w.mu.Unlock()
	return nil
}

func (w *Writer) advanceSignal() <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.advanceLocked()
}

func (w *Writer) advanceLocked() <-chan struct{} {
	if w.advanced == nil {
		w.advanced = make(chan struct{})
	}
	return w.advanced
}

// Close ends admission and reports delivery and shutdown failures.
// It is equivalent to CloseWithFrame("").
func (w *Writer) Close() error { return w.CloseWithFrame("") }

// CloseWithFrame appends a nonempty final control sequence and closes admission
// in the same FIFO transition. The first close chooses the sequence. Even if
// it cannot fit, the writer still closes and reports the admission error.
//
// After DrainGrace, CloseWithFrame abandons the backlog and returns ErrClosed
// without waiting for a blocked Write. That write still owns its buffer until
// the worker returns. Err can report its eventual failure.
func (w *Writer) CloseWithFrame(final string) error {
	w.closeOnce.Do(func() {
		w.closeErr = JoinDelivery(w.stop(final), w.Err())
	})
	return w.closeErr
}

// stop is owned by CloseWithFrame or the enclosing terminal's Close.
// A terminal must wait for its descriptor to return before joining delivery.
func (w *Writer) stop(final string) error {
	w.mu.Lock()
	var admissionErr error
	if !w.closed && final != "" {
		if ok, err := w.control.admit(len(final)); ok {
			w.push([]byte(final), true)
		} else {
			_, admissionErr = queueResult(0, err)
		}
	}
	w.closed = true
	w.mu.Unlock()
	w.signal()

	var timeout error
	select {
	case <-w.loopDone:
	case <-time.After(DrainGrace):
		w.mu.Lock()
		pending := w.queued - w.processed
		w.queue.Clear()
		w.mu.Unlock()
		if pending != 0 {
			timeout = fmt.Errorf("term: %d unsettled frame(s): %w", pending, ErrClosed)
		} else {
			<-w.loopDone
		}
	}
	return errors.Join(admissionErr, timeout)
}

func (w *Writer) run() {
	// Goexit unwinds the worker without returning from the destination.
	cause := errWriteInterrupted
	defer func() { w.end(cause) }()
	for {
		f, ok := w.next()
		if !ok {
			cause = nil
			return
		}
		w.completion.begin(f.seq, time.Now())
		refused, err := w.writeFrame(f)
		if err != nil && !refused {
			cause = err
			return
		}
		w.mu.Lock()
		w.budget(f.control).settle(len(f.data))
		finalControl := f.control && w.closed && f.seq == w.queued
		if err != nil && (w.failure == nil || finalControl) {
			w.recordFailure(err)
		}
		w.settled(f.seq)
		w.mu.Unlock()
	}
}

func (w *Writer) recordFailure(err error) {
	next := &deliveryError{cause: err}
	if w.failure != nil {
		next = &deliveryError{previous: w.failure, cause: next}
	}
	w.failure = next
}

// Only the worker can release the in-flight frame. Its exit settles the entire
// suffix, including any backlog discarded by a timed-out close.
func (w *Writer) end(cause error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	w.dst = nil
	w.queue.Clear()
	w.ordinary.frames, w.ordinary.bytes, w.control.frames, w.control.bytes = 0, 0, 0, 0
	if w.processed < w.queued {
		if cause != nil {
			w.recordFailure(cause)
		} else if w.failure == nil {
			// A late in-flight success cannot establish display readiness
			// through the first frame abandoned behind it.
			w.completion.begin(w.processed+1, time.Now())
			w.failure = ErrClosed
		}
		w.settled(w.queued)
	}
	close(w.changes)
	close(w.loopDone)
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
	if len(f.data) != 0 {
		if dst, ok := w.dst.(interface {
			writeFrame(f frame, history *writeHistory) error
		}); ok {
			return false, dst.writeFrame(f, &w.completion)
		}
		n, err := w.dst.Write(f.data)
		if err != nil {
			return n == 0 && errors.Is(err, ErrFrameRefused), err
		}
		if n != len(f.data) {
			return false, io.ErrShortWrite
		}
	}
	w.completion.complete(f.seq, time.Now())
	return false, nil
}

func (w *Writer) next() (frame, bool) {
	for {
		w.mu.Lock()
		if f, ok := w.queue.Pop(); ok {
			w.mu.Unlock()
			return f, true
		}
		closed := w.closed
		w.mu.Unlock()
		if closed {
			return frame{}, false
		}
		<-w.wake
	}
}

// Publish the coalesced change before releasing any Drain waiter. A successful
// drain must not leave the last notification in flight.
func (w *Writer) settled(seq uint64) {
	select {
	case w.changes <- struct{}{}:
	default:
	}
	w.processed = seq
	if w.advanced != nil {
		close(w.advanced)
		w.advanced = nil
	}
}
