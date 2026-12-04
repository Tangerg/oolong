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
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func resizeAndNotify(t *testing.T, replica *os.File, size ptytest.Size) {
	t.Helper()
	if err := ptytest.SetSize(replica, size); err != nil {
		t.Fatal(err)
	}
	// The replica is not the test process's controlling terminal. Deliver the
	// signal the kernel would send to a real foreground process group.
	if err := unix.Kill(os.Getpid(), unix.SIGWINCH); err != nil {
		t.Fatal(err)
	}
}

func TestATerminalReportsALaterResize(t *testing.T) {
	_, replica := pty(t)
	tty, err := term.OpenOn(replica, replica, term.Config{}, nil)
	if err != nil {
		t.Fatalf("opening a pty as a terminal: %v", err)
	}
	t.Cleanup(func() { _ = tty.Close() })
	<-tty.Input().Events() // opening geometry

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

// TestASizeChangeWhileOpeningIsNotLost is why the resize subscription is taken out
// before the opening size is measured.
//
// Between measuring and subscribing, the signal goes to the default handler, which
// ignores it. The probe puts a fifth of a second in that gap, and a window resized
// during it would be one nothing ever reported: the session would draw at the size
// it was started with until some later, unrelated change happened to correct it.
func TestASizeChangeWhileOpeningIsNotLost(t *testing.T) {
	primary, replica := pty(t)
	if err := ptytest.SetSize(replica, ptytest.Size{Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}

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

	// The probe's last query reaching the far end proves the start is waiting for
	// answers, so the resize lands inside the window this test is about.
	awaitOutput(t, primary, ansi.QueryPrimaryAttributes)
	resizeAndNotify(t, replica, ptytest.Size{Cols: 100, Rows: 30})
	select {
	case <-opened:
		t.Fatal("opening finished before its probe was answered")
	case err := <-failed:
		t.Fatalf("opening a pty as a terminal: %v", err)
	default:
	}
	// Answering the last query ends the probe without waiting out its grace.
	if _, err := primary.WriteString(ansi.CSI + "?62c"); err != nil {
		t.Fatal(err)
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
