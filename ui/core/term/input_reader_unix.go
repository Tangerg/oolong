//go:build unix

package term

import (
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// inputReader polls the terminal together with a pipe, so that a wake-up ends the wait
// without taking a byte meant for the child.
type inputReader struct {
	fd int
	// Only the reader closes in. mu keeps a wake-up from writing to an out that shutdown
	// has closed.
	in  int
	mu  sync.Mutex
	out int
}

func (w *inputReader) interruptible() bool { return true }

func newInputReader(fd int) (*inputReader, error) {
	// On some systems, creating the pipe and setting close-on-exec are two steps.
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	var pipe [2]int
	if err := unix.Pipe(pipe[:]); err != nil {
		return nil, fmt.Errorf("term: a pipe to wake the reader: %w", err)
	}
	for _, end := range pipe {
		// A child must not inherit the pipe, and a full pipe must not block a wake-up.
		unix.CloseOnExec(end)
		if err := unix.SetNonblock(end, true); err != nil {
			_ = unix.Close(pipe[0])
			_ = unix.Close(pipe[1])
			return nil, fmt.Errorf("term: a pipe to wake the reader: %w", err)
		}
	}
	return &inputReader{fd: fd, in: pipe[0], out: pipe[1]}, nil
}

// read cannot block once wait succeeds, because no other goroutine reads the terminal.
func (w *inputReader) read(in *os.File) readResult {
	ready, err := w.wait()
	if err != nil || !ready {
		return readResult{at: time.Now(), err: err}
	}
	buf := make([]byte, readChunkBytes)
	n, err := in.Read(buf)
	return readResult{data: buf[:n], at: time.Now(), err: err}
}

func (w *inputReader) reset() {}

func (w *inputReader) buffered() bool { return false }

func (w *inputReader) wait() (bool, error) {
	terminal, ok := pollFd(w.fd)
	if !ok {
		return false, fmt.Errorf("term: watch the terminal: descriptor %d is out of range", w.fd)
	}
	wake, ok := pollFd(w.in)
	if !ok {
		return false, fmt.Errorf("term: watch the terminal: descriptor %d is out of range", w.in)
	}
	fds := []unix.PollFd{terminal, wake}
	for {
		if _, err := unix.Poll(fds, -1); err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return false, fmt.Errorf("term: watch the terminal: %w", err)
		}
		if fds[1].Revents != 0 {
			return false, w.drain()
		}
		if fds[0].Revents != 0 {
			// This includes a hangup, which the read reports.
			return true, nil
		}
	}
}

// wake succeeds on a full pipe, which already holds a wake-up.
func (w *inputReader) wake() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.out < 0 {
		return nil
	}
	for {
		_, err := unix.Write(w.out, []byte{0})
		switch {
		case err == nil, errors.Is(err, unix.EAGAIN):
			return nil
		case errors.Is(err, unix.EINTR):
			continue
		default:
			return fmt.Errorf("term: wake input reader: %w", err)
		}
	}
}

// stop closes the sending end, which wakes the reader even if the pipe is full.
func (w *inputReader) stop() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return closePipeEnd(&w.out)
}

func (w *inputReader) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = closePipeEnd(&w.out)
	_ = closePipeEnd(&w.in)
}

func closePipeEnd(fd *int) error {
	if *fd < 0 {
		return nil
	}
	end := *fd
	*fd = -1
	return unix.Close(end)
}

// drain empties the pipe, so that an old wake-up cannot end a later wait.
func (w *inputReader) drain() error {
	var buf [16]byte
	for {
		n, err := unix.Read(w.in, buf[:])
		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case errors.Is(err, unix.EAGAIN):
			return nil
		case err != nil:
			return fmt.Errorf("term: read input wake pipe: %w", err)
		case n == 0:
			return nil
		}
	}
}

func pollFd(fd int) (unix.PollFd, bool) {
	if fd < 0 || fd > math.MaxInt32 {
		return unix.PollFd{}, false
	}
	return unix.PollFd{Fd: int32(fd), Events: unix.POLLIN}, true
}
