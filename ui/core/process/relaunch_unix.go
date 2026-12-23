//go:build unix

package process

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
)

func relaunch(cmd *exec.Cmd) (int, error) {
	// Environ silently drops an entry that contains NUL. An override must fail instead.
	for _, entry := range cmd.Env {
		if strings.IndexByte(entry, 0) >= 0 {
			return 0, &os.PathError{Op: "exec", Path: cmd.Path, Err: syscall.EINVAL}
		}
	}
	if err := syscall.Exec(cmd.Path, cmd.Args, cmd.Environ()); err != nil { //nolint:gosec // The caller owns the foreground executable and its argument vector.
		return 0, &os.PathError{Op: "exec", Path: cmd.Path, Err: err}
	}
	return 0, nil
}
