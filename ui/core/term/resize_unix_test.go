//go:build unix

package term_test

import (
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func resizeAndNotify(t *testing.T, replica *os.File, size ptytest.Size) {
	t.Helper()
	testcheck.NoError(t, ptytest.SetSize(replica, size))
	// The PTY is not the controlling terminal of the test, so send the signal that the
	// kernel would send.
	testcheck.NoError(t, unix.Kill(os.Getpid(), unix.SIGWINCH))
}

func TestATerminalReportsALaterResize(t *testing.T) {
	_, replica := pty(t)
	tty, err := term.OpenOn(replica, replica, term.Config{}, nil)
	if err != nil {
		t.Fatalf("opening a pty as a terminal: %v", err)
	}
	t.Cleanup(func() { _ = tty.Close() })
	<-tty.Input().Events() // the opening size

	width, height, err := tty.Size()
	if err != nil {
		t.Fatalf("asking the opening size: %v", err)
	}
	wantWidth, wantHeight := width+1, height+1
	resizeAndNotify(t, replica, ptytest.Size{Cols: wantWidth, Rows: wantHeight})

	select {
	case event := <-tty.Input().Events():
		resized, ok := event.(input.Resize)
		if !ok {
			t.Fatalf("event after resize = %#v, want input.Resize", event)
		}
		if resized.Width != wantWidth || resized.Height != wantHeight {
			t.Fatalf("resize = %dx%d, want %dx%d", resized.Width, resized.Height, wantWidth, wantHeight)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a later terminal resize never reached the event stream")
	}
}

func TestASizeChangeWhileOpeningIsNotLost(t *testing.T) {
	primary, replica := pty(t)
	testcheck.NoError(t, ptytest.SetSize(replica, ptytest.Size{Cols: 80, Rows: 24}))

	opened := make(chan *term.Terminal, 1)
	failed := make(chan error, 1)
	go func() {
		tty, err := term.OpenOn(replica, replica,
			term.Config{Features: term.Features{Probe: true}}, os.LookupEnv)
		if err != nil {
			failed <- err
			return
		}
		opened <- tty
	}()

	// The last query shows that Open is waiting for the answers.
	awaitOutput(t, primary, ansi.QueryPrimaryAttributes)
	resizeAndNotify(t, replica, ptytest.Size{Cols: 100, Rows: 30})
	select {
	case <-opened:
		t.Fatal("opening finished before its probe was answered")
	case err := <-failed:
		t.Fatalf("opening a pty as a terminal: %v", err)
	default:
	}
	if _, err := primary.WriteString(ansi.CSI + "?62c"); err != nil {
		t.Fatalf("primary.WriteString: %v", err)
	}

	var tty *term.Terminal
	select {
	case tty = <-opened:
	case err := <-failed:
		t.Fatalf("opening a pty as a terminal: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("opening the terminal never finished")
	}
	t.Cleanup(func() { _ = tty.Close() })

	for {
		ev, ok := next(t, tty)
		if !ok {
			t.Fatal("the size change during startup never arrived")
		}
		resized, ok := ev.(input.Resize)
		if !ok {
			continue
		}
		if resized == (input.Resize{Width: 100, Height: 30}) {
			return
		}
	}
}
