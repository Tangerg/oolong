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

// Open returns both ends of a new PTY, which the caller closes. Closing primary ends a
// pending read, and replica is blocking. On a platform without a PTY it returns
// [ErrUnsupported].
func Open() (primary, replica *os.File, err error) {
	// Only a non-blocking file gets into the runtime's poller, where Close can end a
	// pending read. The replica blocks, because programs expect that of a terminal.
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

// Do not use terminal.Fd. It makes the file blocking, and then Close cannot end a pending
// read.
func setSize(terminal *os.File, cols, rows uint16) error {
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

// readClosed reports whether the other end is closed, which Linux reports as EIO.
func readClosed(err error) bool { return errors.Is(err, syscall.EIO) }
