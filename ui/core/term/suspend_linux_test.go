package term_test

import (
	"testing"

	"golang.org/x/sys/unix"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func blockSuspendSignal(t *testing.T) func() {
	t.Helper()
	var mask, previous unix.Sigset_t
	mask.Val[0] = 1 << (unix.SIGTSTP - 1)
	testcheck.NoError(t, unix.PthreadSigmask(unix.SIG_BLOCK, &mask, &previous))
	return func() {
		if err := unix.PthreadSigmask(unix.SIG_SETMASK, &previous, nil); err != nil {
			t.Errorf("restore thread signal mask: %v", err)
		}
	}
}
