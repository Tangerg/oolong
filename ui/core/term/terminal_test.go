package term_test

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	xterm "golang.org/x/term"

	"github.com/Tangerg/oolong/ui/core/clipboard"
	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

type ptyPeer struct {
	*os.File
	replica *os.File
}

func pty(t *testing.T) (*ptyPeer, *os.File) {
	t.Helper()
	primary, replica, err := ptytest.Open()
	if errors.Is(err, ptytest.ErrUnsupported) {
		t.Skip(err)
	}
	testcheck.NoError(t, err)
	// On macOS closing the replica first waits for a peer that has stopped reading.
	t.Cleanup(func() { _ = primary.Close(); _ = replica.Close() })
	return &ptyPeer{File: primary, replica: replica}, replica
}

func open(t *testing.T, cfg term.Config) (*term.Terminal, *ptyPeer) {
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

func TestReadingTerminalInputDoesNotGrantSessionControl(t *testing.T) {
	tty, _ := open(t, term.Config{})
	if _, ok := tty.Input().(io.Closer); ok {
		t.Fatal("reading events also grants terminal close")
	}
}

func TestTerminalPublishesWrittenPrefixWhenPeerCanReadWholeFrame(t *testing.T) {
	tty, peer := open(t, term.Config{})
	writer := tty.Writer()
	reader := bufio.NewReader(peer)
	testcheck.NoError(t, peer.SetReadDeadline(time.Now().Add(5*time.Second)))

	// The first delimiter separates mode acquisition from the frame bytes.
	_, err := writer.Queue([]byte{0})
	testcheck.NoError(t, err)
	_, err = reader.ReadBytes(0)
	testcheck.NoError(t, err)

	frame := bytes.Repeat([]byte("x"), 2<<20)
	seq, err := writer.Queue(frame)
	testcheck.NoError(t, err)
	_, err = reader.ReadByte()
	testcheck.NoError(t, err)
	if got := writer.Written(); got >= seq {
		t.Fatalf("partial frame advanced the written prefix to %d", got)
	}
	_, err = io.CopyN(io.Discard, reader, int64(len(frame)-1))
	testcheck.NoError(t, err)
	if got := writer.Written(); got != seq {
		t.Fatalf("peer received frame %d while written prefix was %d", seq, got)
	}

	for range 256 {
		seq, err := writer.Queue([]byte{0})
		testcheck.NoError(t, err)
		_, err = reader.ReadByte()
		testcheck.NoError(t, err)
		if got := writer.Written(); got != seq {
			t.Fatalf("peer received frame %d while written prefix was %d", seq, got)
		}
	}
}

func TestOpeningSomethingThatIsNotATerminal(t *testing.T) {
	// The case a caller has to handle rather than force: a program whose output is
	// being piped wants to write text, not frames.
	f, err := os.Open(os.DevNull)
	testcheck.NoError(t, err)
	defer func() { _ = f.Close() }()
	if _, err := term.OpenOn(f, f, term.Config{}, nil); err == nil {
		t.Fatal("a file that is not a terminal was taken over")
	}
}

func TestOpeningRefusesRedirectedOutputEvenWithTerminalInput(t *testing.T) {
	_, replica := pty(t)
	out, err := os.CreateTemp(t.TempDir(), "redirected-output")
	testcheck.NoError(t, err)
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
	_, watch := open(t, term.Config{Features: term.Features{
		Mouse: true, Focus: true, Keyboard: term.KeyboardCompatible,
	}})

	seen := watch.output(t)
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
}

func TestASessionGivesTheTerminalBack(t *testing.T) {
	tty, watch := open(t, term.Config{Features: term.Features{Mouse: true}})
	watch.output(t)

	if err := tty.Close(); err != nil {
		t.Fatalf("closing: %v", err)
	}
	seen := watch.output(t)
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
	primary.output(t)

	// Closing the underlying terminal injects failures into both independent teardown
	// steps. Close must attempt both and join their errors; stopping after the failed
	// leave sequence would strand a still-valid terminal in raw mode in the analogous
	// real failure.
	testcheck.NoError(t, replica.Close())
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
	case ev := <-tty.Input().Events():
		if _, ok := ev.(input.Resize); !ok {
			t.Fatalf("first event = %#v, want the opening size", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the opening size never arrived as an event")
	}
}

func TestATerminalsWriterReachesIt(t *testing.T) {
	tty, watch := open(t, term.Config{})
	watch.output(t)

	s := grid.NewScreen(4, 1)
	s.Frame().Text(0, 0, "hi", grid.Style{})
	var frame frameBytes
	testcheck.NoError(t, s.Flush(&frame))
	if _, err := tty.Writer().Queue(frame.b); err != nil {
		t.Error(err)
	}
	if err := tty.Writer().Drain(2 * time.Second); err != nil {
		t.Fatalf("the frame never reached the terminal: %v", err)
	}
	if seen := watch.output(t); !strings.Contains(seen, "hi") {
		t.Fatalf("the terminal was sent %q, want the frame in it", seen)
	}
}

func TestKeystrokesTypedAtATerminalArriveAsEvents(t *testing.T) {
	tty, watch := open(t, term.Config{})
	<-tty.Input().Events() // the opening size

	if _, err := watch.WriteString("k"); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-tty.Input().Events():
		key, ok := ev.(input.Key)
		if !ok || key.Rune != 'k' {
			t.Fatalf("got %#v, want the keystroke", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the keystroke never arrived")
	}
}

// awaitOutput reads the far end until want has been written to it.
func awaitOutput(t *testing.T, f *ptyPeer, want string) string {
	t.Helper()
	testcheck.NoError(t, f.SetReadDeadline(time.Now().Add(5*time.Second)))
	var seen strings.Builder
	buf := make([]byte, 4096)
	for !strings.Contains(seen.String(), want) {
		n, err := f.Read(buf)
		seen.Write(buf[:n])
		if err != nil {
			t.Fatalf("waiting for %q after %q: %v", want, seen.String(), err)
		}
	}
	return seen.String()
}

// After a synchronous write, Drain, Hand or Close, a marker from the same
// replica follows every issued byte. This also observes an empty result
// without inferring one from a timeout. The sequences under test omit NUL.
func (p *ptyPeer) output(t *testing.T) string {
	t.Helper()
	const marker = "\x00"
	_, err := p.replica.WriteString(marker)
	testcheck.NoError(t, err)
	wire := awaitOutput(t, p, marker)
	output, tail, _ := strings.Cut(wire, marker)
	if tail != "" {
		t.Fatalf("unexpected output after PTY marker: %q", tail)
	}
	return output
}

type frameBytes struct{ b []byte }

func (f *frameBytes) Write(p []byte) (int, error) { f.b = append(f.b, p...); return len(p), nil }

func TestNestedHandoverCannotRestoreTheOuterChildsTerminal(t *testing.T) {
	tty, _ := open(t, term.Config{})
	var nested error
	called := false
	testcheck.NoError(t, tty.Hand(nil, func() error {
		nested = tty.Hand(func() error { called = true; return nil }, func() error { called = true; return nil })
		return nil
	}))
	if called || !errors.Is(nested, term.ErrHandoverActive) {
		t.Fatal("nested Hand acquired and restored a terminal still owned by the outer child")
	}
}

func TestHandoverPreparationFailureDoesNotChangeModesOrRunTheChild(t *testing.T) {
	tty, primary := open(t, term.Config{AltScreen: true})
	primary.output(t)
	cause := errors.New("finish interface failed")
	called := false
	err := tty.Hand(func() error { return cause }, func() error { called = true; return nil })
	if called || !errors.Is(err, cause) {
		t.Fatalf("failed preparation handed over: child=%v error=%v", called, err)
	}
	if output := primary.output(t); strings.Contains(output, "\x1b[?1049l") {
		t.Fatalf("preparation failure released interface modes: %q", output)
	}
	if err := tty.Hand(nil, func() error { called = true; return nil }); err != nil || !called {
		t.Fatalf("preparation failure retained its claim: child=%v error=%v", called, err)
	}
}

func TestClosingDuringHandoverCannotReenterTerminalModes(t *testing.T) {
	tty, primary := open(t, term.Config{AltScreen: true})
	primary.output(t)
	err := tty.Hand(nil, func() error { return tty.Close() })
	if !errors.Is(err, term.ErrClosed) {
		t.Fatalf("Hand after child closed session = %v, want ErrClosed", err)
	}
	if output := primary.output(t); strings.Contains(output, "\x1b[?1049h") {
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
	testcheck.NoError(t, openErr)
	t.Cleanup(func() { _ = tty.Close() })
	testcheck.NoError(t, tty.SetTitle("session"))
	handErr := tty.Hand(nil, func() error {
		primary.output(t) // Discard the session's acquisition and release.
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
		if output := primary.output(t); output != "" {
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
	testcheck.NoError(t, <-done)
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
	<-tty.Input().Events() // the opening size
	primary.output(t)
	if progressErr := tty.SetProgress(term.Progress{State: term.ProgressNormal, Percent: 42}); progressErr != nil {
		t.Error(progressErr)
	}
	testcheck.NoError(t, tty.Writer().Drain(2*time.Second))
	primary.output(t)

	typed := make(chan string, 1)
	err = tty.Hand(nil, func() error {
		// The sequences are written out here rather than read from the package: what
		// is asserted is what a terminal is sent, and a test that asked the code what
		// it sends would pass whatever it happened to send.
		if seen := primary.output(t); !strings.Contains(seen, "\x1b[?1049l") ||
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

	testcheck.NoError(t, tty.Writer().Drain(time.Second))
	if seen := primary.output(t); !strings.Contains(seen, "\x1b[?1049h") ||
		!strings.Contains(seen, "\x1b]9;4;1;42\x07") {
		t.Errorf("the terminal was taken back as %q, want modes and task progress", seen)
	}
	if _, err := primary.WriteString("z"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case ev := <-tty.Input().Events():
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

func TestWithdrawnProgressLeavesTheChildsIndicatorAlone(t *testing.T) {
	primary, replica := pty(t)
	tty, err := term.OpenOn(replica, replica, term.Config{}, nil)
	testcheck.NoError(t, err)
	defer func() { _ = tty.Close() }()
	const childProgress = "\x1b]9;4;1;80\x07"
	err = tty.Hand(nil, func() error {
		if _, writeErr := replica.WriteString(childProgress); writeErr != nil {
			return writeErr
		}
		if progressErr := tty.SetProgress(term.Progress{State: term.ProgressIndeterminate}); progressErr != nil {
			return progressErr
		}
		return tty.SetProgress(term.Progress{})
	})
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip(err)
	}
	testcheck.NoError(t, err)
	if _, err := tty.Writer().Queue([]byte("resumed")); err != nil {
		t.Fatal(err)
	}
	seen := awaitOutput(t, primary, "resumed")
	if !strings.Contains(seen, childProgress) || strings.Count(seen, "\x1b]9;4;") != 1 {
		t.Fatalf("child indicator changed during handover: %q", seen)
	}
}

func TestAPanickingChildStillReturnsTerminalOwnership(t *testing.T) {
	primary, replica := pty(t)
	tty, err := term.OpenOn(replica, replica, term.Config{AltScreen: true}, nil)
	if err != nil {
		t.Fatalf("opening a pty as a terminal: %v", err)
	}
	defer func() { _ = tty.Close() }()
	<-tty.Input().Events()
	primary.output(t)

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
	if seen := primary.output(t); !strings.Contains(seen, "\x1b[?1049h") {
		t.Fatalf("terminal was not taken back after panic; output %q", seen)
	}

	if _, err := primary.WriteString("k"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case event := <-tty.Input().Events():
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
	watch.output(t)
	// With an escape byte in the text, because the text is a file name or a model's
	// answer as often as it is a constant. One that survived would end the sequence
	// and leave the rest to be read as commands.
	if err := tty.SetTitle("building \x1b]0;oolong"); err != nil {
		t.Error(err)
	}
	if err := tty.SetProgress(term.Progress{State: term.ProgressIndeterminate}); err != nil {
		t.Error(err)
	}
	if err := tty.Notify("tests passed"); err != nil {
		t.Error(err)
	}
	if err := tty.Writer().Drain(2 * time.Second); err != nil {
		t.Fatalf("what was said never reached the terminal: %v", err)
	}

	seen := watch.output(t)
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

	testcheck.NoError(t, tty.Bell())
	testcheck.NoError(t, tty.Writer().Drain(2*time.Second))
	if bell := watch.output(t); bell != "\x07" {
		t.Errorf("bell output = %q", bell)
	}

	// And put back on the way out, for the same reason a mode is: a shell whose
	// window is still called "building oolong" an hour later is a program that left
	// something behind.
	if err := tty.Close(); err != nil {
		t.Fatalf("closing: %v", err)
	}
	if seen := watch.output(t); !strings.Contains(seen, "\x1b[23;0t") ||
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
		_ = primary.Close()
		t.Fatal("close blocked behind terminal output")
	}
	written := tty.Writer().Written()
	// Relieve backpressure so a stranded writer could advance.
	testcheck.NoError(t, primary.SetReadDeadline(time.Now().Add(50*time.Millisecond)))
	if _, err := io.Copy(io.Discard, primary); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("draining backpressured output: %v", err)
	}
	if tty.Writer().Written() != written {
		t.Fatal("writer advanced after terminal ownership ended")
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
	primary.output(t)
	err := tty.Hand(func() error { _, e := writer.Queue([]byte("prepared")); return e }, func() error {
		primary.output(t)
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
		if seen := primary.output(t); seen != "" {
			t.Errorf("parent output in child's PTY: %q", seen)
		}
		return nil
	})
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip("reader cannot be parked")
	}
	testcheck.NoError(t, err)
	if _, err = writer.Queue([]byte("returned")); err != nil {
		t.Fatalf("admission did not resume: %v", err)
	}
	if err = writer.Drain(time.Second); err != nil {
		t.Fatal(err)
	}
	if seen := primary.output(t); !strings.Contains(seen, "returned") {
		t.Fatal("missing resumed frame", seen)
	}
}

func TestOpenResolvesEnvironmentOnceBeforeTakingTheTerminal(t *testing.T) {
	_, replica := pty(t)
	fd := int(replica.Fd())
	before, err := xterm.GetState(fd)
	testcheck.NoError(t, err)
	queries := map[string]int{}
	var raw bool
	tty, err := term.OpenOn(replica, replica, term.Config{}, func(name string) (string, bool) {
		state, stateErr := xterm.GetState(fd)
		testcheck.NoError(t, stateErr)
		raw = raw || *state != *before
		queries[name]++
		return "", false
	})
	testcheck.NoError(t, err)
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
	result, number := pendingUpload(t, tty, primary)
	acknowledgeUpload(t, primary, number, 99)
	outcome := <-result
	if outcome.err != nil {
		t.Fatal(outcome.err)
	}
	resource := outcome.resource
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
			case ev := <-tty.Input().Events():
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
		if output := primary.output(t); !strings.Contains(output, "a=d,d=I,i=99") {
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
	if output := primary.output(t); strings.Count(output, "\x1b[?u") != 1 {
		t.Fatalf("keyboard acquisition did not issue one observation: %q", output)
	}
	readFunction := func(want input.Mods) {
		t.Helper()
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		for {
			select {
			case event := <-tty.Input().Events():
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
	testcheck.NoError(t, tty.Hand(nil, func() error { return nil }))
	if output := primary.output(t); strings.Count(output, "\x1b[?u") != 1 {
		t.Fatalf("resume did not re-observe the keyboard family: %q", output)
	}
	if _, err := primary.WriteString("\x1b[?0u\x1b[1;9P"); err != nil {
		t.Fatal(err)
	}
	readFunction(input.Super)
}

func TestFailedHandoverKeepsTheDeliveryFailureOnce(t *testing.T) {
	_, in := pty(t)
	display, out := pty(t)
	tty, err := term.OpenOn(in, out, term.Config{AltScreen: true}, os.LookupEnv)
	testcheck.NoError(t, err)
	defer func() { _ = tty.Close() }()
	testcheck.NoError(t, display.Close())
	ran := false
	result := tty.Hand(nil, func() error {
		ran = true
		return nil
	})
	cause := tty.Writer().Err()
	if ran || cause == nil || !errors.Is(result, cause) || strings.Count(result.Error(), cause.Error()) != 1 {
		t.Errorf("child = %v, cause = %v, handover = %v", ran, cause, result)
	}
	_, err = tty.Writer().Queue([]byte("late"))
	if cause == nil || !errors.Is(err, cause) {
		t.Errorf("late output after failed handover = %v", err)
	}
	if err = tty.SetProgress(term.Progress{State: term.ProgressNormal}); cause == nil || !errors.Is(err, cause) {
		t.Errorf("progress after failed handover = %v", err)
	}
	closed := tty.CloseAfter(result)
	if cause == nil || !errors.Is(closed, cause) || strings.Count(closed.Error(), cause.Error()) != 1 {
		t.Errorf("close = %v", closed)
	}
}

func TestHandoverAfterProgressFailureDoesNotReportTheRefreshAgain(t *testing.T) {
	_, in := pty(t)
	display, out := pty(t)
	tty, err := term.OpenOn(in, out, term.Config{AltScreen: true}, os.LookupEnv)
	testcheck.NoError(t, err)
	defer func() { _ = tty.Close() }()
	active := term.Progress{State: term.ProgressNormal, Percent: 20}
	testcheck.NoError(t, tty.SetProgress(active))
	testcheck.NoError(t, tty.Writer().Drain(time.Second))
	testcheck.NoError(t, display.Close())
	testcheck.NoError(t, tty.Bell())
	testcheck.NoError(t, tty.Writer().Drain(time.Second))
	cause := tty.Writer().Err()
	if cause == nil {
		t.Fatal("disconnected terminal stayed active")
	}
	if err = tty.SetProgress(active); !errors.Is(err, cause) {
		t.Errorf("progress on lost display = %v", err)
	}
	result := tty.Hand(nil, func() error {
		t.Fatal("a broken terminal cannot be handed over")
		return nil
	})
	if !errors.Is(result, cause) || strings.Count(result.Error(), cause.Error()) != 1 {
		t.Errorf("hand = %v", result)
	}
}
