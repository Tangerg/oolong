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

// ErrClosed also reports accepted frames that had to be dropped at the end.
var (
	ErrClosed          = errors.New("term: writer closed")
	ErrQueueFull       = errors.New("term: writer queue is full")
	ErrPayloadTooLarge = errors.New("term: frame exceeds writer payload limit")
)

// WriterConfig limits the data that is queued or being written. A zero field uses the
// default.
type WriterConfig struct {
	Destination     io.Writer
	MaxFrames       int
	MaxFrameBytes   int
	MaxPendingBytes int
	// CompletionHistory is how many frames back [Writer.WrittenAt] can look.
	CompletionHistory int
}

// ErrDrainTimeout reports frames that were still not written at the deadline. The
// terminal must not go to another program then, which a late frame could reach.
var ErrDrainTimeout = errors.New("term: writer did not drain")

// ErrFrameRefused is for a destination to wrap when it declines a frame without writing
// any of it. The writer then goes on with the next frame. After any other error, or a
// partial write, it drops everything queued, because half a frame can leave the terminal
// inside a sequence. [Writer.Err] reports both.
var ErrFrameRefused = errors.New("term: destination refused the frame")

var errWriteInterrupted = errors.New("term: destination write interrupted; writer ended")

// DrainGrace is how long shutdown, a handover and image cleanup wait for the terminal.
const DrainGrace = 250 * time.Millisecond

const (
	defaultMaxFrames         = 64
	defaultMaxFrameBytes     = 16 << 20
	defaultMaxPendingBytes   = 32 << 20
	defaultCompletionHistory = 64
	controlFrameLimit        = 4
	controlByteLimit         = 64 << 10
)

// Writer writes frames in order on a goroutine of its own. Its methods are safe for
// concurrent use. If the destination panics or ends the goroutine, the writer stops and
// reports that. A Writer must not be copied.
type Writer struct {
	dst io.Writer

	// Both budgets include the frame being written. Control output has its own, so that the
	// terminal can be restored while the queue is full.
	mu        sync.Mutex
	queue     fifo.Queue[frame]
	wake      chan struct{}
	closed    bool
	admission admission
	sealCause error
	ordinary  frameBudget
	control   frameBudget

	// changes holds at most one signal and has one consumer.
	changes chan struct{}

	// advanced is closed on the next progress. It is separate, so that a drain does not take
	// the signal meant for the consumer of changes.
	advanced          chan struct{}
	queued, processed uint64
	failure           error

	completion writeHistory
	loopDone   chan struct{}
	closeOnce  sync.Once
	closeErr   error
}

// deliveryError never changes once it is returned. A later failure wraps it.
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

// JoinDelivery adds a delivery error from [FrameSink.Err] to result, without repeating
// what result already contains.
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

// frameBudget counts frames until they are settled. admit returns false without an error
// for a frame that may fit later.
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

// NewWriter starts a writer, which the caller ends with [Writer.Close]. It panics for a
// nil destination, a negative limit, or a frame limit above the pending limit.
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

// FrameSink takes frames in order. Its methods are safe for concurrent use.
type FrameSink interface {
	// Queue takes over data and returns its sequence number, which is never zero. After an
	// error data stays with the caller. [ErrQueueFull] is worth a retry only while Err is
	// nil.
	Queue(data []byte) (uint64, error)
	// Changes signals that Written or Err may have changed. Signals merge, so read both
	// again. The channel has one consumer and closes when the writer ends.
	Changes() <-chan struct{}
	Written() uint64
	// WrittenAt tells how far the output had come at a time of this process's clock: every
	// frame up to written was complete, and nothing after begun had been started. They
	// differ during a write. known is false after a failure and too far back.
	WrittenAt(at time.Time) (written, begun uint64, known bool)
	Err() error
	// Drain waits until the frames queued before the call are written or have failed.
	Drain(timeout time.Duration) error
}

type framePort struct{ FrameSink }

// Frames returns the writer without its control methods.
func (w *Writer) Frames() FrameSink { return framePort{w} }

// MaxFrameBytes is the largest frame that [Writer.Queue] accepts.
func (w *Writer) MaxFrameBytes() int { return w.ordinary.maxFrameBytes }

// Queue adds a frame without waiting. On success the caller must not change data before
// Written reaches the returned number. [ErrQueueFull] is temporary and does not show up in
// Err.
func (w *Writer) Queue(data []byte) (uint64, error) { return queueResult(w.tryQueue(data, false)) }

// QueueControl adds a frame from a reserved budget, also after [Writer.CloseAdmission]. It
// does not overtake earlier frames.
func (w *Writer) QueueControl(data []byte) (uint64, error) {
	return queueResult(w.tryQueue(data, true))
}

// admission applies to ordinary frames only. A handover pauses it, and a seal is final.
type admission uint8

const (
	admitting admission = iota
	handedOver
	sealed
)

// CloseAdmission refuses further frames from Queue. Accepted frames are still written, and
// [Writer.QueueControl] still works.
func (w *Writer) CloseAdmission() { w.seal(ErrClosed) }

// seal keeps the first cause, which later calls to Queue return.
func (w *Writer) seal(cause error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.admission != sealed {
		w.admission, w.sealCause = sealed, cause
	}
}

// pauseAdmission comes before a drain, or another goroutine could queue a frame after it.
func (w *Writer) pauseAdmission() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.unavailableLocked(false); err != nil {
		return err
	}
	w.admission = handedOver
	return nil
}

func (w *Writer) resumeAdmission() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.unavailableLocked(false); err != nil {
		return err
	}
	w.admission = admitting
	return nil
}

func (w *Writer) budgetLocked(control bool) *frameBudget {
	if control {
		return &w.control
	}
	return &w.ordinary
}

// ordinaryError ignores a handover, which is only temporary.
func (w *Writer) ordinaryError() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.unavailableLocked(false)
}

func (w *Writer) unavailableLocked(control bool) error {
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

// tryQueue returns zero without an error if the queue is full. ErrQueueFull would be
// ambiguous here, because an error of the destination may wrap it.
func (w *Writer) tryQueue(data []byte, control bool) (uint64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.unavailableLocked(control); err != nil {
		return 0, err
	}
	if !control && w.admission == handedOver {
		return 0, ErrHandoverActive
	}
	if ok, err := w.budgetLocked(control).admit(len(data)); !ok {
		return 0, err
	}
	w.pushLocked(data, control)
	w.signal()
	return w.queued, nil
}

func (w *Writer) pushLocked(data []byte, control bool) {
	w.queued++
	w.queue.Push(frame{seq: w.queued, data: data, control: control})
}

func (w *Writer) signal() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Changes signals that [Writer.Written] or [Writer.Err] may have changed. Signals merge, so
// read both again. The channel has one consumer and closes when the writer ends.
func (w *Writer) Changes() <-chan struct{} { return w.changes }

// Queued returns the number of the last accepted frame.
func (w *Writer) Queued() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.queued
}

// Written returns the number of the last frame that arrived with all the frames before it.
// A frame written after a failed one does not count.
func (w *Writer) Written() uint64 { return w.completion.latest() }

// WrittenAt tells how far the output had come at a time of this process's clock: every frame
// up to written was complete, and nothing after begun had been started. They differ during a
// write and at the instant of its start or end. known is false after a lost frame, before
// the writer existed, in the future, and further back than CompletionHistory. The terminal
// may show a frame later than that.
func (w *Writer) WrittenAt(at time.Time) (written, begun uint64, known bool) {
	return w.completion.at(at, time.Now())
}

// WrittenNow returns the last frame if no write is under way and none was lost. It suits
// input that did not come from the terminal. Input that waited in a buffer needs
// [Writer.WrittenAt] with the time of its arrival.
func (w *Writer) WrittenNow() (uint64, bool) { return w.completion.now() }

// Err returns the first delivery failure, joined with a later loss of the destination. A
// frame that Queue refused is not a failure.
func (w *Writer) Err() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.failure
}

// Drain waits until every frame queued so far is written or has failed. After timeout it
// returns [ErrDrainTimeout]. It takes nothing from [Writer.Changes].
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

// Close is [Writer.CloseWithFrame] without a final frame.
func (w *Writer) Close() error { return w.CloseWithFrame("") }

// CloseWithFrame queues final, unless it is empty, as the last frame and closes the
// writer. The first close decides the frame. After [DrainGrace] the remaining frames are
// dropped and the error matches [ErrClosed]. A write that is still blocked then may end
// later.
func (w *Writer) CloseWithFrame(final string) error {
	w.closeOnce.Do(func() {
		w.closeErr = JoinDelivery(w.stop(final), w.Err())
	})
	return w.closeErr
}

// stop does not wait for a blocked write. A terminal has to wait for loopDone before it
// restores the descriptor.
func (w *Writer) stop(final string) error {
	w.mu.Lock()
	var admissionErr error
	if !w.closed && final != "" {
		if ok, err := w.control.admit(len(final)); ok {
			w.pushLocked([]byte(final), true)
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
	// The destination may end the goroutine with [runtime.Goexit].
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
		w.budgetLocked(f.control).settle(len(f.data))
		finalControl := f.control && w.closed && f.seq == w.queued
		if err != nil && (w.failure == nil || finalControl) {
			w.recordFailureLocked(err)
		}
		w.settledLocked(f.seq)
		w.mu.Unlock()
	}
}

func (w *Writer) recordFailureLocked(err error) {
	w.completion.fail(time.Now())
	next := &deliveryError{cause: err}
	if w.failure != nil {
		next = &deliveryError{previous: w.failure, cause: next}
	}
	w.failure = next
}

// end settles every frame that is left, including those that a timed-out close dropped.
func (w *Writer) end(cause error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	w.dst = nil
	w.queue.Clear()
	w.ordinary.frames, w.ordinary.bytes, w.control.frames, w.control.bytes = 0, 0, 0, 0
	if w.processed < w.queued {
		if cause != nil {
			w.recordFailureLocked(cause)
		} else if w.failure == nil {
			// A write that ended late must not vouch for the frames dropped after it.
			w.completion.fail(time.Now())
			w.failure = ErrClosed
		}
		w.settledLocked(w.queued)
	}
	close(w.changes)
	close(w.loopDone)
}

// writeFrame treats only ErrFrameRefused with zero bytes as a refusal. A panic or a
// partial write can leave an escape sequence half written.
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

// settledLocked signals changes before it releases a Drain, so that the signal is there when
// Drain returns.
func (w *Writer) settledLocked(seq uint64) {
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
