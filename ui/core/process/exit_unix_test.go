//go:build unix

package process_test

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/process"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestStoppedChildRemainsUnfinished(t *testing.T) {
	if !process.Supported() {
		t.Skip("non-reaping observation is unsupported")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	// On a BSD syscall.WaitStatus reads SIGSTOP as a continuation, so use SIGTSTP. That
	// does not stop a process in an orphaned group, so the child gets a group of its own.
	cmd := exec.CommandContext(ctx, "sh", "-c", "kill -TSTP $$; exit 0")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	testcheck.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	var status syscall.WaitStatus
	for {
		pid, err := syscall.Wait4(cmd.Process.Pid, &status, syscall.WUNTRACED, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil || pid != cmd.Process.Pid || !status.Stopped() || status.StopSignal() != syscall.SIGTSTP {
			t.Fatalf("child did not stop: pid=%d status=%v error=%v", pid, status, err)
		}
		break
	}
	observed := make(chan error, 1)
	go func() { observed <- process.WaitExit(cmd.Process) }()
	select {
	case err := <-observed:
		t.Fatalf("a stopped child was reported finished: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	testcheck.NoError(t, cmd.Process.Signal(syscall.SIGCONT))
	select {
	case err := <-observed:
		testcheck.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("continued child did not finish")
	}
}
