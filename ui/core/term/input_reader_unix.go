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

func (r *inputReader) interruptible() bool { return true }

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
func (r *inputReader) read(in *os.File, history *writeHistory) readResult {
	ready, err := r.wait()
	if err != nil || !ready {
		return readResult{at: time.Now(), err: err}
	}
	buf := make([]byte, readChunkBytes)
	// A PTY peer can answer the last byte before writeNonblocking records
	// completion. Order the ready read and its timestamp with that write.
	history.mu.RLock()
	defer history.mu.RUnlock()
	n, err := in.Read(buf)
	return readResult{data: buf[:n], at: time.Now(), err: err}
}

func (r *inputReader) reset() {}

func (r *inputReader) buffered() bool { return false }

func (r *inputReader) wait() (bool, error) {
	terminal, ok := pollFd(r.fd)
	if !ok {
		return false, fmt.Errorf("term: watch the terminal: descriptor %d is out of range", r.fd)
	}
	wake, ok := pollFd(r.in)
	if !ok {
		return false, fmt.Errorf("term: watch the terminal: descriptor %d is out of range", r.in)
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
			return false, r.drain()
		}
		if fds[0].Revents != 0 {
			// This includes a hangup, which the read reports.
			return true, nil
		}
	}
}

// wake succeeds on a full pipe, which already holds a wake-up.
func (r *inputReader) wake() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.out < 0 {
		return nil
	}
	for {
		_, err := unix.Write(r.out, []byte{0})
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
func (r *inputReader) stop() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return closePipeEnd(&r.out)
}

func (r *inputReader) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	_ = closePipeEnd(&r.out)
	_ = closePipeEnd(&r.in)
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
func (r *inputReader) drain() error {
	var buf [16]byte
	for {
		n, err := unix.Read(r.in, buf[:])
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
