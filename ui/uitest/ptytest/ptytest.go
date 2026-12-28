// Package ptytest runs a program on a real PTY and checks what it writes, as raw output or
// as the text of a [Screen].
package ptytest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"github.com/Tangerg/oolong/ui/core/process"
)

// ErrUnsupported is returned by everything that needs a PTY on a platform without one.
var ErrUnsupported = errors.New("ptytest: no pty on this platform")

// Supported reports whether this platform has a PTY, so that a test can skip before it
// builds a program.
func Supported() bool { return supported }

type Size struct{ Cols, Rows int }

const (
	defaultColumns = 80
	defaultRows    = 24
)

func (s Size) dims() (cols, rows uint16, err error) {
	if s.Cols <= 0 || s.Rows <= 0 {
		return 0, 0, fmt.Errorf("ptytest: size %dx%d: both must be positive", s.Cols, s.Rows)
	}
	if s.Cols > math.MaxUint16 || s.Rows > math.MaxUint16 {
		return 0, 0, fmt.Errorf("ptytest: size %dx%d: larger than a terminal can report", s.Cols, s.Rows)
	}
	return uint16(s.Cols), uint16(s.Rows), nil
}

// SetSize works on either end of a PTY.
func SetSize(terminal *os.File, size Size) error {
	if !supported {
		return ErrUnsupported
	}
	cols, rows, err := size.dims()
	if err != nil {
		return err
	}
	return setSize(terminal, cols, rows)
}

type Config struct {
	// Size is the size at the start. The zero value means 80 by 24.
	Size Size
	// Dir is the working directory. If it is empty, that of this process is used.
	Dir string
	// Env is the whole environment. Nil means that of this process and an empty slice none
	// at all, as in os/exec.
	Env []string
}

// Session is a command that runs on a PTY. It can be written to and resized while it runs.
// A Session must not be copied after first use.
type Session struct {
	primary    *os.File
	process    *os.Process
	transcript *Transcript

	waitDone chan struct{}

	// waitErr is set before waitDone closes, and reapErr before reapDone does. The child is
	// reaped only after release has closed.
	waitErr  error
	release  chan struct{}
	reapDone chan struct{}
	reapErr  error

	closeOnce sync.Once
	closeErr  error
}

// Start runs a command on a new PTY. When ctx ends, the session is closed as by
// [Session.Close].
func Start(ctx context.Context, cfg Config, name string, args ...string) (*Session, error) {
	size := cfg.Size
	if size == (Size{}) {
		size = Size{Cols: defaultColumns, Rows: defaultRows}
	}
	cols, rows, err := size.dims()
	if err != nil {
		return nil, err
	}
	if cause := context.Cause(ctx); cause != nil {
		return nil, cause
	}
	canceled := ctx.Done()

	primary, replica, err := Open()
	if err != nil {
		return nil, err
	}
	// The child has its own copy.
	defer func() { _ = replica.Close() }()

	if err := setSize(primary, cols, rows); err != nil {
		_ = primary.Close()
		return nil, err
	}

	//nolint:gosec // G204: the command is the harness's argument, by design.
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = cfg.Dir
	cmd.Env = cfg.Env
	attach(cmd, replica)
	// The session itself reacts to the end of ctx, because exec stops doing so once the
	// child has exited, even if descendants still run.
	cmd.Cancel = nil

	if err := cmd.Start(); err != nil {
		_ = primary.Close()
		return nil, fmt.Errorf("ptytest: start %s: %w", name, err)
	}

	s := &Session{
		primary:    primary,
		process:    cmd.Process,
		transcript: newTranscript(size),
		waitDone:   make(chan struct{}),
		release:    make(chan struct{}),
		reapDone:   make(chan struct{}),
	}
	go s.read()
	go s.wait(cmd)
	go func() {
		select {
		case <-canceled:
			s.close()
		case <-s.release:
		}
	}()
	return s, nil
}

func (s *Session) read() {
	buf := make([]byte, 4096)
	for {
		n, err := s.primary.Read(buf)
		if n > 0 {
			s.transcript.append(buf[:n])
		}
		if err != nil {
			// Close has closed the file, or the other end is gone. Neither is a failure.
			if errors.Is(err, io.EOF) || errors.Is(err, os.ErrClosed) || readClosed(err) {
				err = nil
			}
			s.transcript.finish(err)
			return
		}
	}
}

func (s *Session) wait(cmd *exec.Cmd) {
	// The ID of the process group stays reserved until the child is reaped, so that Close
	// can still signal the descendants.
	s.waitErr = process.WaitExit(cmd.Process)
	close(s.waitDone)
	<-s.release
	if _, exited := errors.AsType[*process.ExitError](s.waitErr); s.waitErr != nil && !exited {
		s.reapErr = errors.Join(s.waitErr, cmd.Process.Release())
		_ = cmd.Wait() // After Release it only joins the pipes.
		close(s.reapDone)
		return
	}
	s.reapErr = cmd.Wait()
	close(s.reapDone)
}

func (s *Session) endProcessGroup() error {
	select {
	case <-s.waitDone:
		if _, exited := errors.AsType[*process.ExitError](s.waitErr); s.waitErr != nil && !exited {
			return s.waitErr
		}
	default:
	}
	if s.process == nil {
		return nil
	}
	if err := process.SignalGroup(s.process, syscall.SIGKILL); err != nil {
		return fmt.Errorf("ptytest: terminate process group: %w", err)
	}
	return nil
}

func (s *Session) Transcript() *Transcript { return s.transcript }

func (s *Session) Write(p []byte) (int, error) { return s.primary.Write(p) }

// Resize changes the size of the terminal, which the kernel reports to the foreground
// process group. From then on [Transcript.Screen] shows only output for the new size.
func (s *Session) Resize(size Size) error {
	return s.transcript.resize(size, func() error { return SetSize(s.primary, size) })
}

// Wait waits until the command has exited. It returns a *process.ExitError if the command
// fails, and the cause of ctx if that ends first. Close must still be called.
func (s *Session) Wait(ctx context.Context) error {
	select {
	case <-s.waitDone:
		return s.waitErr
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

// Drain waits until all output has been read. Call it after [Session.Wait] and before
// checking the final output. Limit ctx, because a descendant of the command can keep the
// terminal open.
func (s *Session) Drain(ctx context.Context) error {
	select {
	case <-s.transcript.done:
		return s.transcript.err
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

// Close kills the process group, closes the PTY and waits for both. If the group cannot be
// killed, it does not wait for it. All calls return the same error.
func (s *Session) Close() error {
	s.close()
	return s.closeErr
}

func (s *Session) close() {
	s.closeOnce.Do(func() {
		// The child may have exited while its descendants still run and hold the terminal.
		endErr := s.endProcessGroup()
		close(s.release)
		// This ends the pending read even if another process still holds the replica.
		closeErr := s.primary.Close()
		<-s.transcript.done
		var waitErr error
		if endErr == nil {
			<-s.reapDone
			waitErr = s.reapErr
		} else {
			select {
			case <-s.reapDone:
				waitErr = s.reapErr
			default:
			}
		}
		s.closeErr = errors.Join(endErr, closeErr, s.transcript.err, waitErr)
	})
}
