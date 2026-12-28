package ptytest_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func needPTY(t *testing.T) {
	t.Helper()
	if !ptytest.Supported() {
		t.Skip("no pty on this platform")
	}
}

func waitFor(t *testing.T, transcript *ptytest.Transcript, tokens ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	testcheck.NoError(t, transcript.WaitFor(ctx, tokens...))
}

func TestASessionCapturesWhatTheCommandWrote(t *testing.T) {
	needPTY(t)
	s, err := ptytest.Start(t.Context(), ptytest.Config{}, "echo", "hello from a pty")
	testcheck.NoError(t, err)
	defer func() { _ = s.Close() }()

	waitFor(t, s.Transcript(), "hello from a pty")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := s.Wait(ctx); err != nil {
		t.Fatalf("waiting for a command that exits cleanly: %v", err)
	}
}

func TestASessionSendsWhatIsTyped(t *testing.T) {
	needPTY(t)
	// The line discipline echoes typed text itself. Only the child can change its case.
	s, err := ptytest.Start(t.Context(), ptytest.Config{}, "tr", "a-z", "A-Z")
	testcheck.NoError(t, err)
	defer func() { _ = s.Close() }()

	if _, err := io.WriteString(s, "typed and echoed\n"); err != nil {
		t.Fatalf("io.WriteString: %v", err)
	}
	waitFor(t, s.Transcript(), "TYPED AND ECHOED")
}

func TestAnEnvironmentGivenReplacesTheOneInherited(t *testing.T) {
	needPTY(t)
	t.Setenv("OOLONG_PTYTEST_INHERITED", "from the parent")

	for _, test := range []struct {
		name string
		env  []string
		want string
	}{
		{"nil inherits", nil, "inherited=from the parent given="},
		{"empty replaces with nothing", []string{}, "inherited= given="},
		{"a value replaces", []string{"OOLONG_PTYTEST_GIVEN=from the config"}, "inherited= given=from the config"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, err := ptytest.Start(t.Context(), ptytest.Config{Env: test.env},
				"sh", "-c", `printf "inherited=%s given=%s\n" "$OOLONG_PTYTEST_INHERITED" "$OOLONG_PTYTEST_GIVEN"`)
			testcheck.NoError(t, err)
			defer func() { _ = s.Close() }()
			waitFor(t, s.Transcript(), test.want)
		})
	}
}

func TestASessionReportsTheSizeItWasGiven(t *testing.T) {
	needPTY(t)
	s, err := ptytest.Start(t.Context(), ptytest.Config{Size: ptytest.Size{Cols: 37, Rows: 11}}, "stty", "size")
	testcheck.NoError(t, err)
	defer func() { _ = s.Close() }()

	// stty prints the rows first.
	waitFor(t, s.Transcript(), "11 37")
}

func TestResizingIsRefusedForASizeATerminalCannotReport(t *testing.T) {
	needPTY(t)
	s, err := ptytest.Start(t.Context(), ptytest.Config{}, "cat")
	testcheck.NoError(t, err)
	defer func() { _ = s.Close() }()

	if err := s.Resize(ptytest.Size{Cols: 0, Rows: 0}); err == nil {
		t.Fatal("a terminal was collapsed to no size")
	}
}

func TestStartingSomethingThatIsNotThereFails(t *testing.T) {
	needPTY(t)
	if _, err := ptytest.Start(t.Context(), ptytest.Config{}, "this-command-does-not-exist-anywhere"); err == nil {
		t.Fatal("starting a command that does not exist succeeded")
	}
}

func TestStartingAtASizeATerminalCannotReportFails(t *testing.T) {
	if _, err := ptytest.Start(t.Context(), ptytest.Config{Size: ptytest.Size{Cols: -1, Rows: 5}}, "echo"); err == nil {
		t.Fatal("a pty was opened at a size that cannot be represented")
	}
}

func TestClosingTwiceIsSafe(t *testing.T) {
	needPTY(t)
	s, err := ptytest.Start(t.Context(), ptytest.Config{}, "cat")
	testcheck.NoError(t, err)
	_ = s.Close()
	_ = s.Close()
}

func TestClosingKillsSomethingStillRunning(t *testing.T) {
	needPTY(t)
	s, err := ptytest.Start(t.Context(), ptytest.Config{}, "cat")
	testcheck.NoError(t, err)
	done := make(chan struct{})
	go func() { defer close(done); _ = s.Close() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("closing a session did not stop the program it was running")
	}
}

func TestWaitGivesUpWhenItsContextDoes(t *testing.T) {
	needPTY(t)
	s, err := ptytest.Start(t.Context(), ptytest.Config{}, "cat")
	testcheck.NoError(t, err)
	defer func() { _ = s.Close() }()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	if err := s.Wait(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiting on a program that never exits gave %v, want a deadline", err)
	}
}

func TestWaitPreservesTheContextsCause(t *testing.T) {
	needPTY(t)
	s, err := ptytest.Start(t.Context(), ptytest.Config{}, "cat")
	testcheck.NoError(t, err)
	defer func() { _ = s.Close() }()

	want := errors.New("test stopped the session")
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(want)
	if err := s.Wait(ctx); !errors.Is(err, want) {
		t.Fatalf("waiting with a cause gave %v, want %v", err, want)
	}
}

func TestWriteSendsRawBytes(t *testing.T) {
	needPTY(t)
	s, err := ptytest.Start(t.Context(), ptytest.Config{}, "cat")
	testcheck.NoError(t, err)
	defer func() { _ = s.Close() }()

	n, err := s.Write([]byte("raw\n"))
	if err != nil || n != 4 {
		t.Fatalf("wrote %d bytes, %v", n, err)
	}
	waitFor(t, s.Transcript(), "raw")
}

func TestAnUnsupportedPlatformSaysSoRatherThanHanging(t *testing.T) {
	if ptytest.Supported() {
		t.Skip("this platform has a pty")
	}
	_, err := ptytest.Start(t.Context(), ptytest.Config{}, "echo")
	if !errors.Is(err, ptytest.ErrUnsupported) {
		t.Fatalf("= %v, want ptytest.ErrUnsupported", err)
	}
}

func TestDrainCapturesTheFinalOutputAfterWait(t *testing.T) {
	needPTY(t)
	s, err := ptytest.Start(t.Context(), ptytest.Config{}, "sh", "-c", "printf 'final-tail'")
	testcheck.NoError(t, err)
	defer func() { _ = s.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	testcheck.NoError(t, s.Wait(ctx))
	testcheck.NoError(t, s.Drain(ctx))
	if !strings.Contains(string(s.Transcript().Bytes()), "final-tail") {
		t.Fatal("final bytes missing")
	}
}

func TestMissingTranscriptTokenReportsEOFAsSoonAsOutputEnds(t *testing.T) {
	needPTY(t)
	session, err := ptytest.Start(t.Context(), ptytest.Config{}, "echo", "last")
	testcheck.NoError(t, err)
	defer func() { _ = session.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := session.Transcript().WaitFor(ctx, "missing"); !errors.Is(err, io.EOF) {
		t.Fatalf("missing token after the terminal closed: %v", err)
	}
	if err := session.Transcript().WaitFor(ctx, "last"); err != nil {
		t.Fatalf("final bytes disappeared: %v", err)
	}
}
