//go:build unix

package process

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// RunGroup starts cmd as the leader of a new process group and ends the whole group
// before it reaps the leader, so that no descendant outlives the run or holds its pipes
// open. Create cmd with [exec.Command]; RunGroup sets its cancellation and SysProcAttr.
//
// When ctx ends first, the group receives SIGINT and, after grace, SIGKILL. A ctx that
// has already ended starts nothing. The error joins the leader's exit with a failure to
// signal. Reporting the cause of ctx is up to the caller.
func RunGroup(ctx context.Context, cmd *exec.Cmd, grace time.Duration) error {
	if !supported {
		return errors.ErrUnsupported
	}
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	stopped := make(chan error, 1)
	go func() { stopped <- stopGroup(ctx, cmd.Process, grace, exited) }()
	observed := WaitExit(cmd.Process)
	close(exited)
	// Reaping releases the group ID, so every group signal comes before it.
	stopErr := <-stopped
	return errors.Join(stopErr, finishGroup(cmd, observed))
}

func stopGroup(ctx context.Context, leader *os.Process, grace time.Duration, exited <-chan struct{}) error {
	select {
	case <-exited:
		return nil
	case <-ctx.Done():
	}
	if grace <= 0 {
		return signalBeforeExit(leader, syscall.SIGKILL, exited)
	}
	interrupted := signalBeforeExit(leader, syscall.SIGINT, exited)
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-exited:
		return interrupted
	case <-timer.C:
		return errors.Join(interrupted, signalBeforeExit(leader, syscall.SIGKILL, exited))
	}
}

func signalBeforeExit(leader *os.Process, signal syscall.Signal, exited <-chan struct{}) error {
	select {
	case <-exited:
		return nil
	default:
		return SignalGroup(leader, signal)
	}
}

func finishGroup(cmd *exec.Cmd, observed error) error {
	if _, exited := errors.AsType[*ExitError](observed); observed != nil && !exited {
		// Without an observed exit no further signal or wait by number is safe. Release
		// invalidates the handle, and Wait then only joins the pipes of cmd.
		released := cmd.Process.Release()
		_ = cmd.Wait()
		return errors.Join(observed, released)
	}
	// The unreaped leader still reserves the group ID.
	killed := SignalGroup(cmd.Process, syscall.SIGKILL)
	return errors.Join(killed, cmd.Wait())
}
