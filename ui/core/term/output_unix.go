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

// The owned duplicate is registered with Go's poller while nonblocking. Never call
// File.Fd on it: that switches it back to blocking and defeats write deadlines.
// Descriptor flags belong to the shared open-file description, so handover and
// shutdown restore the caller's original mode only after our writer has stopped.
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
		// A concurrent Go child must not inherit the duplicate before close-on-exec is set.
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

// The peer can react to the last byte before the writing goroutine runs again.
// Readers must see its receipt then. Only the nonblocking syscall holds the
// lock; waiting for terminal capacity happens in the poller after it is released.
func (h *writeHistory) writeNonblocking(fd uintptr, sequence uint64, data []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	n, err := unix.Write(int(fd), data)
	if err == nil && n == len(data) {
		h.completeLocked(sequence, time.Now())
	}
	return n, err
}
