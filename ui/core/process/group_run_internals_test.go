//go:build darwin || linux || dragonfly || freebsd || netbsd

package process

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestLostExitIdentityCannotAuthorizeAGroupSignal(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "sh", "-c", "read ending")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	input, err := cmd.StdinPipe()
	testcheck.NoError(t, err)
	t.Cleanup(func() { _ = input.Close() })
	if err = cmd.Start(); err != nil {
		t.Fatalf("cmd.Start: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	// staleProcess stands for an earlier process with the same ID.
	staleProcess, err := os.FindProcess(cmd.Process.Pid)
	testcheck.NoError(t, err)
	stale := &exec.Cmd{Process: staleProcess}
	if err := finishGroup(stale, syscall.ECHILD); !errors.Is(err, syscall.ECHILD) {
		t.Fatalf("lost ownership was hidden: %v", err)
	}
	if _, err := input.Write([]byte("finish\n")); err != nil {
		t.Fatalf("input.Write: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("cleanup acted on the replacement group: %v", err)
	}
}
