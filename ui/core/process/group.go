package process

import (
	"fmt"
	"os"
	"syscall"
)

// SignalGroup signals the process group of leader. The leader must not be reaped before
// SignalGroup returns, because that would release the group ID for reuse. A group that is
// gone, or whose members are all exiting, needs no signal and is no error.
func SignalGroup(leader *os.Process, signal syscall.Signal) error {
	if leader == nil || leader.Pid <= 1 {
		return fmt.Errorf("process: signal child group: %w", os.ErrInvalid)
	}
	err := signalGroup(leader.Pid, signal)
	//nolint:errorlint // Only a bare Kill error proves absence; inspection errors may be joined with EPERM.
	if err == nil || err == syscall.ESRCH {
		return nil
	}
	return fmt.Errorf("process: signal child group: %w", err)
}
