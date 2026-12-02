package term_test

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	xterm "golang.org/x/term"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/core/clipboard"
	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/term"
)

// A terminal is the one thing here that cannot be stood in for, so these open a
// real one. What is asserted is the lifecycle: that taking it over says what it
// means to, that it comes back the way it was found, and that the parts a caller
// touches work on a terminal that is not this process's own.

// pty opens a pty pair and closes both ends when the test is done, skipping
// where there is no pty to open.
//
// The opening itself lives in the platform files, which is where the syscalls
// are: a test file that named one could not be compiled on a platform without
// it, and this package is meant to build everywhere it claims to.
func pty(t *testing.T) (primary, replica *os.File) {
	t.Helper()
	primary, replica, err := openPTY()
	if err != nil {
		t.Skipf("no pty here: %v", err)
	}
	t.Cleanup(func() { _ = replica.Close(); _ = primary.Close() })
	return primary, replica
}

func open(t *testing.T, cfg term.Config) (*term.Terminal, *os.File) {
	t.Helper()
	primary, replica := pty(t)
	// The replica is the terminal, so that is the side the session takes over and
	// the primary is where a test watches from.
	tty, err := term.OpenOn(replica, replica, cfg, os.LookupEnv)
	if err != nil {
		t.Fatalf("opening a pty as a terminal: %v", err)
	}
	t.Cleanup(func() { _ = tty.Close() })
	return tty, primary
}

func TestOpeningSomethingThatIsNotATerminal(t *testing.T) {
	// The case a caller has to handle rather than force: a program whose output is
	// being piped wants to write text, not frames.
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := term.OpenOn(f, f, term.Config{}, nil); err == nil {
		t.Fatal("a file that is not a terminal was taken over")
	}
}

func TestOpeningRefusesRedirectedOutputEvenWithTerminalInput(t *testing.T) {
	_, replica := pty(t)
	out, err := os.CreateTemp(t.TempDir(), "redirected-output")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()

	if _, err := term.OpenOn(replica, out, term.Config{}, nil); !errors.Is(err, term.ErrNotTerminal) {
		t.Fatalf("OpenOn error = %v, want redirected output rejected", err)
	}
}

func TestOpenOnKeepsTheCapabilitiesOfItsTerminalEnvironment(t *testing.T) {
	_, replica := pty(t)
	values := map[string]string{
		"TERM": "xterm-256color", "TERM_PROGRAM": "iTerm.app", "LANG": "en_GB.UTF-8",
	}
	lookup := func(name string) (string, bool) {
		value, ok := values[name]
		return value, ok
	}

	tty, err := term.OpenOn(replica, replica, term.Config{}, lookup)
	if err != nil {
		t.Fatalf("opening a terminal with an explicit environment: %v", err)
	}
	t.Cleanup(func() { _ = tty.Close() })

	// A terminal's capabilities are session facts. Neither mutation of the adapter's
	// environment nor this process's unrelated environment may change them later.
	values["TERM_PROGRAM"] = "Apple_Terminal"
	values["TERM"] = "dumb"
	values["LANG"] = "C"
	t.Setenv("KITTY_WINDOW_ID", "1")
	if got := tty.Wheel(); got != (input.Wheel{Reports: 1, Rows: 1, Trackpad: 3}) {
		t.Errorf("wheel = %+v, want the explicit terminal environment", got)
	}
	if got := tty.Graphics(); got != graphics.ITerm2 {
		t.Errorf("graphics = %v, want iTerm2 from the explicit terminal environment", got)
	}
	if got := tty.Locale(); got != "en_GB.UTF-8" {
		t.Errorf("locale = %q, want the frozen explicit terminal environment", got)
	}
	if got := tty.Color(); got != grid.Depth256 {
		t.Errorf("color = %v, want the frozen explicit terminal environment", got)
	}
}

func TestASessionSaysWhatItIsTurningOn(t *testing.T) {
	tty, watch := open(t, term.Config{Features: term.Features{
		Mouse: true, Focus: true, Keyboard: term.KeyboardCompatible,
	}})

	seen := read(t, watch, 500*time.Millisecond)
	for name, seq := range map[string]string{
		"mouse":    "\x1b[?1003h",
		"focus":    "\x1b[?1004h",
		"keyboard": "\x1b[>5u",
		"paste":    "\x1b[?2004h",
	} {
		if !strings.Contains(seen, seq) {
			t.Errorf("%s was never turned on: %q", name, seen)
		}
	}
	// And not the alternate screen, which was not asked for.
	if strings.Contains(seen, "\x1b[?1049h") {
		t.Errorf("the alternate screen was taken without being asked for: %q", seen)
	}
	_ = tty
}

func TestASessionGivesTheTerminalBack(t *testing.T) {
	tty, watch := open(t, term.Config{Features: term.Features{Mouse: true}})
	read(t, watch, 300*time.Millisecond)

	if err := tty.Close(); err != nil {
		t.Fatalf("closing: %v", err)
	}
	seen := read(t, watch, 500*time.Millisecond)
	if !strings.Contains(seen, "\x1b[?1003l") {
		t.Errorf("the mouse was never released: %q", seen)
	}
	if !strings.Contains(seen, "\x1b[?2004l") {
		t.Errorf("bracketed paste was never turned off: %q", seen)
	}
	// Closing twice is safe, including from a deferred call on a failed path.
	if err := tty.Close(); err != nil {
		t.Fatalf("closing twice: %v", err)
	}
}

func TestCloseStillAttemptsRawModeRestoreAfterItsOutputFails(t *testing.T) {
	primary, replica := pty(t)
	tty, err := term.OpenOn(replica, replica, term.Config{Features: term.Features{Mouse: true}}, nil)
	if err != nil {
		t.Fatalf("opening a pty as a terminal: %v", err)
	}
	read(t, primary, 300*time.Millisecond)

	// Closing the underlying terminal injects failures into both independent teardown
	// steps. Close must attempt both and join their errors; stopping after the failed
	// leave sequence would strand a still-valid terminal in raw mode in the analogous
	// real failure.
	if closeErr := replica.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	err = tty.Close()
	if err == nil {
		t.Fatal("Close hid its teardown failures")
	}
	for _, step := range []string{"give the terminal back", "leave raw mode"} {
		if !strings.Contains(err.Error(), step) {
			t.Errorf("Close error %q does not include %q", err, step)
		}
	}
}

func TestATerminalReportsItsSizeAndItsOpeningResize(t *testing.T) {
	tty, _ := open(t, term.Config{})

	w, h, err := tty.Size()
	if err != nil {
		t.Fatalf("asking the size: %v", err)
	}
	if w < 0 || h < 0 {
		t.Fatalf("size = %dx%d", w, h)
	}
	// The size arrives as an event too, so a session learns it the same way it
	// learns about every later change.
	select {
	case ev := <-tty.Events():
		if _, ok := ev.(input.Resize); !ok {
			t.Fatalf("first event = %#v, want the opening size", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the opening size never arrived as an event")
	}
}

func TestATerminalReportsALaterResize(t *testing.T) {
	_, replica := pty(t)
	tty, err := term.OpenOn(replica, replica, term.Config{}, nil)
	if err != nil {
		t.Fatalf("opening a pty as a terminal: %v", err)
	}
	t.Cleanup(func() { _ = tty.Close() })
	<-tty.Events() // opening geometry

	width, height, err := tty.Size()
	if err != nil {
		t.Fatalf("asking the opening size: %v", err)
	}
	wantWidth, wantHeight := width+1, height+1
	if err := resizePTY(replica, wantWidth, wantHeight); err != nil {
		t.Skipf("no later resize source here: %v", err)
	}

	select {
	case event := <-tty.Events():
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

func TestATerminalsWriterReachesIt(t *testing.T) {
	tty, watch := open(t, term.Config{})
	read(t, watch, 200*time.Millisecond)

	s := grid.NewScreen(4, 1)
	s.Frame().Text(0, 0, "hi", grid.Style{})
	var frame frameBytes
	if err := s.Flush(&frame); err != nil {
		t.Fatal(err)
	}
	if _, err := tty.Writer().Queue(frame.b); err != nil {
		t.Error(err)
	}
	if err := tty.Writer().Drain(2 * time.Second); err != nil {
		t.Fatalf("the frame never reached the terminal: %v", err)
	}
	if seen := read(t, watch, 500*time.Millisecond); !strings.Contains(seen, "hi") {
		t.Fatalf("the terminal was sent %q, want the frame in it", seen)
	}
}

func TestKeystrokesTypedAtATerminalArriveAsEvents(t *testing.T) {
	tty, watch := open(t, term.Config{})
	<-tty.Events() // the opening size

	if _, err := watch.WriteString("k"); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-tty.Events():
		key, ok := ev.(input.Key)
		if !ok || key.Rune != 'k' {
			t.Fatalf("got %#v, want the keystroke", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the keystroke never arrived")
	}
}

// awaitOutput reads the far end until want has been written to it.
func awaitOutput(t *testing.T, f *os.File, want string) {
	t.Helper()
	if err := f.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var seen strings.Builder
	buf := make([]byte, 4096)
	for !strings.Contains(seen.String(), want) {
		n, err := f.Read(buf)
		seen.Write(buf[:n])
		if err != nil {
			t.Fatalf("waiting for %q after %q: %v", want, seen.String(), err)
		}
	}
}

func read(t *testing.T, f *os.File, within time.Duration) string {
	t.Helper()
	if err := f.SetReadDeadline(time.Now().Add(within)); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := f.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			return b.String()
		}
	}
}

type frameBytes struct{ b []byte }

func (f *frameBytes) Write(p []byte) (int, error) { f.b = append(f.b, p...); return len(p), nil }

func TestNestedHandoverCannotRestoreTheOuterChildsTerminal(t *testing.T) {
	tty, _ := open(t, term.Config{})
	var nested error
	called := false
	if err := tty.Hand(nil, func() error {
		nested = tty.Hand(func() error { called = true; return nil }, func() error { called = true; return nil })
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if called || !errors.Is(nested, term.ErrHandoverActive) {
		t.Fatal("nested Hand acquired and restored a terminal still owned by the outer child")
	}
}

func TestHandoverPreparationFailureDoesNotChangeModesOrRunTheChild(t *testing.T) {
	tty, primary := open(t, term.Config{AltScreen: true})
	read(t, primary, 200*time.Millisecond)
	cause := errors.New("finish interface failed")
	called := false
	err := tty.Hand(func() error { return cause }, func() error { called = true; return nil })
	if called || !errors.Is(err, cause) {
		t.Fatalf("failed preparation handed over: child=%v error=%v", called, err)
	}
	if output := read(t, primary, 50*time.Millisecond); strings.Contains(output, "\x1b[?1049l") {
		t.Fatalf("preparation failure released interface modes: %q", output)
	}
	if err := tty.Hand(nil, func() error { called = true; return nil }); err != nil || !called {
		t.Fatalf("preparation failure retained its claim: child=%v error=%v", called, err)
	}
}

func TestClosingDuringHandoverCannotReenterTerminalModes(t *testing.T) {
	tty, primary := open(t, term.Config{AltScreen: true})
	read(t, primary, 100*time.Millisecond)
	err := tty.Hand(nil, func() error { return tty.Close() })
	if !errors.Is(err, term.ErrClosed) {
		t.Fatalf("Hand after child closed session = %v, want ErrClosed", err)
	}
	if output := read(t, primary, 100*time.Millisecond); strings.Contains(output, "\x1b[?1049h") {
		t.Fatalf("closed session reentered alternate screen: %q", output)
	}
	called := false
	if err := tty.Hand(nil, func() error { called = true; return nil }); called || !errors.Is(err, term.ErrClosed) {
		t.Fatalf("Hand on closed session called child = %v, error = %v", called, err)
	}
}

func TestClosingASessionInAChildLeavesTheChildsTerminalAlone(t *testing.T) {
	primary, replica := pty(t)
	fd := int(replica.Fd())
	tty, openErr := term.OpenOn(replica, replica, term.Config{AltScreen: true, Features: term.Features{Keyboard: term.KeyboardCompatible}}, nil)
	if openErr != nil {
		t.Fatal(openErr)
	}
	t.Cleanup(func() { _ = tty.Close() })
	if err := tty.SetTitle("session"); err != nil {
		t.Fatal(err)
	}
	handErr := tty.Hand(nil, func() error {
		read(t, primary, 50*time.Millisecond) // Discard the session's acquisition and release.
		original, err := xterm.MakeRaw(fd)
		if err != nil {
			return err
		}
		defer func() { _ = xterm.Restore(fd, original) }()
		child, err := xterm.GetState(fd)
		if err != nil {
			return err
		}
		if closeErr := tty.Close(); closeErr != nil {
			return closeErr
		}
		state, err := xterm.GetState(fd)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(state, child) {
			t.Error("session teardown replaced the child's terminal settings")
		}
		if output := read(t, primary, 50*time.Millisecond); output != "" {
			t.Errorf("session teardown wrote into the child's terminal: %q", output)
		}
		return nil
	})
	if !errors.Is(handErr, term.ErrClosed) {
		t.Fatalf("Hand on a session closed by its child: %v", handErr)
	}
}

func TestConcurrentHandoverCannotReplaceAnActiveClaim(t *testing.T) {
	tty, _ := open(t, term.Config{})
	entered, finish := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- tty.Hand(nil, func() error { close(entered); <-finish; return nil })
	}()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("first Hand did not run its child: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("first Hand did not enter its child")
	}
	called := false
	err := tty.Hand(nil, func() error { called = true; return nil })
	close(finish)
	if handErr := <-done; handErr != nil {
		t.Fatal(handErr)
	}
	if called || !errors.Is(err, term.ErrHandoverActive) {
		t.Fatalf("concurrent Hand called child = %v, error = %v", called, err)
	}
}

func TestATerminalHandedOverIsGivenBackWholeAndTakenBackWhole(t *testing.T) {
	// The session records the modes it turned on and unwinds them in the opposite
	// order, which is what closing does — so handing the terminal to a child is that
	// twice, and the child gets a terminal with no idea a program was using it.
	primary, replica := pty(t)
	tty, err := term.OpenOn(replica, replica, term.Config{
		Features: term.Features{Mouse: true}, AltScreen: true,
	}, nil)
	if err != nil {
		t.Fatalf("opening a pty as a terminal: %v", err)
	}
	defer func() { _ = tty.Close() }()
	<-tty.Events() // the opening size
	read(t, primary, 200*time.Millisecond)
	if progressErr := tty.SetProgress(term.Progress{State: term.ProgressNormal, Percent: 42}); progressErr != nil {
		t.Error(progressErr)
	}
	if drainErr := tty.Writer().Drain(2 * time.Second); drainErr != nil {
		t.Fatal(drainErr)
	}
	read(t, primary, 200*time.Millisecond)

	typed := make(chan string, 1)
	err = tty.Hand(nil, func() error {
		// The sequences are written out here rather than read from the package: what
		// is asserted is what a terminal is sent, and a test that asked the code what
		// it sends would pass whatever it happened to send.
		if seen := read(t, primary, time.Second); !strings.Contains(seen, "\x1b[?1049l") ||
			!strings.Contains(seen, "\x1b[?1003l") ||
			!strings.Contains(seen, "\x1b]9;4;0\x07") {
			t.Errorf("the child was given a terminal still holding %q", seen)
		}

		// And the reader is off the terminal, which is the half nothing else can do
		// for a caller: a session that only put the modes back would still be reading,
		// and every other keystroke would go to this process instead of to the child.
		go func() {
			buf := make([]byte, 8)
			n, _ := replica.Read(buf)
			typed <- string(buf[:n])
		}()
		time.Sleep(20 * time.Millisecond)
		if _, writeErr := primary.WriteString("k\n"); writeErr != nil {
			return writeErr
		}
		select {
		case got := <-typed:
			if got != "k\n" {
				t.Errorf("the child read %q, want the whole keystroke", got)
			}
		case <-time.After(2 * time.Second):
			t.Error("the session's reader took the byte the child was meant to get")
		}
		return nil
	})
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip("a reader cannot be taken off the terminal here")
	}
	if err != nil {
		t.Fatalf("handing the terminal over: %v", err)
	}

	if seen := read(t, primary, time.Second); !strings.Contains(seen, "\x1b[?1049h") ||
		!strings.Contains(seen, "\x1b]9;4;1;42\x07") {
		t.Errorf("the terminal was taken back as %q, want modes and task progress", seen)
	}
	if _, err := primary.WriteString("z"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case ev := <-tty.Events():
			// A fresh size arrives as well, because nothing reported one while the
			// terminal was somebody else's: the signal went to whatever was in the
			// foreground.
			if key, ok := ev.(input.Key); ok {
				if key.Rune != 'z' {
					t.Fatalf("got %#v, want the keystroke", ev)
				}
				return
			}
		case <-deadline:
			t.Fatal("the reader never went back on the terminal")
		}
	}
}

func TestAPanickingChildStillReturnsTerminalOwnership(t *testing.T) {
	primary, replica := pty(t)
	tty, err := term.OpenOn(replica, replica, term.Config{AltScreen: true}, nil)
	if err != nil {
		t.Fatalf("opening a pty as a terminal: %v", err)
	}
	defer func() { _ = tty.Close() }()
	<-tty.Events()
	read(t, primary, 200*time.Millisecond)

	panicked := false
	var handErr error
	func() {
		defer func() { panicked = recover() != nil }()
		handErr = tty.Hand(nil, func() error { panic("child failed") })
	}()
	if errors.Is(handErr, errors.ErrUnsupported) {
		t.Skip("a reader cannot be taken off the terminal here")
	}
	if handErr != nil {
		t.Fatalf("handing the terminal over: %v", handErr)
	}
	if !panicked {
		t.Fatal("child panic did not continue through Hand")
	}
	if seen := read(t, primary, time.Second); !strings.Contains(seen, "\x1b[?1049h") {
		t.Fatalf("terminal was not taken back after panic; output %q", seen)
	}

	if _, err := primary.WriteString("k"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case event := <-tty.Events():
			if key, ok := event.(input.Key); ok {
				if key.Rune != 'k' {
					t.Fatalf("event after panic = %#v", event)
				}
				return
			}
		case <-deadline:
			t.Fatal("terminal reader remained parked after panic")
		}
	}
}

func TestWhatASessionSaysToTheTerminalBesideItsFrames(t *testing.T) {
	// The values that are one sequence each and are ignored by a terminal that does
	// not implement them, which is what makes them safe to send without asking.
	tty, watch := open(t, term.Config{})
	read(t, watch, 200*time.Millisecond)
	// With an escape byte in the text, because the text is a file name or a model's
	// answer as often as it is a constant. One that survived would end the sequence
	// and leave the rest to be read as commands.
	if err := tty.SetTitle("building \x1b]0;oolong"); err != nil {
		t.Error(err)
	}
	if err := tty.SetProgress(term.Progress{State: term.ProgressIndeterminate}); err != nil {
		t.Error(err)
	}
	if err := tty.Bell(); err != nil {
		t.Error(err)
	}
	if err := tty.Notify("tests passed"); err != nil {
		t.Error(err)
	}
	if err := tty.Writer().Drain(2 * time.Second); err != nil {
		t.Fatalf("what was said never reached the terminal: %v", err)
	}

	seen := read(t, watch, 500*time.Millisecond)
	if !strings.Contains(seen, "\x1b[22;0t") {
		t.Errorf("the title the terminal had was not kept: %q", seen)
	}
	if !strings.Contains(seen, "\x1b]0;building ]0;oolong\x07") {
		t.Errorf("the title was sent as %q", seen)
	}
	if !strings.Contains(seen, "\x1b]9;tests passed\x07") {
		t.Errorf("the notification was sent as %q", seen)
	}
	if !strings.Contains(seen, "\x1b]9;4;3\x07") {
		t.Errorf("native progress was sent as %q", seen)
	}
	if !strings.Contains(seen, "\x07") {
		t.Errorf("the bell was not rung: %q", seen)
	}

	// And put back on the way out, for the same reason a mode is: a shell whose
	// window is still called "building oolong" an hour later is a program that left
	// something behind.
	if err := tty.Close(); err != nil {
		t.Fatalf("closing: %v", err)
	}
	if seen := read(t, watch, 500*time.Millisecond); !strings.Contains(seen, "\x1b[23;0t") ||
		!strings.Contains(seen, "\x1b]9;4;0\x07") {
		t.Errorf("the terminal was given back as %q, want its own title and no task progress", seen)
	}
}

func TestCloseBoundsBackpressuredOutput(t *testing.T) {
	tty, primary := open(t, term.Config{})
	if _, err := tty.Writer().Queue([]byte(strings.Repeat("x", 1<<20))); err != nil {
		t.Error(err)
	}
	done := make(chan error, 1)
	go func() { done <- tty.Close() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("backpressured output unexpectedly succeeded")
		}
	case <-time.After(2 * time.Second):
		_ = read(t, primary, 100*time.Millisecond)
		t.Fatal("close blocked behind terminal output")
	}
	written := tty.Writer().Written()
	_ = read(t, primary, 50*time.Millisecond)
	if tty.Writer().Written() != written {
		t.Fatal("writer advanced after terminal ownership ended")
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
	if err := resizePTY(replica, 80, 24); err != nil {
		t.Skipf("this pty cannot be resized: %v", err)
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
	if err := resizePTY(replica, 100, 30); err != nil {
		t.Fatalf("resizing the pty mid-start: %v", err)
	}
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

func TestHandoverRevokesBothRetainedFramesAndTerminalCommands(t *testing.T) {
	tty, primary := open(t, term.Config{})
	writer := tty.Writer()
	if _, ok := any(writer).(interface {
		QueueControl(data []byte) (uint64, error)
	}); ok {
		t.Error("session frame handle exposes teardown admission")
	}
	if _, ok := any(writer).(interface{ Close() error }); ok {
		t.Error("session frame handle can close the terminal writer")
	}
	read(t, primary, 200*time.Millisecond)
	err := tty.Hand(func() error { _, e := writer.Queue([]byte("prepared")); return e }, func() error {
		read(t, primary, 200*time.Millisecond)
		seq, e := writer.Queue([]byte("leaked frame"))
		if seq != 0 || !errors.Is(e, term.ErrHandoverActive) {
			t.Errorf("child frame admitted: %d %v", seq, e)
		}
		if e = tty.SetTitle("leaked title"); !errors.Is(e, term.ErrHandoverActive) {
			t.Errorf("child title admitted: %v", e)
		}
		if e = tty.Bell(); !errors.Is(e, term.ErrHandoverActive) {
			t.Errorf("child bell admitted: %v", e)
		}
		if e = tty.Notify("leaked message"); !errors.Is(e, term.ErrHandoverActive) {
			t.Errorf("child notification admitted: %v", e)
		}
		if _, clipboardErr := tty.ReadClipboard(t.Context()); tty.Copy("leaked clipboard") == nil || clipboardErr == nil {
			t.Error("clipboard admission crossed handover")
		}
		if e = writer.Drain(time.Second); e != nil {
			t.Fatal(e)
		}
		if seen := read(t, primary, 20*time.Millisecond); seen != "" {
			t.Errorf("parent output in child's PTY: %q", seen)
		}
		return nil
	})
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip("reader cannot be parked")
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err = writer.Queue([]byte("returned")); err != nil {
		t.Fatalf("admission did not resume: %v", err)
	}
	if err = writer.Drain(time.Second); err != nil {
		t.Fatal(err)
	}
	if seen := read(t, primary, 200*time.Millisecond); !strings.Contains(seen, "returned") {
		t.Fatal("missing resumed frame", seen)
	}
}

func TestOpenResolvesEnvironmentOnceBeforeTakingTheTerminal(t *testing.T) {
	_, replica := pty(t)
	fd := int(replica.Fd())
	before, err := xterm.GetState(fd)
	if err != nil {
		t.Fatal(err)
	}
	queries := map[string]int{}
	var raw bool
	tty, err := term.OpenOn(replica, replica, term.Config{}, func(name string) (string, bool) {
		state, stateErr := xterm.GetState(fd)
		if stateErr != nil {
			t.Fatal(stateErr)
		}
		raw = raw || *state != *before
		queries[name]++
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tty.Close() }()
	if raw {
		t.Error("lookup ran while terminal was already in raw mode")
	}
	for name, n := range queries {
		if n != 1 {
			t.Errorf("environment fact %s sampled %d times", name, n)
		}
	}
}

func TestHandoverEndsThePreviousForegroundsInputAndImageLifetimes(t *testing.T) {
	t.Setenv("KITTY_WINDOW_ID", "1")
	tty, primary := open(t, term.Config{})
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	result, err := tty.Transmit(t.Context(), data.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	_, identity, found := strings.Cut(read(t, primary, 100*time.Millisecond), "I=")
	number, _, separated := strings.Cut(identity, ",")
	if !found || !separated {
		t.Fatal("upload did not request terminal allocation")
	}
	if _, err := primary.WriteString("\x1b_Gi=99,I=" + number + ";OK\x1b\\"); err != nil {
		t.Fatal(err)
	}
	outcome := <-result
	if outcome.Err != nil {
		t.Fatal(outcome.Err)
	}
	resource := outcome.Resource
	clipboardResult := beginTerminalClipboardRead(t, tty, primary)
	// The key and open paste are decoded in the same read. Observing the key
	// proves the parser entered paste mode before the foreground changes.
	if _, err := primary.WriteString("a\x1b[200~old"); err != nil {
		t.Fatal(err)
	}
	readKey := func(want rune) {
		t.Helper()
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		for {
			select {
			case ev := <-tty.Events():
				if _, ok := ev.(input.Resize); ok {
					continue
				}
				if key, ok := ev.(input.Key); !ok || !key.IsRune(want, 0) {
					t.Fatalf("got %T %+v, want key %q", ev, ev, want)
				}
				return
			case <-timer.C:
				t.Fatalf("new foreground key %q was swallowed by previous input", want)
			}
		}
	}
	readKey('a')
	if err := tty.Hand(nil, func() error {
		if output := read(t, primary, 100*time.Millisecond); !strings.Contains(output, "a=d,d=I,i=99") {
			t.Error("the child inherited the previous foreground image allocation")
		}
		return nil
	}); err != nil {
		if errors.Is(err, errors.ErrUnsupported) {
			t.Skip("reader cannot be parked")
		}
		t.Fatal(err)
	}
	if result := <-clipboardResult; !errors.Is(result.err, clipboard.ErrInterrupted) {
		t.Fatalf("handover read = %+v", result)
	}
	if _, err := tty.ReadClipboard(t.Context()); !errors.Is(err, clipboard.ErrPending) {
		t.Fatalf("handover discarded the unanswered wire query: %v", err)
	}
	if resource.Live() {
		t.Error("external owner could replace a supposedly live terminal image")
	}
	if _, err := primary.WriteString("\x1b]52;c;b2xk\x1b\\b"); err != nil {
		t.Fatal(err)
	}
	readKey('b')
}

func TestKeyboardObservationRunsWithoutStartupProbeAndOnResume(t *testing.T) {
	tty, primary := open(t, term.Config{Features: term.Features{Keyboard: term.KeyboardCompatible}})
	if output := read(t, primary, 50*time.Millisecond); strings.Count(output, "\x1b[?u") != 1 {
		t.Fatalf("keyboard acquisition did not issue one observation: %q", output)
	}
	readFunction := func(want input.Mods) {
		t.Helper()
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		for {
			select {
			case event := <-tty.Events():
				key, ok := event.(input.Key)
				if !ok {
					continue
				}
				if key.Code != input.F1 || key.Mods != want {
					t.Fatalf("key = %+v, want F1 with %v", key, want)
				}
				return
			case <-timer.C:
				t.Fatal("keyboard protocol observation stalled input")
			}
		}
	}
	if _, err := primary.WriteString("\x1b[1;9P"); err != nil {
		t.Fatal(err)
	}
	readFunction(input.Meta)
	if _, err := primary.WriteString("\x1b[?0u\x1b[1;9P"); err != nil {
		t.Fatal(err)
	}
	readFunction(input.Super)
	if _, known := tty.Keyboard(); known {
		t.Fatal("asynchronous family observation invented a startup feature snapshot")
	}
	if err := tty.Hand(nil, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if output := read(t, primary, 50*time.Millisecond); strings.Count(output, "\x1b[?u") != 1 {
		t.Fatalf("resume did not re-observe the keyboard family: %q", output)
	}
	if _, err := primary.WriteString("\x1b[?0u\x1b[1;9P"); err != nil {
		t.Fatal(err)
	}
	readFunction(input.Super)
}
