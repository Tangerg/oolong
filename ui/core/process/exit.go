// Package process runs and ends whole process trees. On Unix the exit of a child is
// observed without reaping it, so its ID stays reserved until the last signal. On
// Windows a job contains the tree from its creation.
package process

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// ExitError is how a child ended. It has not been reaped: the caller still waits through
// its os.Process or exec.Cmd. A signaled child has Code -1.
type ExitError struct {
	Code   int
	Signal os.Signal
}

func (e *ExitError) Error() string {
	if e.Signal != nil {
		return "process: " + e.Signal.String()
	}
	return fmt.Sprintf("process: exit status %d", e.Code)
}

// Supported reports whether [WaitExit] works on this system. Windows jobs do not need it.
func Supported() bool { return supported }

// WaitExit waits for child without reaping it, which keeps its PID reserved. The caller
// must reap it and must not enable automatic reaping through SIGCHLD. To end the wait
// early, signal the child.
func WaitExit(child *os.Process) error {
	if child == nil || child.Pid <= 0 {
		return fmt.Errorf("process: observe child exit: %w", os.ErrInvalid)
	}
	for {
		code, signal, err := observeExit(child.Pid)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return fmt.Errorf("process: observe child exit: %w", err)
		}
		if code == 0 && signal == nil {
			return nil
		}
		return &ExitError{Code: code, Signal: signal}
	}
}
