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

// RunGroup starts cmd as the leader of a new process group, waits for the leader
// and ends the whole group before reaping it, so descendants cannot outlive the
// run or keep its output pipes open. Construct cmd with [exec.Command]. RunGroup owns
// cancellation and cmd.SysProcAttr. A cancelled context prevents startup. When ctx ends
// first the group receives SIGINT and, after grace, SIGKILL; a zero grace kills at
// once. The result joins the leader's exit with any signal failure; the caller
// owns ctx and reports its cause.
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
	// Every group signal finishes before reaping can release the numeric group ID.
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
		// Failed observation cannot authorize another numeric signal or wait.
		// Release invalidates the handle; Wait then only joins Cmd's bounded pipes.
		released := cmd.Process.Release()
		_ = cmd.Wait()
		return errors.Join(observed, released)
	}
	// The unreaped leader reserves the group ID until this final signal completes.
	killed := SignalGroup(cmd.Process, syscall.SIGKILL)
	return errors.Join(killed, cmd.Wait())
}
