package term

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	xterm "golang.org/x/term"
)

// ErrHandoverActive reports that the terminal is already handed over.
var ErrHandoverActive = errors.New("term: terminal handover already active")

// parkGrace bounds the wait for the reader. It cannot stop if it waits for the UI
// goroutine to take its events while that goroutine is in Hand.
const parkGrace = 100 * time.Millisecond

// handover stops the only reader before a child may read. A flag checked between
// reads would let one more read steal a keystroke.
type handover struct {
	mu sync.Mutex
	// resume is closed when the handover ends, and nil when there is none.
	resume chan struct{}
	// parked is closed by the reader once it has stopped. It exists only after all
	// replies of the terminal have arrived.
	parked chan struct{}
}

// hold claims the handover. Reading goes on until pause, because replies may still
// arrive.
func (h *handover) hold() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.resume != nil {
		return false
	}
	h.resume = make(chan struct{})
	return true
}

func (h *handover) pause() <-chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.parked = make(chan struct{})
	return h.parked
}

func (h *handover) release() {
	h.mu.Lock()
	resume := h.resume
	h.resume, h.parked = nil, nil
	h.mu.Unlock()
	if resume != nil {
		close(resume)
	}
}

// park blocks the reader while the terminal is handed over, at most until the session
// ends.
func (h *handover) park(stop <-chan struct{}) {
	h.mu.Lock()
	resume, parked := h.resume, h.parked
	h.mu.Unlock()

	if parked == nil {
		return
	}
	close(parked)
	select {
	case <-resume:
	case <-stop:
	}
}

// Hand gives the terminal to run, such as a child process, and takes it back when run
// returns or panics. No other goroutine may write to the terminal meanwhile. When Hand
// returns, the screen has to be repainted, images have to be sent again, and pending
// clipboard reads have failed.
//
// prepare may be nil. It runs first, while the interface is still active. If prepare
// fails, run does not start, and neither does it for these errors:
//   - [ErrClosed] after Close
//   - [ErrHandoverActive] during another Hand
//   - [errors.ErrUnsupported] if reading cannot be interrupted
//   - [os.ErrDeadlineExceeded] if the reader does not stop in time
//   - [ErrImageCleanupIncomplete] if the terminal does not answer image requests
func (t *Terminal) Hand(prepare, run func() error) (err error) {
	if run == nil {
		return nil
	}
	if t.stopped() {
		return ErrClosed
	}
	if !t.inputReader.interruptible() {
		return fmt.Errorf("term: hand the terminal over: %w", errors.ErrUnsupported)
	}
	if !t.handed.hold() {
		return ErrHandoverActive
	}
	defer t.handed.release()
	if prepare != nil {
		if prepareErr := prepare(); prepareErr != nil {
			return prepareErr
		}
	}
	if t.stopped() {
		return ErrClosed
	}
	if releaseErr := t.release(); releaseErr != nil {
		return releaseErr
	}
	// If run panics, the panic goes on once the terminal is back.
	defer func() { err = errors.Join(err, t.resume()) }()
	return run()
}

func (t *Terminal) release() error {
	// Keepalives are output too, so they stop before the drain.
	t.task.pause()
	if err := t.writer.pauseAdmission(); err != nil {
		return err
	}
	// A late frame would end up on the child's screen.
	if err := errors.Join(t.writer.Drain(DrainGrace), t.writer.Err()); err != nil {
		return t.resumeOutput(fmt.Errorf("term: drain before handover: %w", err))
	}
	if err := t.awaitImageCleanup(); err != nil {
		return t.resumeOutput(err)
	}

	if err := t.park(t.handed.pause()); err != nil {
		return t.resumeOutput(err)
	}
	t.modeMu.Lock()
	defer t.modeMu.Unlock()
	if t.stopped() {
		return ErrClosed
	}
	// Close seals admission under modeMu, so it cannot start between this check and the
	// handover.
	if err := t.writer.pauseAdmission(); err != nil {
		return err
	}
	if err := t.output.SetWriteDeadline(time.Now().Add(DrainGrace)); err != nil {
		return t.resumeOutput(err)
	}
	if err := errors.Join(append(t.giveBackLocked(), t.output.active(false))...); err != nil {
		// run does not start, so the session takes the terminal back.
		return t.retakeModesLocked(err)
	}
	t.ownsModes = false
	t.clipboard.Interrupt()
	t.restartInput.Store(true)
	return nil
}

func (t *Terminal) resume() error {
	t.modeMu.Lock()
	defer t.modeMu.Unlock()
	if t.stopped() {
		return ErrClosed
	}
	return t.retakeModesLocked(nil)
}

// retakeModesLocked may fail in part, and Close restores the modes even then.
func (t *Terminal) retakeModesLocked(previous error) error {
	t.ownsModes = true
	var errs []error
	errs = append(errs, t.output.active(true))
	errs = append(errs, t.output.SetWriteDeadline(time.Now().Add(DrainGrace)))
	if _, err := xterm.MakeRaw(t.inFD); err != nil {
		errs = append(errs, fmt.Errorf("term: enter raw mode: %w", err))
	}
	// A lost stream takes no more output, but raw mode and the descriptor flags still
	// belong to this session.
	if t.writer.Err() == nil {
		errs = append(errs, t.control(t.modes.Enter()+t.title.enter()))
	}
	errs = append(errs, t.output.SetWriteDeadline(time.Time{}))
	if err := errors.Join(errs...); err != nil {
		// Nobody knows what the terminal shows now, so every later frame reports this
		// failure.
		failure := fmt.Errorf("term: take the terminal back: %w", err)
		t.writer.seal(failure)
		return errors.Join(previous, failure)
	}

	result := t.resumeOutput(previous)
	// The child used the display, so repaint even at the same size.
	t.noteResize(t.measure, true)
	return result
}

func (t *Terminal) resumeOutput(previous error) error {
	if err := t.writer.resumeAdmission(); err != nil {
		return JoinDelivery(previous, err)
	}
	return errors.Join(previous, t.task.restore(t.writer.Queue))
}

func (t *Terminal) park(parked <-chan struct{}) error {
	if err := t.inputReader.wake(); err != nil {
		return err
	}

	grace := time.NewTimer(parkGrace)
	defer grace.Stop()
	select {
	case <-parked:
		return nil
	case <-t.readerDone:
		return nil
	case <-grace.C:
		return fmt.Errorf("term: wait for reader before handover: %w", os.ErrDeadlineExceeded)
	case <-t.stop:
		return ErrClosed
	}
}
