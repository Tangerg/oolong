package term

import (
	"unsafe"

	"golang.org/x/sys/unix"
)

func suspendProcess() error {
	// A nil new mask only reads the current one. x/sys has no wrapper for sigprocmask.
	var mask unix.Sigset_t
	//nolint:gosec // G103: x/sys's FreeBSD sigset_t storage remains live through this synchronous read-only syscall; no wrapper is available.
	if _, _, errno := unix.RawSyscall(unix.SYS_SIGPROCMASK, 0, 0, uintptr(unsafe.Pointer(&mask))); errno != 0 {
		return errno
	}
	if mask.Val[0]&(1<<(unix.SIGTSTP-1)) != 0 {
		return errSuspendSignalBlocked
	}
	// FreeBSD delivers the signal to the calling thread unless that blocks it, so the
	// process stops before kill returns.
	return unix.Kill(unix.Getpid(), unix.SIGTSTP)
}
