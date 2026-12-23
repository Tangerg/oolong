package process

import (
	"fmt"
	"os"
	"os/exec"
)

// Relaunch hands the foreground and the standard streams to argv. Restore the terminal
// before calling it. On Unix it replaces this process and returns only on failure. Windows
// waits for the child and returns its exit code. A nil env is inherited; otherwise the last
// value of a name wins.
func Relaunch(argv, env []string) (int, error) {
	if len(argv) == 0 || argv[0] == "" {
		return 0, fmt.Errorf("process: relaunch needs a program: %w", os.ErrInvalid)
	}
	//nolint:noctx,gosec // The caller selects the executable. A replacement outlives this process's cancellation.
	cmd := exec.Command(argv[0], argv[1:]...)
	if cmd.Err != nil {
		return 0, cmd.Err
	}
	cmd.Env = env
	return relaunch(cmd)
}
