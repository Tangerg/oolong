//go:build darwin || linux

package ptytest

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

const supported = true

// Open allocates a raw PTY pair for driving an in-process terminal. The primary
// supports read deadlines and the replica is blocking. The caller owns both
// files. On unsupported platforms Open returns [ErrUnsupported].
func Open() (primary, replica *os.File, err error) {
	// The primary is opened non-blocking so that os.NewFile registers it with the
	// runtime's poller. That is what makes a read on it interruptible: Close can
	// then end a read that the far end is never going to end, instead of waiting
	// for one. The replica stays blocking — it becomes the child's terminal, and a
	// non-blocking terminal is not one any program expects.
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("ptytest: open /dev/ptmx: %w", err)
	}
	keep := false
	defer func() {
		if !keep {
			_ = unix.Close(fd)
		}
	}()
	path, err := unlockReplica(fd)
	if err != nil {
		return nil, nil, err
	}
	replicaFD, err := unix.Open(path, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("ptytest: open the replica %q: %w", path, err)
	}
	keep = true
	return os.NewFile(uintptr(fd), "/dev/ptmx"), os.NewFile(uintptr(replicaFD), path), nil
}

// attach makes the replica the child's controlling terminal, which is what makes
// the child believe it is talking to one.
func attach(cmd *exec.Cmd, replica *os.File) {
	cmd.Stdin = replica
	cmd.Stdout = replica
	cmd.Stderr = replica
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
		Ctty:    0,
	}
}

// SetSize changes the PTY window size through either end of the pair.
//
// The descriptor is borrowed through the syscall connection rather than taken with
// Fd: taking it puts the file back into blocking mode and out of the poller, which
// is the one property Close depends on to end a read nobody else will.
func SetSize(terminal *os.File, size Size) error {
	cols, rows, err := size.dims()
	if err != nil {
		return err
	}
	conn, err := terminal.SyscallConn()
	if err != nil {
		return fmt.Errorf("ptytest: size the pty: %w", err)
	}
	var ioctlErr error
	if controlErr := conn.Control(func(fd uintptr) {
		ioctlErr = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &unix.Winsize{
			Col: cols,
			Row: rows,
		})
	}); controlErr != nil {
		return fmt.Errorf("ptytest: size the pty: %w", controlErr)
	}
	return ioctlErr
}

// readClosed reports whether an error is just the far end of the pty going away.
//
// Linux reports EIO when the last replica closes, which is the ordinary end of a
// session rather than a failure. Darwin usually reports EOF, and treating EIO as
// the same thing there costs nothing.
func readClosed(err error) bool { return errors.Is(err, syscall.EIO) }
