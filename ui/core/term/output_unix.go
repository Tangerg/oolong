//go:build unix

package term

import (
	"errors"
	"io"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// terminalOutput writes through a nonblocking duplicate, so that deadlines work. Never
// call File.Fd on it, which would make it blocking again. The duplicate shares its
// flags with the caller's descriptor, so they are restored once the writer has stopped.
type terminalOutput struct {
	*os.File
	original *os.File
	flags    int
}

func newTerminalOutput(original *os.File) (*terminalOutput, error) {
	raw, err := original.SyscallConn()
	if err != nil {
		return nil, err
	}
	fd, flags := -1, 0
	var setup error
	err = raw.Control(func(source uintptr) {
		flags, setup = unix.FcntlInt(source, unix.F_GETFL, 0)
		if setup != nil {
			return
		}
		// A child started right now must not inherit the duplicate.
		syscall.ForkLock.RLock()
		defer syscall.ForkLock.RUnlock()
		fd, setup = unix.Dup(int(source))
		if setup != nil {
			return
		}
		unix.CloseOnExec(fd)
		setup = unix.SetNonblock(fd, true)
	})
	if err != nil || setup != nil {
		if fd >= 0 {
			_ = unix.Close(fd)
		}
		return nil, errors.Join(err, setup)
	}
	return &terminalOutput{File: os.NewFile(uintptr(fd), original.Name()), original: original, flags: flags}, nil
}

func (o *terminalOutput) active(active bool) error {
	raw, err := o.original.SyscallConn()
	if err != nil {
		return err
	}
	flags := o.flags
	if active {
		flags |= unix.O_NONBLOCK
	}
	var result error
	err = raw.Control(func(fd uintptr) { _, result = unix.FcntlInt(fd, unix.F_SETFL, flags) })
	return errors.Join(err, result)
}

func (o *terminalOutput) writeFrame(f frame, history *writeHistory) error {
	raw, err := o.SyscallConn()
	if err != nil {
		return err
	}
	data := f.data
	var writeErr error
	err = raw.Write(func(fd uintptr) bool {
		for len(data) > 0 {
			n, cause := history.writeNonblocking(fd, f.seq, data)
			switch {
			case errors.Is(cause, unix.EAGAIN):
				return false
			case errors.Is(cause, unix.EINTR):
				continue
			case cause != nil:
				writeErr = os.NewSyscallError("write", cause)
				return true
			case n == 0:
				writeErr = io.ErrShortWrite
				return true
			}
			data = data[n:]
		}
		return true
	})
	return errors.Join(err, writeErr)
}

// writeNonblocking records the completion before it unlocks, because the terminal may
// answer the last byte before this goroutine runs again. Waiting for the terminal
// happens in the poller, without the lock.
func (h *writeHistory) writeNonblocking(fd uintptr, sequence uint64, data []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	n, err := unix.Write(int(fd), data)
	if err == nil && n == len(data) {
		h.completeLocked(sequence, time.Now())
	}
	return n, err
}
