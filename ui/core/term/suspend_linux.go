package term

import "golang.org/x/sys/unix"

func suspendProcess() error {
	var mask unix.Sigset_t
	if err := unix.PthreadSigmask(unix.SIG_SETMASK, nil, &mask); err != nil {
		return err
	}
	if mask.Val[0]&(1<<(unix.SIGTSTP-1)) != 0 {
		return errSuspendSignalBlocked
	}
	// A signal to the whole process may stop it after kill has returned, and Hand would
	// take the terminal back too early. The caller has locked this thread.
	return unix.Tgkill(unix.Getpid(), unix.Gettid(), unix.SIGTSTP)
}
