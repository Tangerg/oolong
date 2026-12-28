package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func build(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "streaming")
	if os.PathSeparator == '\\' {
		binary += ".exe"
	}
	//nolint:gosec // G204: the arguments are this test's own, not a caller's.
	out, err := exec.CommandContext(t.Context(), "go", "build", "-o", binary, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("building the example: %v\n%s", err, out)
	}
	return binary
}

func start(t *testing.T) *ptytest.Session {
	t.Helper()
	if !ptytest.Supported() {
		t.Skip("no pty on this platform")
	}
	session, err := ptytest.Start(
		t.Context(),
		ptytest.Config{Size: openingSize},
		build(t),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

var openingSize = ptytest.Size{Cols: 60, Rows: 20}

// settle is long because a loaded machine can be slow. A test that passes does not wait for
// it.
const settle = 30 * time.Second

// Published text may have left the screen already.
func waitForOutput(t *testing.T, s *ptytest.Session, tokens ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), settle)
	defer cancel()
	if err := s.Transcript().WaitFor(ctx, tokens...); err != nil {
		t.Fatal(err)
	}
}

func quiesce(t *testing.T, s *ptytest.Session) int {
	t.Helper()
	const still = 250 * time.Millisecond
	deadline := time.Now().Add(settle)
	last, quietSince := -1, time.Now()
	for time.Now().Before(deadline) {
		switch n := len(s.Transcript().Bytes()); {
		case n != last:
			last, quietSince = n, time.Now()
		case time.Since(quietSince) >= still:
			return n
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the interface was still writing after %v", settle)
	return 0
}

func TestTheInterfaceIsUpBeforeAnybodyTypes(t *testing.T) {
	waitForScreen(t, start(t), "Ask something")
}

// The title of a dialog can arrive before the rest of its frame, so wait for the screen and
// not for the output.
func waitForScreen(t *testing.T, s *ptytest.Session, tokens ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), settle)
	defer cancel()
	if _, err := s.Transcript().WaitForScreen(ctx, tokens...); err != nil {
		t.Fatal(err)
	}
}

func approvePromptOnScreen(t *testing.T, s *ptytest.Session) {
	t.Helper()
	waitForScreen(t, s, "Approve prompt")
	// The dialog takes input only after its frame was written, which a redraw at another
	// size proves.
	size := openingSize
	size.Cols++
	if err := s.Resize(size); err != nil {
		t.Fatalf("s.Resize: %v", err)
	}
	waitForScreen(t, s, "Approve prompt", "Send this prompt?")
	if _, err := io.WriteString(s, "\r"); err != nil {
		t.Fatalf("io.WriteString: %v", err)
	}
}

func TestTypingAndSendingReachesTheTerminal(t *testing.T) {
	s := start(t)
	waitForScreen(t, s, "Ask something")
	if _, err := io.WriteString(s, "what is this"); err != nil {
		t.Fatalf("io.WriteString: %v", err)
	}
	waitForScreen(t, s, "what is this")
	if _, err := io.WriteString(s, "\r"); err != nil {
		t.Fatalf("io.WriteString: %v", err)
	}
	approvePromptOnScreen(t, s)
	waitForOutput(t, s, "you", "Streaming first")
}

func TestTheSessionGivesTheTerminalBack(t *testing.T) {
	s := start(t)
	waitForScreen(t, s, "Ask something")
	if _, err := io.WriteString(s, "\x03"); err != nil { // Ctrl+C
		t.Fatalf("io.WriteString: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), settle)
	defer cancel()
	if err := s.Wait(ctx); err != nil {
		t.Fatalf("the program did not exit: %v", err)
	}

	if err := s.Drain(ctx); err != nil {
		t.Fatalf("s.Drain: %v", err)
	}
	transcript := s.Transcript().Bytes()
	ptytest.RequireSymmetricModes(t, transcript,
		ptytest.Mode{Name: "bracketed paste", On: "\x1b[?2004h", Off: "\x1b[?2004l"},
	)
	ptytest.RequireNotContains(t, transcript, "\x1b[?1049h")
	ptytest.RequireContains(t, transcript, "\x1b[?25h")
}

func TestAnIdleInterfaceGoesQuiet(t *testing.T) {
	s := start(t)
	waitForScreen(t, s, "Ask something")
	settled := quiesce(t, s)
	time.Sleep(700 * time.Millisecond)
	if grew := len(s.Transcript().Bytes()) - settled; grew != 0 {
		t.Fatalf("an idle interface wrote %d more bytes, want silence", grew)
	}
}

func TestResizingRepaintsRatherThanCorrupting(t *testing.T) {
	s := start(t)
	waitForScreen(t, s, "Ask something")
	quiesce(t, s)
	if err := s.Resize(ptytest.Size{Cols: 40, Rows: 20}); err != nil {
		t.Fatal(err)
	}
	waitForScreen(t, s, "Ask something")
}

func TestWhatWasPrintedSurvivesTheProgram(t *testing.T) {
	s := start(t)
	waitForScreen(t, s, "Ask something")
	if _, err := io.WriteString(s, "hello there\r"); err != nil {
		t.Fatalf("io.WriteString: %v", err)
	}
	approvePromptOnScreen(t, s)
	waitForOutput(t, s, "complete", "When this paragraph finishes")
	if _, err := io.WriteString(s, "\x03"); err != nil {
		t.Fatalf("io.WriteString: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), settle)
	defer cancel()
	if err := s.Wait(ctx); err != nil {
		t.Fatalf("s.Wait: %v", err)
	}
	if err := s.Drain(ctx); err != nil {
		t.Fatalf("s.Drain: %v", err)
	}
	tail := s.Transcript().String()
	for _, erase := range []string{"\x1b[2J", "\x1b[3J"} {
		if strings.Contains(tail, erase) {
			t.Fatalf("the session erased the terminal with %q on its way out", erase)
		}
	}
}
