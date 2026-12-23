// Package uitest runs a program in a test without a terminal. To test an optional
// capability of a terminal, embed *[Host] in a type of your own that implements it.
package uitest

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

const assertionTimeout = 5 * time.Second

// Host is a [program.Host] in memory. It is safe for concurrent use. A Host must not be
// copied after first use.
type Host struct {
	input  *eventSource
	writer *term.Writer
	out    *sink

	sizeMu sync.Mutex
	w, h   int

	visibilityMu sync.Mutex
	visibility   visibleFrame

	closeOnce sync.Once
	closeErr  error
}

// Config is the size of the terminal in cells. Both numbers must be positive.
type Config struct {
	Width  int
	Height int
}

// New closes the host at the end of the test.
func New(tb testing.TB, config Config) *Host {
	tb.Helper()
	if err := grid.ValidateTerminalSize(config.Width, config.Height); err != nil {
		tb.Fatalf("uitest: %v", err)
	}
	out := newSink()
	host := &Host{
		input:  newEventSource(),
		writer: term.NewWriter(term.WriterConfig{Destination: out}),
		out:    out,
		w:      config.Width,
		h:      config.Height,
	}
	tb.Cleanup(func() {
		if err := host.Close(); err != nil {
			tb.Errorf("uitest: close host: %v", err)
		}
	})
	return host
}

func (h *Host) Input() input.Source { return h.input }

func (h *Host) Writer() term.FrameSink {
	return h.writer.Frames()
}

func (h *Host) Size() (width, height int, err error) {
	h.sizeMu.Lock()
	defer h.sizeMu.Unlock()
	return h.w, h.h, nil
}

// Send queues an event as if the terminal had reported it and does not wait for the
// program. It returns false for an invalid event and after [Host.Close]. For a click on
// what is on the screen now, use [Host.Pointer].
func (h *Host) Send(event input.Event) bool {
	if _, err := input.Validate(event); err != nil {
		return false
	}
	if resized, ok := event.(input.Resize); ok {
		return h.Resize(resized.Width, resized.Height)
	}
	return h.input.post(input.Stamp(event, time.Now()))
}

// Pointer queues a mouse event for the frame that is on the screen now, even if the program
// draws another one before it reads the event. mouse.At must be zero. It returns false if
// no program reads the input or if a write is still under way.
func (h *Host) Pointer(mouse input.Mouse) bool {
	if !mouse.At.IsZero() {
		return false
	}
	mouse.At = time.Now()
	return h.input.postPointer(mouse, h.writer.WrittenNow)
}

func (h *Host) Type(text string) bool {
	if !h.input.accepting() {
		return false
	}
	for _, r := range text {
		if !h.Send(input.Key{Code: input.Character, Rune: r}) {
			return false
		}
	}
	return true
}

func (h *Host) Press(code input.Code) bool {
	return h.Send(input.Key{Code: code})
}

// Resize changes the reported size and sends the event. It returns false for a size that
// [grid.ValidateTerminalSize] rejects and after [Host.Close].
func (h *Host) Resize(width, height int) bool {
	if grid.ValidateTerminalSize(width, height) != nil {
		return false
	}
	h.sizeMu.Lock()
	defer h.sizeMu.Unlock()
	if !h.input.post(input.Resize{Width: width, Height: height}) {
		return false
	}
	h.w, h.h = width, height
	return true
}

// FrameSnapshot is the output up to a full repaint, which is Frame. Frames is all of it,
// and Width and Height are the size of the repaint.
type FrameSnapshot struct {
	Width, Height int
	Frame, Frames string
}

// Repaint waits for a full frame that is drawn after all events sent so far. Use a ctx that
// ends with the program, because a program that has stopped does not answer.
func (h *Host) Repaint(ctx context.Context) (FrameSnapshot, error) {
	observed, err := h.repaint(ctx)
	return observed.FrameSnapshot, err
}

type frameObservation struct {
	FrameSnapshot
	changed <-chan struct{}
}

func (h *Host) repaint(ctx context.Context) (frameObservation, error) {
	if cause := context.Cause(ctx); cause != nil {
		return frameObservation{}, cause
	}
	result := make(chan error, 1)
	var snapshot frameObservation
	admitted := h.input.postRepaint(func(width, height int, err error) {
		if err == nil {
			snapshot.Width, snapshot.Height = width, height
			snapshot.Frame, snapshot.Frames, snapshot.changed = h.out.snapshot()
		}
		result <- err
	})
	if !admitted {
		return frameObservation{}, program.ErrStopped
	}
	select {
	case err := <-result:
		if err != nil {
			return frameObservation{}, err
		}
		return snapshot, nil
	case <-ctx.Done():
		return frameObservation{}, context.Cause(ctx)
	case <-h.input.ended:
		return frameObservation{}, program.ErrStopped
	}
}

func (h *Host) Frames() string {
	_, frames, _ := h.out.snapshot()
	return frames
}

// Frame returns the last write, which usually holds only what has changed. Use
// [Host.Repaint] for a full frame.
func (h *Host) Frame() string {
	frame, _, _ := h.out.snapshot()
	return strings.Clone(frame)
}

// Until checks cond after every write and fails the test if it does not become true in
// time. The program runs meanwhile, so cond may only read what is safe for concurrent use.
func (h *Host) Until(tb testing.TB, what string, cond func() bool) {
	tb.Helper()
	if cond == nil {
		tb.Fatal("uitest: cannot wait with a nil condition")
	}
	ctx, cancel := context.WithTimeout(tb.Context(), assertionTimeout)
	defer cancel()
	for {
		changed := h.out.Changed()
		if cond() {
			return
		}
		select {
		case <-changed:
		case <-ctx.Done():
			tb.Fatalf("uitest: timed out waiting for %s; the last frame was %q", what, h.Frame())
		}
	}
}

// Shows waits until text is on the screen. The rows are padded with spaces to the full
// width and joined by newlines.
func (h *Host) Shows(tb testing.TB, text string) {
	tb.Helper()
	h.assertText(tb, text, true)
}

// Hides waits until text is not on the screen.
func (h *Host) Hides(tb testing.TB, text string) {
	tb.Helper()
	h.assertText(tb, text, false)
}

func (h *Host) assertText(tb testing.TB, text string, want bool) {
	tb.Helper()
	ctx, cancel := context.WithTimeout(tb.Context(), assertionTimeout)
	defer cancel()
	for first := true; ; first = false {
		snapshot, err := h.observeFrame(ctx, first)
		if err != nil {
			tb.Fatalf("uitest: waiting for visibility %t of %q: %v; last frame %q", want, text, err, h.Frame())
		}
		if strings.Contains(snapshot.text, text) == want {
			return
		}
		select {
		case <-snapshot.changed:
		case <-h.input.ended:
			tb.Fatalf("uitest: host closed while waiting for visibility %t of %q", want, text)
		case <-ctx.Done():
			tb.Fatalf("uitest: timed out waiting for visibility %t of %q; last frame %q", want, text, h.Frame())
		}
	}
}

type visibleFrame struct {
	text    string
	changed <-chan struct{}
}

// observeFrame repaints for the first call of an assertion, so that all events sent before
// it count. Later calls reuse the result until there is new output.
func (h *Host) observeFrame(ctx context.Context, first bool) (visibleFrame, error) {
	h.visibilityMu.Lock()
	defer h.visibilityMu.Unlock()
	if !first && h.visibility.changed == h.out.Changed() {
		return h.visibility, nil
	}
	observation, err := h.repaint(ctx)
	if err != nil {
		return visibleFrame{}, err
	}
	screen, err := ptytest.DecodeScreen(ptytest.Size{Cols: observation.Width, Rows: observation.Height}, observation.Frame)
	if err != nil {
		return visibleFrame{}, err
	}
	h.visibility = visibleFrame{text: strings.Join(screen.Rows(), "\n"), changed: observation.changed}
	return h.visibility, nil
}

// Close ends the input and closes the writer. All calls return the same error.
func (h *Host) Close() error {
	h.closeOnce.Do(func() {
		if h.input != nil {
			h.input.close()
		}
		if h.writer != nil {
			if err := h.writer.Close(); err != nil {
				h.closeErr = fmt.Errorf("uitest: close frame writer: %w", err)
			}
		}
	})
	return h.closeErr
}

type sink struct {
	mu      sync.Mutex
	all     strings.Builder
	last    int
	changed chan struct{}
}

func newSink() *sink { return &sink{changed: make(chan struct{})} }

func (s *sink) Write(p []byte) (int, error) {
	s.mu.Lock()
	s.last = s.all.Len()
	n, err := s.all.Write(p)
	changed := s.changed
	s.changed = make(chan struct{})
	s.mu.Unlock()
	close(changed)
	return n, err
}

func (s *sink) snapshot() (frame, frames string, changed <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	frames = s.all.String()
	return frames[s.last:], frames, s.changed
}

func (s *sink) Changed() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changed
}
