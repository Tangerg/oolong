package process

import (
	"fmt"
	"os"
	"os/exec"
)

// Relaunch hands the foreground to argv and inherits its standard streams.
// Restore the terminal and finish cleanup first. On Unix success replaces the
// current process. Windows waits for the child and returns its exit code.
// Nil env inherits the environment. Otherwise the last value for each name wins.
// A launch failure wraps its underlying error.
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
