//go:build unix

package process

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
)

func relaunch(cmd *exec.Cmd) (int, error) {
	// Environ applies os/exec's last-value rule but omits entries containing NUL.
	// An invalid override must fail the launch before it can disappear.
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
