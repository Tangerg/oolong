//go:build unix

package term

import (
	"errors"
	"fmt"
	"runtime"
)

var errSuspendSignalBlocked = fmt.Errorf("SIGTSTP is blocked on the calling thread: %w", errors.ErrUnsupported)

// Suspend stops the process with SIGTSTP and returns when it is continued. Call it
// inside [Terminal.Hand]. It returns [errors.ErrUnsupported] if the signal is blocked or
// cannot be delivered before the call returns. A process that ignores or handles
// SIGTSTP, or whose process group is orphaned, keeps running.
func Suspend() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := suspendProcess(); err != nil {
		return fmt.Errorf("term: suspend: %w", err)
	}
	return nil
}
