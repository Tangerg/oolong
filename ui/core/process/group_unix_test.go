//go:build darwin || linux || dragonfly || freebsd || netbsd

package process_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/process"
)

const processGroupTestTimeout = 5 * time.Second

func TestSignalGroupAcceptsAnExitedUnreapedLeader(t *testing.T) {
	command := exec.CommandContext(t.Context(), "sh", "-c", "exit 0")
	startProcessGroup(t, command)
	if err := process.WaitExit(command.Process); err != nil {
		t.Fatal(err)
	}
	if err := process.SignalGroup(command.Process, syscall.SIGKILL); err != nil {
		t.Fatalf("completed group needed no further signal: %v", err)
	}
	if err := process.WaitExit(command.Process); err != nil {
		t.Fatalf("signaling consumed the leader's exit: %v", err)
	}
}

func TestSignalGroupTerminatesDescendantsBeforeReapingTheLeader(t *testing.T) {
	command := exec.CommandContext(t.Context(), "sh", "-c", "sh -c 'printf \"ready\\n\"; exec sleep 60' & wait")
	output := startProcessGroup(t, command)
	reader := bufio.NewReader(output)
	if ready, err := reader.ReadString('\n'); err != nil || ready != "ready\n" {
		t.Fatalf("descendant startup = %q, %v", ready, err)
	}
	if err := process.SignalGroup(command.Process, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	// The descendant inherits this pipe. EOF proves it released its descriptor
	// without consulting a numeric PID that its own parent might already reap.
	if _, err := io.ReadAll(reader); err != nil {
		t.Fatalf("descendant retained the group's output after termination: %v", err)
	}
	err := process.WaitExit(command.Process)
	exit, exited := errors.AsType[*process.ExitError](err)
	if !exited || exit.Signal != syscall.SIGKILL {
		t.Fatalf("leader exit = %v, want SIGKILL", err)
	}
}

func startProcessGroup(t *testing.T, command *exec.Cmd) *os.File {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close(); _ = writer.Close() })
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Stdout = writer
	if err = command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		_ = command.Wait()
	})
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err = reader.SetReadDeadline(time.Now().Add(processGroupTestTimeout)); err != nil {
		t.Fatal(err)
	}
	return reader
}

func TestRunGroupReportsTheLeaderExit(t *testing.T) {
	err := process.RunGroup(t.Context(), shell("exit 3"), 0)
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != 3 {
		t.Fatalf("exit = %v, want status 3", err)
	}
}

func TestRunGroupDoesNotStartAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancelCause(t.Context())
	cause := errors.New("command withdrawn")
	cancel(cause)
	cmd := shell("exit 0")
	if err := process.RunGroup(ctx, cmd, 0); !errors.Is(err, cause) || cmd.Process != nil {
		t.Fatalf("cancelled start created process %v, returned %v", cmd.Process, err)
	}
}

// A descendant that inherited the output would keep Wait copying forever; the
// group ends with its leader, so the run returns without any drain delay.
func TestRunGroupEndsDescendantsThatHoldItsOutput(t *testing.T) {
	var output strings.Builder
	cmd := shell("sleep 60 & echo done")
	cmd.Stdout = &output
	if err := process.RunGroup(t.Context(), cmd, 0); err != nil {
		t.Fatal(err)
	}
	if output.String() != "done\n" {
		t.Fatalf("output = %q", output.String())
	}
}

func TestRunGroupInterruptsBeforeKillingOnCancellation(t *testing.T) {
	for _, test := range []struct {
		name     string
		grace    time.Duration
		trap     string
		exitCode int
	}{
		{"handled", processGroupTestTimeout, "exit 0", 0},
		{"grace", processGroupTestTimeout, "exit 7", 7},
		{"no grace", 0, "exit 7", -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = reader.Close() })
			cmd := shell(`trap "` + test.trap + `" INT; echo ready; while :; do sleep 0.01; done`)
			cmd.Stdout = writer
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)
			go func() { done <- process.RunGroup(ctx, cmd, test.grace) }()
			if ready, readErr := bufio.NewReader(reader).ReadString('\n'); readErr != nil || ready != "ready\n" {
				t.Fatalf("startup = %q, %v", ready, readErr)
			}
			cancel()
			err = <-done
			_ = writer.Close()
			if cmd.ProcessState.ExitCode() != test.exitCode || (err == nil) != (test.exitCode == 0) {
				t.Fatalf("cancelled run = %v, %v; want exit code %d", cmd.ProcessState, err, test.exitCode)
			}
			if test.exitCode < 0 && cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
				t.Fatalf("cancelled run = %v, want SIGKILL", cmd.ProcessState)
			}
		})
	}
}

// shell leaves cancellation to RunGroup, which signals the whole group rather than
// only the leader as CommandContext would.
func shell(script string) *exec.Cmd {
	return exec.Command("sh", "-c", script) //nolint:noctx,gosec // RunGroup owns cancellation; every script is a test constant.
}
