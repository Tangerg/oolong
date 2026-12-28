package ssh

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	charmssh "charm.land/ssh"

	"github.com/Tangerg/oolong/ui/core/clipboard"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/term"
)

func TestSourcePreservesReadTimesUnderBackpressure(t *testing.T) {
	for _, eof := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			reader, writer := io.Pipe()
			defer func() {
				if err := reader.Close(); err != nil {
					t.Errorf("reader.Close: %v", err)
				}
			}()
			defer func() {
				if err := writer.Close(); err != nil {
					t.Errorf("writer.Close: %v", err)
				}
			}()
			source := newEventSource(t.Context(), reader, nil, nil)
			defer source.close()
			if _, err := writer.Write([]byte("x")); err != nil {
				t.Fatalf("writer.Write: %v", err)
			}
			synctest.Wait()
			first := time.Now()
			if _, err := writer.Write([]byte("\x1b[<0;1;1M")); err != nil {
				t.Fatalf("writer.Write: %v", err)
			}
			synctest.Wait()
			time.Sleep(time.Second)
			second := time.Now()
			if _, err := writer.Write([]byte("\x1b[<0;1;1M")); err != nil {
				t.Fatalf("writer.Write: %v", err)
			}
			synctest.Wait()
			if eof {
				if err := writer.Close(); err != nil {
					t.Fatalf("writer.Close: %v", err)
				}
				synctest.Wait()
			}
			<-source.Events()
			a := (<-source.Events()).(input.Mouse)
			b := (<-source.Events()).(input.Mouse)
			if !a.At.Equal(first) || !b.At.Equal(second) || b.At.Sub(a.At) != time.Second {
				t.Fatalf("eof=%v: read times lost: %v, %v", eof, a.At, b.At)
			}
		})
	}
}

func TestHostClipboardTargetsTheClientTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var output strings.Builder
		host := &Host{writer: term.NewWriter(term.WriterConfig{Destination: &output}), clip: &clipboard.Channel{}}
		if err := host.Copy("copied remotely"); err != nil {
			t.Fatalf("a small copy was refused: %v", err)
		}
		result := make(chan error, 1)
		go func() { _, err := host.ReadClipboard(t.Context()); result <- err }()
		synctest.Wait()
		if _, err := host.ReadClipboard(t.Context()); !errors.Is(err, clipboard.ErrPending) {
			t.Fatalf("second read = %v", err)
		}
		time.Sleep(time.Nanosecond)
		host.clip.Answer("c;aGk=", time.Now(), time.Now())
		if err := <-result; err != nil {
			t.Fatal(err)
		}
		if err := host.writer.Close(); err != nil {
			t.Fatalf("writer.Close: %v", err)
		}
		written := output.String()
		wantCopy, _ := (&clipboard.Channel{}).Copy(clipboard.System, "copied remotely")
		for _, sequence := range []string{wantCopy, "\x1b]52;c;?\x1b\\"} {
			if !strings.Contains(written, sequence) {
				t.Errorf("client clipboard sequence missing: %q", written)
			}
		}
	})
}

func TestHostCannotAcceptClipboardCommandsAfterWriterClose(t *testing.T) {
	h := &Host{writer: term.NewWriter(term.WriterConfig{Destination: io.Discard}), clip: &clipboard.Channel{}}
	if err := h.writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := h.Copy("must remain selected"); err == nil {
		t.Fatal("a closed SSH writer accepted a clipboard command")
	}
	if _, err := h.ReadClipboard(t.Context()); err == nil {
		t.Fatal("a closed SSH writer accepted a paste request")
	}
	if h.clip.Answer("c;dGV4dA==", time.Now(), time.Now()) {
		t.Fatal("a refused paste authorized an unsolicited answer")
	}
}

func TestEventSourceConsumesRequestedClipboardAnswersWithoutInput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reader := make(chanReader)
		clip := &clipboard.Channel{}
		ready := make(chan struct{})
		result := make(chan string, 1)
		go func() {
			value, err := clip.Read(t.Context(), clipboard.System, func(string) error { close(ready); return nil })
			if err != nil {
				t.Error(err)
			}
			result <- value
		}()
		<-ready
		time.Sleep(time.Nanosecond)
		source := newEventSource(t.Context(), reader, nil, clip)
		t.Cleanup(func() {
			source.close()
			close(reader)
		})

		answer, _ := (&clipboard.Channel{}).Copy(clipboard.System, "from the client")
		reader <- readResult{data: []byte(answer + "z")}
		if value := <-result; value != "from the client" {
			t.Fatalf("read = %q", value)
		}
		event := receiveEvent(t, source.Events())
		if key, ok := event.(input.Key); !ok || !key.IsRune('z', 0) {
			t.Fatalf("reply became input: %#v", event)
		}
		unasked, _ := (&clipboard.Channel{}).Copy(clipboard.System, "unasked")
		reader <- readResult{data: []byte(unasked)}
		if event := receiveEvent(t, source.Events()); event == nil {
			t.Fatal("unasked clipboard answer disappeared")
		} else if _, ok := event.(input.OSC); !ok {
			t.Fatalf("unasked clipboard answer became %#v", event)
		}
	})
}

func TestHostReadCancellationRetainsWireOwnership(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		host := &Host{writer: term.NewWriter(term.WriterConfig{Destination: io.Discard}), clip: &clipboard.Channel{}}
		defer func() { _ = host.writer.Close() }()
		ctx, cancel := context.WithCancel(t.Context())
		result := make(chan error, 1)
		go func() { _, err := host.ReadClipboard(ctx); result <- err }()
		synctest.Wait()
		cancel()
		if err := <-result; !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled read = %v", err)
		}
		if _, err := host.ReadClipboard(t.Context()); !errors.Is(err, clipboard.ErrPending) {
			t.Fatalf("canceled query lost wire ownership: %v", err)
		}
		time.Sleep(time.Nanosecond)
		if !host.clip.Answer("c;b2xk", time.Now(), time.Now()) {
			t.Fatal("old reply was not absorbed")
		}
	})
}

func TestSessionEnvironmentOwnsTheLastWellFormedValue(t *testing.T) {
	env := newEnvironment([]string{"TERM=dumb", "BROKEN", "=unnamed", "TERM=xterm-256color"})
	if got, ok := env.lookup("TERM"); !ok || got != "xterm-256color" {
		t.Fatalf("TERM = %q, %t", got, ok)
	}
	if _, ok := env.lookup("BROKEN"); ok {
		t.Fatal("malformed entry became an environment value")
	}
}

func TestAWindowUpdateIsAtomicAndZeroKeepsItsAxis(t *testing.T) {
	windows := make(chan charmssh.Window)
	h := &Host{windows: newWindowFeed(charmssh.Window{Width: 80, Height: 24}, windows)}
	defer h.windows.stop()
	windows <- charmssh.Window{Height: 40}
	if got := <-h.windows.events; got != (input.Resize{Width: 80, Height: 40}) {
		t.Fatalf("resize = %v", got)
	}
	width, height, err := h.Size()
	if err != nil || width != 80 || height != 40 {
		t.Fatalf("size = %dx%d, %v", width, height, err)
	}
}

func TestAnInvalidLaterWindowEndsInputWithoutChangingSize(t *testing.T) {
	windows := make(chan charmssh.Window)
	h := &Host{windows: newWindowFeed(charmssh.Window{Width: 80, Height: 24}, windows)}
	defer h.windows.stop()
	windows <- charmssh.Window{Width: grid.MaxTerminalCells, Height: 2}
	if _, ok := <-h.windows.events; ok || !errors.Is(h.windows.result(), ErrWindowSize) {
		t.Fatalf("invalid resize: open=%v err=%v", ok, h.windows.result())
	}
	width, height, _ := h.Size()
	if width != 80 || height != 24 {
		t.Fatalf("invalid update changed size to %dx%d", width, height)
	}
}

func TestEventSourceDecodesBytesThenReportsItsResult(t *testing.T) {
	reader := make(chanReader)
	windows := make(chan charmssh.Window)
	feed := newWindowFeed(charmssh.Window{Width: 80, Height: 24}, windows)
	t.Cleanup(feed.stop)
	source := newEventSource(t.Context(), reader, feed, nil)
	t.Cleanup(source.close)

	reader <- readResult{data: []byte("a")}
	event := receiveEvent(t, source.Events())
	key, ok := event.(input.Key)
	if !ok || key.Rune != 'a' || key.At.IsZero() {
		t.Fatalf("event = %#v", event)
	}

	windows <- charmssh.Window{Width: 100, Height: 30}
	if got := receiveEvent(t, source.Events()); got != (input.Resize{Width: 100, Height: 30}) {
		t.Fatalf("event = %#v", got)
	}

	want := errors.New("connection lost")
	reader <- readResult{err: want}
	if _, ok := <-source.Events(); ok {
		t.Fatal("events remained open after the read failed")
	}
	if !errors.Is(source.Err(), want) {
		t.Fatalf("error = %v, want %v", source.Err(), want)
	}
}

func TestResizeIntakeKeepsTheLatestWindow(t *testing.T) {
	reader := make(chanReader)
	windows := make(chan charmssh.Window)
	feed := newWindowFeed(charmssh.Window{Width: 80, Height: 24}, windows)
	t.Cleanup(feed.stop)
	source := newEventSource(t.Context(), reader, feed, nil)
	t.Cleanup(source.close)

	for width := 81; width <= 100; width++ {
		select {
		case windows <- charmssh.Window{Width: width, Height: 24}:
		case <-time.After(time.Second):
			t.Fatal("window intake stopped behind the event consumer")
		}
	}
	want := input.Resize{Width: 100, Height: 24}
	var last input.Event
	for last != want {
		last = receiveEvent(t, source.Events())
	}
	reader <- readResult{err: io.EOF}
	for event := range source.Events() {
		t.Errorf("event after EOF = %#v, want none", event)
	}
}

func TestAStoppedSourceStopsTakingTheSessionsBytes(t *testing.T) {
	for _, end := range []string{"close", "cancel"} {
		t.Run(end, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				reader := make(chanReader)
				source := newEventSource(ctx, reader, nil, nil)
				defer source.close()
				reader <- readResult{data: []byte("a")}
				receiveEvent(t, source.Events())
				synctest.Wait()

				if end == "cancel" {
					cancel()
					if _, open := <-source.Events(); open {
						t.Fatal("parent cancellation left the source emitting events")
					}
				} else {
					source.close()
				}
				reader <- readResult{data: []byte("b")}
				synctest.Wait()
				select {
				case reader <- readResult{data: []byte("c")}:
					t.Fatal("the stopped source started another read")
				default:
				}
			})
		})
	}
}

func receiveEvent(t *testing.T, events <-chan input.Event) input.Event {
	t.Helper()
	select {
	case event, ok := <-events:
		if !ok {
			t.Fatal("event stream closed while waiting for an event")
		}
		return event
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for event")
		return nil
	}
}

type chanReader chan readResult

func (r chanReader) Read(p []byte) (int, error) {
	result := <-r
	return copy(p, result.data), result.err
}

var _ io.Reader = chanReader(nil)

func TestSourcePreservesInputEndTimeUnderBackpressure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reader, writer := io.Pipe()
		defer func() {
			if err := reader.Close(); err != nil {
				t.Errorf("reader.Close: %v", err)
			}
		}()
		defer func() {
			if err := writer.Close(); err != nil {
				t.Errorf("writer.Close: %v", err)
			}
		}()
		source := newEventSource(t.Context(), reader, nil, nil)
		defer source.close()
		if _, err := writer.Write([]byte("x")); err != nil {
			t.Fatalf("writer.Write: %v", err)
		}
		synctest.Wait()
		ended := time.Now()
		if _, err := writer.Write([]byte("\x1b")); err != nil {
			t.Fatalf("writer.Write: %v", err)
		}
		if err := writer.Close(); err != nil {
			t.Fatalf("writer.Close: %v", err)
		}
		synctest.Wait()
		time.Sleep(time.Second)
		<-source.Events()
		key := (<-source.Events()).(input.Key)
		if key.Code != input.Esc || !key.At.Equal(ended) {
			t.Fatalf("end stamped with decoding time: %+v; want %v", key, ended)
		}
	})
}

func TestWindowIntakeBelongsToTheChannelLifetime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		windows := make(chan charmssh.Window)
		feed := newWindowFeed(charmssh.Window{Width: 80, Height: 24}, windows)
		reader := make(chanReader)
		source := newEventSource(t.Context(), reader, feed, nil)
		defer source.close()
		reader <- readResult{err: io.EOF}
		for range source.Events() {
			t.Fatal("source sent an event after the reader failed")
		}
		windows <- charmssh.Window{Width: 99}
		synctest.Wait()
		if got := feed.size(); got.Width != 99 {
			t.Fatalf("stopped draining before SSH channel teardown: %v", got)
		}
		feed.stop()
		select {
		case windows <- charmssh.Window{Width: 100}:
			t.Fatal("window listener survived channel teardown")
		default:
		}
	})
}

func TestResizeFailureFollowsTheLastAcceptedWindow(t *testing.T) {
	for range 16 {
		synctest.Test(t, func(t *testing.T) {
			reader, writer := io.Pipe()
			defer func() { _ = writer.Close() }()
			defer func() { _ = reader.Close() }()
			windows := make(chan charmssh.Window)
			feed := newWindowFeed(charmssh.Window{Width: 80, Height: 24}, windows)
			defer feed.stop()
			source := newEventSource(t.Context(), reader, feed, nil)
			defer source.close()
			if _, err := writer.Write([]byte("x")); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
			windows <- charmssh.Window{Width: 100}
			windows <- charmssh.Window{Height: -1}
			synctest.Wait()

			<-source.Events()
			if got := <-source.Events(); got != (input.Resize{Width: 100, Height: 24}) {
				t.Fatalf("last accepted window lost before resize error: %v", got)
			}
			if _, open := <-source.Events(); open || !errors.Is(source.Err(), ErrWindowSize) {
				t.Fatalf("open=%v err=%v", open, source.Err())
			}
		})
	}
}

func TestCloseReportsABrokenTransportOnlyOnce(t *testing.T) {
	cause := errors.New("channel output ended")
	peer, out := io.Pipe()
	if err := peer.CloseWithError(cause); err != nil {
		t.Fatalf("peer.CloseWithError: %v", err)
	}
	defer func() { _ = out.Close() }()
	host := &Host{writer: term.NewWriter(term.WriterConfig{Destination: out}), clip: &clipboard.Channel{}}
	host.source = newEventSource(t.Context(), strings.NewReader(""), nil, host.clip)
	defer func() { _ = host.Close() }()
	if _, err := host.Writer().Queue([]byte("first")); err != nil {
		t.Fatalf("Queue: %v", err)
	}
	if err := host.Writer().Drain(time.Second); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	if err := host.Close(); !errors.Is(err, cause) || strings.Count(err.Error(), cause.Error()) != 1 {
		t.Fatalf("teardown repeated the same output failure: %v", err)
	}
}
