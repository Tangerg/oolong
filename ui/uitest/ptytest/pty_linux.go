//go:build linux

package ptytest

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func unlockReplica(primary int) (string, error) {
	if err := unix.IoctlSetPointerInt(primary, unix.TIOCSPTLCK, 0); err != nil {
		return "", fmt.Errorf("ptytest: unlock the pty: %w", err)
	}
	index, err := unix.IoctlGetInt(primary, unix.TIOCGPTN)
	if err != nil {
		return "", fmt.Errorf("ptytest: number the replica: %w", err)
	}
	return fmt.Sprintf("/dev/pts/%d", index), nil
}
