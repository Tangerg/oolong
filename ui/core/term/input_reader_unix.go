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

// inputReader waits on input readiness and an owned pipe before reading. A wake can
// therefore return input ownership without consuming a byte meant for the child,
// unlike an uncancellable blocking read.
type inputReader struct {
	fd int
	// Only the reader releases in. Shutdown can revoke out concurrently with
	// a handover request, so they share the lock until the syscall returns.
	in  int
	mu  sync.Mutex
	out int
}

// This session's readiness wait always includes an owned wake pipe, so handing
// input back never depends on the user typing a key.
func (w *inputReader) interruptible() bool { return true }

func newInputReader(fd int) (*inputReader, error) {
	// Pipe and close-on-exec are separate on some Unix targets.
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	var pipe [2]int
	if err := unix.Pipe(pipe[:]); err != nil {
		return nil, fmt.Errorf("term: a pipe to wake the reader: %w", err)
	}
	for _, end := range pipe {
		// Not inherited by whatever the terminal is handed to, and never able to
		// block: a wake-up that filled the pipe would hang the caller asking for it.
		unix.CloseOnExec(end)
		if err := unix.SetNonblock(end, true); err != nil {
			_ = unix.Close(pipe[0])
			_ = unix.Close(pipe[1])
			return nil, fmt.Errorf("term: a pipe to wake the reader: %w", err)
		}
	}
	return &inputReader{fd: fd, in: pipe[0], out: pipe[1]}, nil
}

// Raw input has one consumer, so readiness permits a bounded read while the
// session still owns its modes. Close joins that read before restoring them.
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
				// A signal arrived — a resize, most often. Nothing was decided, so ask
				// again rather than reporting an end of input that did not happen.
				continue
			}
			return false, fmt.Errorf("term: watch the terminal: %w", err)
		}
		if fds[1].Revents != 0 {
			return false, w.drain()
		}
		if fds[0].Revents != 0 {
			// Anything at all, including a hangup: what it was is the read's to find
			// out, and a read is what turns an end of input into the error that says so.
			return true, nil
		}
	}
}

// A full pipe already carries the request. An interrupted write does not.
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

// Shutdown is permanent. Closing only the sending end wakes poll even if no
// byte can be queued. The reader owns both descriptors it may still be polling.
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

// A completed handover must leave no stale wake for the next read.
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

// Validate descriptor width before narrowing to poll's int32 field; wrapping
// would wait on a descriptor the caller never supplied.
func pollFd(fd int) (unix.PollFd, bool) {
	if fd < 0 || fd > math.MaxInt32 {
		return unix.PollFd{}, false
	}
	return unix.PollFd{Fd: int32(fd), Events: unix.POLLIN}, true
}
