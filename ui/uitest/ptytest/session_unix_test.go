//go:build darwin || linux

package ptytest_test

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func TestWaitReservesTheLeaderIdentityUntilClose(t *testing.T) {
	needPTY(t)
	session, err := ptytest.Start(t.Context(), ptytest.Config{}, "sh", "-c", `printf 'descendant %d\n' "$$"`)
	testcheck.NoError(t, err)
	defer func() { _ = session.Close() }()
	waitFor(t, session.Transcript(), "descendant ")
	pid := reportedPID(t, session.Transcript().String())
	testcheck.NoError(t, session.Wait(t.Context()))
	if !alive(pid) {
		t.Fatal("Wait released the leader's numeric identity before group cleanup")
	}
	testcheck.NoError(t, session.Close())
}

func TestClosingEndsTheWholeSessionItStarted(t *testing.T) {
	needPTY(t)
	// Both processes ignore the hangup, so that only SIGKILL can end them.
	s, err := ptytest.Start(t.Context(), ptytest.Config{}, "sh", "-c",
		`trap '' HUP; sleep 300 & printf 'descendant %d\n' "$!"; exec sleep 300`)
	testcheck.NoError(t, err)
	waitFor(t, s.Transcript(), "descendant ")
	descendant := reportedPID(t, s.Transcript().String())

	closed := make(chan error, 1)
	go func() { closed <- s.Close() }()
	select {
	case err := <-closed:
		exit, exited := errors.AsType[*exec.ExitError](err)
		if !exited || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
			t.Fatalf("Close: %v, want process killed by SIGKILL", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Close did not return while a descendant held the terminal")
	}

	deadline := time.Now().Add(10 * time.Second)
	for alive(descendant) {
		if time.Now().After(deadline) {
			t.Fatalf("process %d outlived the session that started it", descendant)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestClosingEndsTheSessionAProgramLeftBehind(t *testing.T) {
	needPTY(t)
	s, err := ptytest.Start(t.Context(), ptytest.Config{Dir: t.TempDir()}, "sh", "-c",
		`(trap '' HUP; touch ready; sleep 300 & wait) & pid=$!; while ! test -e ready; do sleep 0.01; done; printf 'descendant %d\n' "$pid"; exit 0`)
	testcheck.NoError(t, err)
	defer func() { _ = s.Close() }()
	waitFor(t, s.Transcript(), "descendant ")
	descendant := reportedPID(t, s.Transcript().String())
	if err := s.Wait(t.Context()); err != nil {
		t.Fatalf("waiting for the program: %v", err)
	}
	if !alive(descendant) {
		t.Fatal("the ready descendant did not outlive the program that started it")
	}

	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for alive(descendant) {
		if time.Now().After(deadline) {
			t.Fatalf("process %d outlived the session that started it", descendant)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The leader exits only after its child ignores the hangup, so that the replica stays open.
func TestCancellationAfterTheLeaderExitsClosesTheSession(t *testing.T) {
	needPTY(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s, err := ptytest.Start(ctx, ptytest.Config{Dir: t.TempDir()}, "sh", "-c",
		`(trap '' HUP; touch ready; exec sleep 300) & pid=$!; while ! test -e ready; do sleep 0.01; done; printf 'descendant %d\n' "$pid"`)
	testcheck.NoError(t, err)
	defer func() { _ = s.Close() }()
	deadline, end := context.WithTimeout(t.Context(), 5*time.Second)
	defer end()
	waitFor(t, s.Transcript(), "descendant ")
	descendant := reportedPID(t, s.Transcript().String())
	testcheck.NoError(t, s.Wait(deadline))
	if err := s.Resize(ptytest.Size{Cols: 41, Rows: 13}); err != nil {
		t.Fatalf("resize after the session leader exited: %v", err)
	}
	cancel()
	if err := s.Drain(deadline); err != nil {
		t.Fatalf("context ended but the session is still holding the terminal: %v", err)
	}
	for alive(descendant) {
		select {
		case <-deadline.Done():
			t.Fatalf("descendant %d outlived cancellation", descendant)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func reportedPID(t *testing.T, transcript string) int {
	t.Helper()
	_, rest, ok := strings.Cut(transcript, "descendant ")
	if !ok {
		t.Fatalf("the descendant did not report itself: %q", transcript)
	}
	digits := strings.TrimSpace(strings.SplitN(rest, "\n", 2)[0])
	pid, err := strconv.Atoi(digits)
	if err != nil || pid <= 1 {
		t.Fatalf("the descendant reported %q", digits)
	}
	return pid
}

// Signal 0 only checks whether the process exists.
func alive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}
