// Package term runs a session on a terminal: it sets the modes, reads events, queues
// output and restores everything at the end.
package term

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	xterm "golang.org/x/term"

	"github.com/Tangerg/oolong/ui/core/clipboard"
	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/termenv"
)

var ErrNotTerminal = errors.New("term: not a terminal")

const (
	inputEventCapacity = 64
	inputReadCapacity  = 4
)

// Features are the optional terminal features to request. The zero value requests none.
type Features struct {
	Clipboard clipboard.Config
	// Mouse reports movement as well as clicks.
	Mouse bool
	// Focus reports when the window gains or loses focus.
	Focus bool
	// Keyboard is the set of Kitty keyboard enhancements to request. Terminals without the
	// protocol ignore it. [KeyboardCompatible] is safe everywhere.
	Keyboard input.KeyboardFeatures
	// Probe makes Open ask the terminal for its colors and capabilities and wait briefly
	// for the replies.
	Probe bool
}

type Config struct {
	Features Features
	// AltScreen draws on a separate screen and leaves the scrollback untouched. Without it,
	// frames are drawn below the existing output.
	AltScreen bool
	// RestoreCursor is the cursor style to leave behind when the terminal did not report the
	// one it had. The zero value resets the cursor to the terminal's default.
	RestoreCursor grid.CursorStyle
}

// Terminal is a session on a terminal in raw mode. Until Close, nothing else may read
// from or write to the terminal. A Terminal must not be copied.
type Terminal struct {
	in, out     *os.File
	inFD, outFD int
	output      *terminalOutput
	modes       Modes
	oldState    *xterm.State

	// modeMu orders handover, Close and the image state. Every method named Locked needs it,
	// except publishResizeLocked, which needs resizeMu. ownsModes is false while a child has
	// the terminal.
	modeMu    sync.Mutex
	ownsModes bool

	source          *terminalInput
	writer          *Writer
	deliveryStopped chan struct{}
	inputReader     *inputReader
	handed          handover
	// restartInput makes the reader drop decoding state from before a handover. It takes
	// effect before the next read.
	restartInput atomic.Bool
	// said is written once, during Open.
	said          answers
	clipboard     *clipboard.Channel
	locale        string
	color         grid.Depth
	wheelProfile  input.Wheel
	imageProtocol graphics.Protocol
	title         title
	task          *taskProgress
	uploads       map[uint32]*imageUpload
	deletions     map[uint32]imageDeletion
	imageOwner    graphics.ImageOwner

	resized  chan input.Resize
	resizeMu sync.Mutex
	// lastSize requires resizeMu.
	lastSize   *dimensions
	readerDone chan struct{}
	stop       chan struct{}
	pumpDone   chan struct{}
	resizeDone chan struct{}

	closeOnce            sync.Once
	restoreErr, closeErr error
}

// Open takes over standard input and output. If either is redirected it returns
// [ErrNotTerminal], and the caller can print plain text instead.
func Open(cfg Config) (*Terminal, error) {
	return OpenOn(os.Stdin, os.Stdout, cfg, os.LookupEnv)
}

// OpenOn opens a session on the given files. env describes their terminal, which may not
// be this process's; nil means that nothing is known.
func OpenOn(
	in, out *os.File,
	cfg Config,
	env termenv.Lookup,
) (*Terminal, error) {
	// env is the caller's code and may panic, so read it before anything needs cleanup.
	environment := env.Memoized()
	modes, err := cfg.Modes(environment)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, errors.New("term: input file is required")
	}
	if out == nil {
		return nil, errors.New("term: output file is required")
	}
	inFD, err := checkedTerminalFD(in, "input")
	if err != nil {
		return nil, err
	}
	outFD, err := checkedTerminalFD(out, "output")
	if err != nil {
		return nil, err
	}

	t := newTerminal(in, out, cfg, modes, environment)
	t.inFD, t.outFD = inFD, outFD
	oldState, err := xterm.MakeRaw(inFD)
	if err != nil {
		return nil, fmt.Errorf("term: enter raw mode: %w", err)
	}
	t.oldState = oldState
	if err := t.takeOver(); err != nil {
		return nil, err
	}
	if err := t.start(cfg); err != nil {
		return nil, err
	}
	return t, nil
}

func checkedTerminalFD(file *os.File, role string) (int, error) {
	// File.Fd could make the descriptor blocking for good.
	raw, err := file.SyscallConn()
	if err != nil {
		return 0, err
	}
	var fd int
	var terminal bool
	if err := raw.Control(func(value uintptr) {
		fd = int(value)
		terminal = xterm.IsTerminal(fd)
	}); err != nil {
		return 0, err
	}
	if !terminal {
		return 0, fmt.Errorf("%w: %s is fd %d", ErrNotTerminal, role, fd)
	}
	return fd, nil
}

func newTerminal(
	in, out *os.File,
	cfg Config,
	modes Modes,
	env termenv.Lookup,
) *Terminal {
	return &Terminal{
		in:              in,
		out:             out,
		modes:           modes,
		source:          &terminalInput{events: make(chan input.Event, inputEventCapacity)},
		deliveryStopped: make(chan struct{}),
		resized:         make(chan input.Resize, 1),
		stop:            make(chan struct{}),
		readerDone:      make(chan struct{}),
		pumpDone:        make(chan struct{}),
		resizeDone:      make(chan struct{}),
		task:            newTaskProgress(),
		clipboard:       clipboard.New(cfg.Features.Clipboard),
		locale:          DetectLocale(env),
		color:           localDepth(env),
		wheelProfile:    input.WheelFor(env),
		imageProtocol:   graphics.Detect(env),
	}
}

// takeOver undoes what it acquired if it fails.
func (t *Terminal) takeOver() error {
	output, err := newTerminalOutput(t.out)
	if err != nil {
		return errors.Join(err, xterm.Restore(t.inFD, t.oldState))
	}
	t.output = output
	// Everything that can fail comes before the modes are entered.
	inputReader, err := newInputReader(t.inFD)
	if err != nil {
		return t.abortOpen(err)
	}
	t.inputReader = inputReader
	if err := t.output.SetWriteDeadline(time.Now().Add(DrainGrace)); err != nil {
		return t.abortOpen(err)
	}
	t.ownsModes = true // Even a failed write may have entered some modes.
	if _, err := t.output.WriteString(t.modes.Enter()); err != nil {
		return t.abortOpen(fmt.Errorf("term: take over the terminal: %w", err))
	}
	if err := t.output.SetWriteDeadline(time.Time{}); err != nil {
		return t.abortOpen(err)
	}
	return nil
}

// start leaves the cleanup to Close, even if it fails.
func (t *Terminal) start(cfg Config) error {
	// Subscribe before measuring, or a resize in between goes unnoticed.
	resizes := subscribeResize()

	// The session learns its first size as an event, like every later one.
	var early []input.Event
	if d, err := t.measure(); err == nil {
		t.lastSize = new(d)
		early = append(early, d.cells)
	}

	// The reader timestamps input against this writer's history. The probe
	// still has exclusive output until the first frame is queued.
	t.writer = NewWriter(WriterConfig{Destination: t.output})
	raw := make(chan readResult, inputReadCapacity)
	go t.read(raw)

	// The probe runs after the reader starts and before the pump does, because only one of
	// them may decode. The pump goes on with the same stream.
	stream := input.NewStream(input.StreamConfig{Clipboard: t.clipboard})
	var end *readResult
	var probeErr error
	if cfg.Features.Probe {
		pr := &probe{
			raw: raw, out: t.output, stream: stream,
			deadline: time.Now().Add(answerGrace),
		}
		t.said, probeErr = pr.run()
		if cursor, ok := t.said.cursor.Get(); ok {
			t.modes = t.modes.restoringCursor(cursor)
		}
		early = append(early, pr.early...)
		end = pr.end
	}
	go t.task.run(t.stop, t.writer.Queue)
	name, _ := t.said.name.Get()
	t.wheelProfile = t.wheelProfile.Negotiated(name)
	t.imageProtocol = t.said.graphics(t.imageProtocol)

	p := &pump{
		raw: raw, end: end, resized: t.resized, stop: t.stop,
		out: t.source.events, deliveryStopped: t.deliveryStopped,
		stream: stream, early: early, consume: t.takeImageReply,
	}
	t.startResizeWatcher(resizes)
	go func() {
		defer close(t.pumpDone)
		t.source.err = p.run()
		t.cancelUploads(t.source.err)
		close(t.source.events)
	}()
	if probeErr != nil {
		return errors.Join(fmt.Errorf("term: probe terminal: %w", probeErr), t.Close())
	}
	return nil
}

func (t *Terminal) abortOpen(cause error) error {
	errs := []error{cause}
	if t.ownsModes {
		// Nobody else has t yet, so there is no lock to take.
		errs = append(errs, t.giveBackLocked()...)
	} else {
		errs = append(errs, xterm.Restore(t.inFD, t.oldState))
	}
	if t.inputReader != nil {
		t.inputReader.close()
	}
	errs = append(errs, t.output.active(false), t.output.Close())
	return errors.Join(errs...)
}

type terminalInput struct {
	events chan input.Event
	err    error
}

func (i *terminalInput) Events() <-chan input.Event { return i.events }
func (i *terminalInput) Err() error                 { return i.err }

// Input returns the event stream. Its Err is valid once Events is closed.
func (t *Terminal) Input() input.Source { return t.source }

func (t *Terminal) Writer() FrameSink { return t.writer.Frames() }

// Ground returns the terminal's default colors, where it reported them.
func (t *Terminal) Ground() grid.Ground { return t.said.ground }

// Attributes returns the terminal's DA1 reply. ok is false if it was not asked or did not
// answer.
func (t *Terminal) Attributes() (input.DeviceAttributes, bool) {
	return t.said.attributes.Get()
}

// Copy puts text on the clipboard of the terminal's user, which may be on another
// machine. A nil error means that the request is queued; the terminal may refuse it
// silently. Text that is too long returns [clipboard.ErrTooLarge].
func (t *Terminal) Copy(text string) error {
	seq, err := t.clipboard.Copy(clipboard.System, text)
	if err != nil {
		return err
	}
	_, err = t.writer.Queue([]byte(seq))
	return err
}

// ReadClipboard asks the terminal for its clipboard and waits for the reply. Canceling
// ctx ends the wait, but until the terminal answers another read returns
// [clipboard.ErrPending].
func (t *Terminal) ReadClipboard(ctx context.Context) (string, error) {
	return t.clipboard.Read(ctx, clipboard.System, func(sequence string) error {
		_, err := t.writer.Queue([]byte(sequence))
		return err
	})
}

// Name returns the name the terminal gave when probed. It never comes from the
// environment, which may describe an outer terminal.
func (t *Terminal) Name() (string, bool) { return t.said.name.Get() }

// Version returns the terminal's DA2 reply. [input.DeviceVersion] explains the numbers.
func (t *Terminal) Version() (input.DeviceVersion, bool) {
	return t.said.version.Get()
}

// Keyboard returns the enhancements that were on at startup. ok is false without
// [Features.Probe] or without a reply.
func (t *Terminal) Keyboard() (input.KeyboardFeatures, bool) {
	return t.said.keyboard.Get()
}

// Locale returns the locale from the terminal's environment, or an empty string.
func (t *Terminal) Locale() string { return t.locale }

func (t *Terminal) Color() grid.Depth { return t.color }

// Wheel returns how the terminal groups wheel events, judged by its reported name or
// else by its environment.
func (t *Terminal) Wheel() input.Wheel {
	return t.wheelProfile
}

// Close restores the terminal. It goes on after an error, so raw mode never stays on, and
// later calls return the same result. [ErrImageCleanupIncomplete] means that the terminal
// did not answer in time and may keep some images.
func (t *Terminal) Close() error {
	t.closeOnce.Do(func() {
		t.modeMu.Lock()
		t.writer.CloseAdmission()
		t.modeMu.Unlock()
		close(t.deliveryStopped)
		t.clipboard.Interrupt()
		t.cancelUploads(ErrClosed)
		uploadErr := t.awaitImageCleanup()
		close(t.stop)
		stopErr := t.inputReader.stop()
		// The modes may change only after the reader has stopped.
		<-t.readerDone
		<-t.resizeDone
		<-t.task.done

		t.restoreErr = errors.Join(uploadErr, stopErr, t.closeOutput())
		t.closeErr = JoinDelivery(t.restoreErr, t.writer.Err())
		// Events is closed before Close returns.
		<-t.pumpDone
	})
	return t.closeErr
}

// CloseAfter closes the terminal and joins result with the errors of restoring it and of
// the writer. An error that result already contains is not repeated.
func (t *Terminal) CloseAfter(result error) error {
	closed := t.Close()
	if result == nil {
		return closed
	}
	return JoinDelivery(errors.Join(result, t.restoreErr), t.writer.Err())
}

// closeOutput leaves the modes alone while a child has the terminal.
func (t *Terminal) closeOutput() error {
	t.modeMu.Lock()
	defer t.modeMu.Unlock()
	defer t.imageOwner.RevokeAll()
	defer t.revokePendingImagesLocked()
	// One deadline covers all remaining output, so a terminal that stopped reading cannot
	// keep raw mode on. Raw mode ends last: while mouse, paste and screen modes are still on,
	// a key could raise a signal or echo.
	errs := []error{t.output.SetWriteDeadline(time.Now().Add(DrainGrace))}
	var final string
	if t.ownsModes {
		errs = append(errs, t.releaseImagesLocked())
		final = t.leaveSequence()
	}
	errs = append(errs, t.writer.stop(final))
	// No system call may still use the descriptor when its flags are restored.
	<-t.writer.loopDone
	var flagsErr error
	if t.ownsModes {
		flagsErr = t.output.active(false)
		if err := xterm.Restore(t.inFD, t.oldState); err != nil {
			errs = append(errs, fmt.Errorf("term: leave raw mode: %w", err))
		}
	}
	if err := errors.Join(flagsErr, t.output.Close()); err != nil {
		errs = append(errs, fmt.Errorf("term: give the terminal back: %w", err))
	}
	return errors.Join(errs...)
}

func (t *Terminal) leaveSequence() string { return t.task.leave() + t.title.leave() + t.modes.Leave() }

// giveBackLocked expects a deadline on the output.
func (t *Terminal) giveBackLocked() []error {
	var errs []error
	errs = append(errs, t.releaseImagesLocked())
	if err := t.control(t.leaveSequence()); err != nil {
		errs = append(errs, fmt.Errorf("term: give the terminal back: %w", err))
	}
	if err := xterm.Restore(t.inFD, t.oldState); err != nil {
		errs = append(errs, fmt.Errorf("term: leave raw mode: %w", err))
	}
	return errs
}

// control writes directly as long as there is no writer.
func (t *Terminal) control(value string) error {
	if t.writer == nil {
		_, err := t.output.WriteString(value)
		return err
	}
	if _, err := t.writer.QueueControl([]byte(value)); err != nil {
		return err
	}
	return errors.Join(t.writer.Drain(DrainGrace), t.writer.Err())
}
