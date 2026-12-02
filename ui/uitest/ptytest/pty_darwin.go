//go:build darwin

package ptytest

import (
	"bytes"
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/unix"
)

func unlockReplica(primary int) (string, error) {
	// Granting and unlocking take no argument, so the package's own wrapper does.
	if err := unix.IoctlSetInt(primary, unix.TIOCPTYGRANT, 0); err != nil {
		return "", fmt.Errorf("ptytest: grant the pty: %w", err)
	}
	if err := unix.IoctlSetInt(primary, unix.TIOCPTYUNLK, 0); err != nil {
		return "", fmt.Errorf("ptytest: unlock the pty: %w", err)
	}

	// Asking the replica's name does take one — a buffer — and x/sys/unix has no
	// typed wrapper for this particular ioctl, so there is nothing to call but the
	// syscall. The deprecation asks for a libSystem wrapper that the package does
	// not offer here; the alternative is not using a pty on macOS at all.
	var name [128]byte
	//nolint:staticcheck,gosec // SA1019/G103: no wrapper exists for TIOCPTYGNAME, which needs a buffer.
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(primary), unix.TIOCPTYGNAME,
		uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
		return "", fmt.Errorf("ptytest: name the replica: %w", errno)
	}
	end := bytes.IndexByte(name[:], 0)
	if end <= 0 {
		return "", errors.New("ptytest: the replica has no name")
	}
	return string(name[:end]), nil
}
