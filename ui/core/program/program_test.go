package program_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

// Everything here is asserted against the bytes that reached the terminal, or against
// state the test itself owns behind a lock.
//
// Nothing reads what the component holds without going through the runtime. That state
// belongs to the program's goroutine, and a test that reached into it would be a data
// race dressed up as a test — the very thing this package exists to make unnecessary.

// host stands in for a terminal: a channel of events in, a buffer of frames out.
type host struct {
	events    chan input.Event
	inputErr  error
	frames    *frames
	writer    *term.Writer
	w, h      int
	ground    grid.Ground
	wheel     input.Wheel
	keys      input.KeyboardFeatures
	saidKeys  bool
	directory string

	// clip stands in for a system clipboard, so a test can assert on what was put
	// there instead of on the bytes that would have asked a terminal to do it.
	clipMu         sync.Mutex
	copied         []string
	refuse         bool
	pasteFor       string
	asked          int
	handed         int
	title          string
	progress       term.Progress
	rang           int
	notified       []string
	imageOwner     graphics.ImageOwner
	releasedImages []graphics.Image
}

// minimalHost is the transport boundary and nothing else. Optional terminal
// services must not be implementation requirements for an in-memory or remote host.
type minimalHost struct {
	events chan input.Event
	writer *term.Writer
	w, h   int
}

func (h *minimalHost) Input() program.EventSource  { return h }
func (h *minimalHost) Events() <-chan input.Event  { return h.events }
func (h *minimalHost) Err() error                  { return nil }
func (h *minimalHost) Writer() program.FrameWriter { return h.writer }
func (h *minimalHost) Size() (int, int, error)     { return h.w, h.h, nil }

// partialHost deliberately implements one operation from each of three unrelated
// capability families. If capabilities are grouped by convenience, all three
// disappear behind failed type assertions.
type partialHost struct {
	*minimalHost
	groundAnswer grid.Ground
	colorAnswer  grid.Depth
	localeAnswer string
	copied       []string
	notified     []string
	progress     []term.Progress
}

func (h *partialHost) Ground() grid.Ground { return h.groundAnswer }

func (h *partialHost) Color() grid.Depth { return h.colorAnswer }

func (h *partialHost) Locale() string { return h.localeAnswer }

func (h *partialHost) Copy(text string) error {
	h.copied = append(h.copied, text)
	return nil
}

func (h *partialHost) Notify(text string) error { h.notified = append(h.notified, text); return nil }

func (h *partialHost) SetProgress(progress term.Progress) error {
	h.progress = append(h.progress, progress)
	return nil
}

// stalledWriter models transport that accepted frames but cannot account for them
// before its deadline. It lets handover and shutdown be tested without a real blocked
// goroutine surviving the test.
type stalledWriter struct {
	queued  atomic.Uint64
	changes chan struct{}
}

func newStalledWriter() *stalledWriter { return &stalledWriter{changes: make(chan struct{})} }

func (w *stalledWriter) Queue([]byte) (uint64, error)     { return w.queued.Add(1), nil }
func (w *stalledWriter) Changes() <-chan struct{}         { return w.changes }
func (w *stalledWriter) Written() uint64                  { return 0 }
func (*stalledWriter) WrittenAt(time.Time) (uint64, bool) { return 0, false }
func (w *stalledWriter) Err() error                       { return nil }
func (w *stalledWriter) Drain(time.Duration) error        { return term.ErrDrainTimeout }

type stalledHost struct {
	events chan input.Event
	writer *stalledWriter
	handed atomic.Bool
}

type protocolWriter struct {
	changes <-chan struct{}
	queued  atomic.Uint64
	err     error
}

func (w *protocolWriter) Queue([]byte) (uint64, error)     { return w.queued.Add(1), nil }
func (w *protocolWriter) Changes() <-chan struct{}         { return w.changes }
func (w *protocolWriter) Written() uint64                  { return 0 }
func (*protocolWriter) WrittenAt(time.Time) (uint64, bool) { return 0, false }
func (w *protocolWriter) Err() error                       { return w.err }
func (w *protocolWriter) Drain(time.Duration) error        { return nil }

type sequenceWriter struct {
	sequences []uint64
	mu        sync.Mutex
	at        int
	written   atomic.Uint64
	changes   chan struct{}
}

func (w *sequenceWriter) Queue([]byte) (uint64, error) {
	w.mu.Lock()
	seq := w.sequences[min(w.at, len(w.sequences)-1)]
	w.at++
	w.mu.Unlock()
	w.written.Store(seq)
	select {
	case w.changes <- struct{}{}:
	default:
	}
	return seq, nil
}

func (w *sequenceWriter) Changes() <-chan struct{}         { return w.changes }
func (w *sequenceWriter) Written() uint64                  { return w.written.Load() }
func (*sequenceWriter) WrittenAt(time.Time) (uint64, bool) { return 0, false }
func (w *sequenceWriter) Err() error                       { return nil }
func (w *sequenceWriter) Drain(time.Duration) error        { return nil }

type protocolHost struct {
	events chan input.Event
	writer program.FrameWriter
}

type handoverProtocolHost struct {
	*protocolHost
	handed atomic.Bool
}

func (h *handoverProtocolHost) Hand(prepare, run func() error) error {
	if run == nil {
		return nil
	}
	if prepare != nil {
		if err := prepare(); err != nil {
			return err
		}
	}
	h.handed.Store(true)
	return run()
}

type brokenPainter struct {
	cause error
	calls int
}

func (p *brokenPainter) Paint(grid.PaintContext) error {
	p.calls++
	return p.cause
}

func (*brokenPainter) Erase(grid.PaintContext) error { return nil }

type paintedComponent struct{ painter grid.Painter }

func (c paintedComponent) Draw(v grid.View) {
	v.Paint(grid.Area(0, 0, 2, 1), 1, c.painter)
}

func (paintedComponent) Handle(input.Event) bool { return false }

type handoverPainter struct {
	cause      error
	paintCalls int
	eraseCalls int
}

func (p *handoverPainter) Paint(w grid.PaintContext) error {
	p.paintCalls++
	_, err := io.WriteString(w, "<picture>")
	return err
}

func (p *handoverPainter) Erase(grid.PaintContext) error {
	p.eraseCalls++
	return p.cause
}

type paintedHandover struct {
	runtime *program.InlineRuntime
	painter *handoverPainter
	id      uint64
	handErr error
}

func (c *paintedHandover) Draw(v grid.View) {
	v.Paint(grid.Area(0, 0, 2, 1), c.id, c.painter)
}

func (c *paintedHandover) Handle(input.Event) bool {
	c.id++
	c.handErr = c.runtime.Session().Hand(func() error { return nil })
	return true
}

// insistentHandover asks for the display again after being told it could not have it.
type insistentHandover struct {
	paintedHandover
	second error
}

func (c *insistentHandover) Handle(event input.Event) bool {
	consumed := c.paintedHandover.Handle(event)
	c.second = c.runtime.Session().Hand(func() error { return nil })
	c.runtime.Quit()
	return consumed
}

// quittingHandover reacts to a failed handover the way a component ordinarily would:
// it stops the program. That leaves no further loop turn, which is the path a
// recorded failure has to survive.
type quittingHandover struct{ paintedHandover }

func (c *quittingHandover) Handle(event input.Event) bool {
	consumed := c.paintedHandover.Handle(event)
	if c.handErr != nil {
		c.runtime.Quit()
	}
	return consumed
}

func (h *protocolHost) Input() program.EventSource  { return h }
func (h *protocolHost) Events() <-chan input.Event  { return h.events }
func (h *protocolHost) Err() error                  { return nil }
func (h *protocolHost) Writer() program.FrameWriter { return h.writer }
func (h *protocolHost) Size() (int, int, error)     { return 20, 4, nil }

func (h *stalledHost) Input() program.EventSource  { return h }
func (h *stalledHost) Events() <-chan input.Event  { return h.events }
func (h *stalledHost) Err() error                  { return nil }
func (h *stalledHost) Writer() program.FrameWriter { return h.writer }
func (h *stalledHost) Size() (int, int, error)     { return 20, 4, nil }
func (h *stalledHost) Hand(prepare, run func() error) error {
	if run == nil {
		return nil
	}
	if prepare != nil {
		if err := prepare(); err != nil {
			return err
		}
	}
	h.handed.Store(true)
	return run()
}

// newHost is somewhere for a program to run that is not a terminal.
//
// The test is asked for so the host can put itself away: a [term.Writer] has a
// goroutine behind it, and one that is never closed outlives the test that made it.
// A test's context is cancelled before its cleanups run, so whatever was drawing has
// been told to stop by the time the writer is closed.
func newHost(t *testing.T) *host {
	t.Helper()
	f := &frames{}
	writer := term.NewWriter(term.WriterConfig{Destination: f})
	h := &host{
		events: make(chan input.Event, 64),
		frames: f,
		writer: writer,
		w:      40,
		h:      10,
	}
	t.Cleanup(func() { _ = writer.Close() })
	return h
}

func (h *host) Input() program.EventSource  { return h }
func (h *host) Events() <-chan input.Event  { return h.events }
func (h *host) Err() error                  { return h.inputErr }
func (h *host) Writer() program.FrameWriter { return h.writer }
func (h *host) Size() (int, int, error)     { return h.w, h.h, nil }

// Ground says what a real terminal would only say if it were asked. A host that
// can answer this is a host that can put an interface's look under test both ways
// round, which no amount of driving keystrokes could.
func (h *host) Ground() grid.Ground { return h.ground }

func (h *host) Copy(text string) error {
	h.clipMu.Lock()
	defer h.clipMu.Unlock()
	if h.refuse {
		return errClipboardRefused
	}
	h.copied = append(h.copied, text)
	return nil
}

var errClipboardRefused = errors.New("clipboard refused")

func (h *host) ReadClipboard(ctx context.Context) (string, error) {
	h.clipMu.Lock()
	text := h.pasteFor
	h.asked++
	h.clipMu.Unlock()
	if text != "" {
		return text, nil
	}
	<-ctx.Done()
	return "", context.Cause(ctx)
}

// Hand runs it. A host with no terminal has nothing to give away, and the half
// worth testing is the program's: that the block is left behind first, that nothing
// is drawn while it is gone, and that the interface is drawn again afterwards.
func (h *host) Hand(prepare, run func() error) error {
	if run == nil {
		return nil
	}
	if prepare != nil {
		if err := prepare(); err != nil {
			return err
		}
	}
	h.clipMu.Lock()
	h.handed++
	h.clipMu.Unlock()
	return run()
}

// SetTitle, Bell and Notify record rather than send. What a host with no terminal
// does with them is nothing; what a test wants to know is that they were said.
func (h *host) SetTitle(s string) error {
	h.clipMu.Lock()
	defer h.clipMu.Unlock()
	h.title = s
	return nil
}

func (h *host) SetProgress(progress term.Progress) error {
	h.clipMu.Lock()
	defer h.clipMu.Unlock()
	h.progress = progress
	return nil
}

func (h *host) Bell() error {
	h.clipMu.Lock()
	defer h.clipMu.Unlock()
	h.rang++
	return nil
}

func (h *host) Notify(text string) error {
	h.clipMu.Lock()
	defer h.clipMu.Unlock()
	h.notified = append(h.notified, text)
	return nil
}

func (h *host) said() (title string, rang int, notified []string) {
	h.clipMu.Lock()
	defer h.clipMu.Unlock()
	return h.title, h.rang, slices.Clone(h.notified)
}

// Graphics, CellSize and Transmit answer the way a host with no terminal has to:
// there is nowhere to put a picture, and saying so is what lets an interface draw
// something else instead.
func (h *host) Graphics() graphics.Protocol { return graphics.None }

func (h *host) CellSize() (image.Point, bool) { return image.Point{}, false }

func (h *host) NativeTarget() grid.NativeTarget { return h.imageOwner.NativeTarget() }

func (h *host) Transmit(context.Context, []byte) (graphics.Resource, error) {
	return graphics.Resource{}, errors.ErrUnsupported
}

func (h *host) timesHanded() int {
	h.clipMu.Lock()
	defer h.clipMu.Unlock()
	return h.handed
}

func (h *host) copies() []string {
	h.clipMu.Lock()
	defer h.clipMu.Unlock()
	return slices.Clone(h.copied)
}

func (h *host) timesAsked() int {
	h.clipMu.Lock()
	defer h.clipMu.Unlock()
	return h.asked
}

func (h *host) send(ev input.Event) { h.events <- ev }
func (h *host) rune(r rune)         { h.send(input.Key{Code: input.Character, Rune: r}) }

func (h *host) endInput(err error) {
	h.inputErr = err
	close(h.events)
}

// frames collects what reached the terminal.
type frames struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (f *frames) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.b.Write(p)
}

func (f *frames) String() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.b.String()
}

func (f *frames) size() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.b.Len()
}

// component is a test component: it draws a line of text and counts what it was given.
//
// Its counters are atomic because a test reads them; the text it draws is only ever
// touched on the program's goroutine, which is the rule this package promises.
type component struct {
	runtime *program.Runtime

	text    string
	handled atomic.Int64
	drawn   atomic.Int64
	// consume decides whether Handle claims what it is given.
	consume bool
}

type blockingComponent struct {
	runtime *program.Runtime
	entered chan struct{}
	release chan struct{}
	quit    bool
}

func (c *blockingComponent) Draw(v grid.View) { v.Text(0, 0, "ready", grid.Style{}) }

func (c *blockingComponent) Handle(input.Event) bool {
	close(c.entered)
	<-c.release
	if c.quit {
		c.runtime.Quit()
	}
	return true
}

func (c *component) Draw(v grid.View) {
	c.drawn.Add(1)
	v.Text(0, 0, c.text, grid.Style{})
}

func (c *component) Handle(ev input.Event) bool {
	c.handled.Add(1)
	if key, ok := ev.(input.Key); ok && key.Code == input.Character {
		c.text += string(key.Rune)
	}
	return c.consume
}

// running is a program under test.
type running struct {
	host *host
	root *component
	done chan error
	t    *testing.T
}

func start(t *testing.T, prepare func(*component)) *running {
	t.Helper()
	h := newHost(t)
	root := &component{text: "ready", consume: true}
	done := make(chan error, 1)
	go func() {
		done <- runFixture(t.Context(), program.ScreenConfig{
			Host: h, Build: func(runtime *program.Runtime) (scene.Element, error) {
				root.runtime = runtime
				if prepare != nil {
					prepare(root)
				}
				return fixtureElement(root), nil
			},
		})
	}()
	return &running{host: h, root: root, done: done, t: t}
}

func (r *running) until(what string, cond func() bool) {
	r.t.Helper()
	waitFor(r.t, r.done, r.host, what, cond)
}

func (r *running) wait() error {
	r.t.Helper()
	select {
	case err := <-r.done:
		return err
	case <-time.After(10 * time.Second):
		r.t.Fatal("the program never returned")
		return nil
	}
}

// onLoop runs one test action where a component would run it. Tests are background
// observers too; using Dispatcher here keeps them from teaching callers that the
// owner-only Runtime may be driven directly from another goroutine.
type dispatching interface {
	Dispatcher() program.Dispatcher
}

// onLoop's fn runs on the owner goroutine, where FailNow cannot stop the test: it reports
// with Error, or returns what it observed through fromLoop for the test to judge.
func onLoop(t *testing.T, runtime dispatching, fn func()) {
	t.Helper()
	done := make(chan struct{})
	if err := runtime.Dispatcher().Post(func() {
		fn()
		close(done)
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for work on the interface goroutine")
	}
}

func (r *running) onLoop(fn func()) { onLoop(r.t, r.root.runtime, fn) }

// fromLoop observes one typed result from an owner goroutine. The result type belongs
// to this call rather than to running itself, which is exactly the case a generic
// method expresses: running owns the test's wait boundary without becoming a generic
// fixture. runtime remains explicit because startOn may run a component other than
// running.root.
func (r *running) fromLoop[T any](runtime dispatching, fn func() T) T {
	r.t.Helper()
	result := make(chan T, 1)
	onLoop(r.t, runtime, func() { result <- fn() })
	return <-result
}

func (r *running) quit() { r.onLoop(r.root.runtime.Quit) }

func TestTheInterfaceIsDrawnBeforeAnythingHappens(t *testing.T) {
	// A program draws before it selects. Waiting for the user to press something would
	// leave a blank terminal in front of them.
	r := start(t, nil)
	r.until("the opening frame", func() bool {
		return strings.Contains(r.host.frames.String(), "ready")
	})
	r.quit()
	if err := r.wait(); err != nil {
		t.Fatalf("program: %v", err)
	}
}

func TestInputReachesTheComponent(t *testing.T) {
	r := start(t, nil)
	r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })
	r.host.rune('!')
	r.until("the keystroke to be handled", func() bool { return r.root.handled.Load() == 1 })
	r.quit()
	if err := r.wait(); err != nil {
		t.Fatalf("program: %v", err)
	}
}

func TestAnEventTheComponentDeclinesIsDropped(t *testing.T) {
	// A component is the root of its own tree. There is nobody above it to pass an
	// unclaimed event on to, and pretending otherwise would mean inventing a policy for
	// events nobody wanted.
	r := start(t, func(c *component) { c.consume = false })
	r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })
	r.host.rune('x')
	r.until("the keystroke to be offered", func() bool { return r.root.handled.Load() == 1 })
	r.quit()
	if err := r.wait(); err != nil {
		t.Fatalf("program: %v", err)
	}
}

func TestPostRunsOnTheProgramsGoroutineAndThenDraws(t *testing.T) {
	// The whole of the concurrency model: work that happened elsewhere is applied where
	// the state lives, and what it changed is shown.
	r := start(t, nil)
	r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })

	done := make(chan struct{})
	if err := r.root.runtime.Dispatcher().Post(func() {
		r.root.text = "posted"
		close(done)
	}); err != nil {
		t.Error(err)
	}
	<-done
	r.until("the posted change to be drawn", func() bool {
		return strings.Contains(r.host.frames.String(), "posted")
	})
	r.quit()
	if err := r.wait(); err != nil {
		t.Fatalf("program: %v", err)
	}
}

func TestABurstCannotBlockTheInterfaceBehindItsOwnQueue(t *testing.T) {
	h := newHost(t)
	root := &blockingComponent{entered: make(chan struct{}), release: make(chan struct{}), quit: true}
	done := make(chan error, 1)
	go func() {
		done <- runFixture(t.Context(), program.ScreenConfig{
			Host: h, Actions: 17, Build: func(runtime *program.Runtime) (scene.Element, error) {
				root.runtime = runtime
				return fixtureElement(root), nil
			},
		})
	}()
	defer func() { _ = h.writer.Close() }()

	h.rune('q')
	<-root.entered
	posted := make(chan struct{})
	accepted, refused := 0, 0
	go func() {
		defer close(posted)
		for range 10_000 {
			switch err := root.runtime.Dispatcher().Post(func() {}); {
			case err == nil:
				accepted++
			case errors.Is(err, program.ErrQueueFull):
				refused++
			default:
				t.Error(err)
			}
		}
	}()
	select {
	case <-posted:
	case <-time.After(5 * time.Second):
		t.Fatal("a burst blocked behind work only the interface goroutine could consume")
	}
	if accepted != 17 || refused != 10_000-17 {
		t.Fatalf("accepted=%d refused=%d", accepted, refused)
	}
	close(root.release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("program: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Quit deadlocked behind the queued burst")
	}
}

func TestQuitDoesNotRunLaterWorkFromTheSameBatch(t *testing.T) {
	h := newHost(t)
	root := &blockingComponent{entered: make(chan struct{}), release: make(chan struct{})}
	done := make(chan error, 1)
	go func() {
		done <- runFixture(t.Context(), program.ScreenConfig{
			Host: h, Build: func(runtime *program.Runtime) (scene.Element, error) {
				root.runtime = runtime
				return fixtureElement(root), nil
			},
		})
	}()

	h.rune('q')
	<-root.entered
	dispatch := root.runtime.Dispatcher()
	if err := dispatch.Post(root.runtime.Quit); err != nil {
		t.Error(err)
	}
	var ran atomic.Int64
	for range 100 {
		if err := dispatch.Post(func() { ran.Add(1) }); err != nil {
			t.Error(err)
		}
	}
	close(root.release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("program: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the program did not stop at Quit")
	}
	if got := ran.Load(); got != 0 {
		t.Fatalf("%d queued task(s) ran after Quit", got)
	}
}

func TestAHostOnlyImplementsTransport(t *testing.T) {
	h := &minimalHost{
		events: make(chan input.Event),
		writer: term.NewWriter(term.WriterConfig{Destination: &frames{}}),
		w:      20,
		h:      4,
	}
	defer func() { _ = h.writer.Close() }()

	err := runFixture(t.Context(), program.ScreenConfig{
		Host: h, Build: func(runtime *program.Runtime) (scene.Element, error) {
			if !runtime.Environment().Ground().BG.Default() ||
				runtime.Environment().Color() != grid.NoColor ||
				runtime.Environment().Wheel() != (input.Wheel{}) {
				t.Error("a missing observation capability did not return its zero answer")
			}
			if got := runtime.Environment().Locale(); got != "" {
				t.Errorf("missing Locale = %q, want no claim", got)
			}
			if err := runtime.Clipboard().Copy("text"); !errors.Is(err, errors.ErrUnsupported) {
				t.Errorf("Copy without a clipboard = %v, want errors.ErrUnsupported", err)
			}
			if runtime.Images().Protocol() != graphics.None {
				t.Error("a host with no graphics reported a protocol")
			}
			if _, err := runtime.Images().Transmit(t.Context(), []byte("png")); !errors.Is(err, errors.ErrUnsupported) {
				t.Errorf("Transmit error = %v, want errors.ErrUnsupported", err)
			}
			if err := runtime.Dispatcher().Post(runtime.Quit); err != nil {
				t.Error(err)
			}
			return fixtureElement(&component{text: "ready", consume: true, runtime: runtime}), nil
		},
	})
	if err != nil {
		t.Fatalf("program: %v", err)
	}
}

func TestOptionalHostOperationsAreIndependent(t *testing.T) {
	transport := &minimalHost{
		events: make(chan input.Event),
		writer: term.NewWriter(term.WriterConfig{Destination: &frames{}}),
		w:      20,
		h:      4,
	}
	defer func() { _ = transport.writer.Close() }()

	wantGround := grid.Ground{BG: grid.RGBColor(0x12, 0x34, 0x56)}
	wantColor := grid.Depth256
	h := &partialHost{
		minimalHost:  transport,
		groundAnswer: wantGround,
		colorAnswer:  wantColor,
		localeAnswer: "en_GB.UTF-8",
	}
	err := runFixture(t.Context(), program.ScreenConfig{
		Host: h, Build: func(runtime *program.Runtime) (scene.Element, error) {
			if got := runtime.Environment().Ground(); got != wantGround {
				t.Errorf("Ground = %v, want %v", got, wantGround)
			}
			if got := runtime.Environment().Color(); got != wantColor {
				t.Errorf("Color = %v, want %v", got, wantColor)
			}
			if got := runtime.Environment().Wheel(); got != (input.Wheel{}) {
				t.Errorf("missing Wheel = %v, want zero", got)
			}
			if _, ok := runtime.Environment().Keyboard(); ok {
				t.Error("missing Keyboard reported negotiated features")
			}
			if got := runtime.Environment().Locale(); got != "en_GB.UTF-8" {
				t.Errorf("Locale = %q, want independent locale capability", got)
			}
			if err := runtime.Clipboard().Copy("copied"); err != nil {
				t.Errorf("independent Copy capability was hidden: %v", err)
			}
			if err := runtime.Clipboard().Read(t.Context(), func(string, error) {}); err == nil {
				t.Error("missing Paste capability accepted a request")
			}
			if err := runtime.Session().SetTitle("ignored"); err == nil {
				t.Error("refused operation reported success")
			}
			if err := runtime.Session().SetProgress(term.Progress{State: term.ProgressIndeterminate}); err != nil {
				t.Error(err)
			}
			if err := runtime.Session().Bell(); err == nil {
				t.Error("refused operation reported success")
			}
			if err := runtime.Session().Notify("noticed"); err != nil {
				t.Error(err)
			}
			if err := runtime.Dispatcher().Post(runtime.Quit); err != nil {
				t.Error(err)
			}
			return fixtureElement(&component{text: "ready", consume: true, runtime: runtime}), nil
		},
	})
	if err != nil {
		t.Fatalf("program: %v", err)
	}
	if !slices.Equal(h.copied, []string{"copied"}) {
		t.Errorf("copied = %q, want [copied]", h.copied)
	}
	if !slices.Equal(h.notified, []string{"noticed"}) {
		t.Errorf("notified = %q, want [noticed]", h.notified)
	}
	if !slices.Equal(h.progress, []term.Progress{{State: term.ProgressIndeterminate}}) {
		t.Errorf("progress = %+v, want one indeterminate value", h.progress)
	}
}

func TestCapabilityZeroValuesAreHarmless(t *testing.T) {
	var environment program.Environment
	if !environment.Ground().BG.Default() || environment.Color() != grid.NoColor || environment.Wheel() != (input.Wheel{}) {
		t.Fatal("zero Environment reported host facts")
	}
	if _, ok := environment.Keyboard(); ok {
		t.Fatal("zero Environment reported a keyboard negotiation")
	}

	var clipboard program.Clipboard
	if err := clipboard.Copy("text"); !errors.Is(err, program.ErrStopped) {
		t.Fatalf("zero Clipboard copy = %v, want ErrStopped", err)
	}
	if err := clipboard.Read(t.Context(), func(string, error) {}); err == nil {
		t.Fatal("zero Clipboard accepted a paste request")
	}

	var images program.Images
	if err := images.Release(graphics.Resource{}); !errors.Is(err, program.ErrStopped) {
		t.Fatal(err)
	}
	if images.Protocol() != graphics.None {
		t.Fatal("zero Images reported a protocol")
	}
	if _, err := images.Transmit(t.Context(), []byte("png")); !errors.Is(err, program.ErrStopped) {
		t.Fatalf("zero Images.Transmit error = %v, want ErrStopped", err)
	}

	var session program.Session
	called := false
	if err := session.Hand(func() error { called = true; return nil }); !errors.Is(err, program.ErrStopped) || called {
		t.Fatalf("zero Session.Hand = %v, called %v", err, called)
	}
	if err := session.Suspend(); !errors.Is(err, program.ErrStopped) {
		t.Fatalf("zero Session.Suspend error = %v, want ErrStopped", err)
	}
	if err := session.SetTitle("ignored"); err == nil {
		t.Error("refused operation reported success")
	}
	if err := session.SetProgress(term.Progress{State: term.ProgressIndeterminate}); err == nil {
		t.Error("refused operation reported success")
	}
	if err := session.Bell(); err == nil {
		t.Error("refused operation reported success")
	}
	if err := session.Notify("ignored"); err == nil {
		t.Error("refused operation reported success")
	}
}

func TestRefreshAsksForAFrame(t *testing.T) {
	r := start(t, nil)
	r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })
	settled := r.root.drawn.Load()
	r.onLoop(r.root.runtime.Refresh)
	r.until("another frame", func() bool { return r.root.drawn.Load() > settled })
	r.quit()
	if err := r.wait(); err != nil {
		t.Fatalf("program: %v", err)
	}
}

// The tests about a clock are the ones that have to prove a negative: that nothing
// ticked after it was stopped, that an idle program wrote nothing more. Waiting a
// while and looking again only ever proves that nothing happened *yet*, and it costs
// the wait every run. Inside a bubble the clock is this test's own — it moves only
// when every goroutine in here has nothing left to do — so "and then nothing happened
// for sixty milliseconds" is a statement about the program rather than about the
// machine it ran on, and it is instant. It also holds the program to a second claim
// nobody had written down: a bubble does not end until the goroutines inside it do.

func TestAfterRunsOnceOnTheInterfaceOwner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := start(t, nil)
		r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })

		var calls atomic.Int64
		r.onLoop(func() {
			after(t, r.root.runtime, 5*time.Millisecond, func() {
				r.root.text = "after"
				calls.Add(1)
			})
		})
		r.until("the one-shot callback", func() bool { return calls.Load() == 1 })
		time.Sleep(100 * time.Millisecond)
		if got := calls.Load(); got != 1 {
			t.Fatalf("one-shot callback ran %d times", got)
		}
		r.until("the callback state to be drawn", func() bool {
			return strings.Contains(r.host.frames.String(), "after")
		})
		r.quit()
		if err := r.wait(); err != nil {
			t.Fatalf("program: %v", err)
		}
	})
}

func TestNonPositiveAfterRunsOnTheNextOwnerTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := start(t, nil)
		r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })

		var calls atomic.Int64
		r.onLoop(func() {
			for _, delay := range []time.Duration{0, -time.Nanosecond} {
				after(t, r.root.runtime, delay, func() { calls.Add(1) })
			}
			if calls.Load() != 0 {
				t.Error("a non-positive delay ran inline instead of returning to the owner queue")
			}
		})
		r.until("both ready callbacks", func() bool { return calls.Load() == 2 })
		time.Sleep(time.Millisecond)
		if got := calls.Load(); got != 2 {
			t.Fatalf("ready callbacks ran %d times, want once each", got)
		}
		r.quit()
		if err := r.wait(); err != nil {
			t.Fatalf("program: %v", err)
		}
	})
}

func TestAfterCanBeStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := start(t, nil)
		r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })

		var calls atomic.Int64
		var stop func()
		r.onLoop(func() {
			stop = after(t, r.root.runtime, 5*time.Millisecond, func() { calls.Add(1) })
			stop()
			stop()
		})
		time.Sleep(100 * time.Millisecond)
		if got := calls.Load(); got != 0 {
			t.Fatalf("stopped one-shot callback ran %d times", got)
		}
		r.quit()
		if err := r.wait(); err != nil {
			t.Fatalf("program: %v", err)
		}
	})
}

func TestEveryTicksUntilItIsStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := start(t, nil)
		r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })

		var ticks atomic.Int64
		var stop func()
		r.onLoop(func() { stop = every(t, r.root.runtime, 5*time.Millisecond, func() { ticks.Add(1) }) })
		r.until("the clock to tick", func() bool { return ticks.Load() >= 3 })

		r.onLoop(stop)
		time.Sleep(30 * time.Millisecond)
		settled := ticks.Load()
		time.Sleep(60 * time.Millisecond)
		if grown := ticks.Load() - settled; grown != 0 {
			t.Fatalf("the clock ticked %d more times after being stopped", grown)
		}
		// Stopping twice is not an error: an owner that stops a clock on more than one
		// path should not have to remember which one ran.
		r.onLoop(stop)

		r.quit()
		if err := r.wait(); err != nil {
			t.Fatalf("program: %v", err)
		}
	})
}

func TestEveryStopsWhenTheProgramDoes(t *testing.T) {
	// A clock nobody stopped must not outlive the program it was drawing for.
	synctest.Test(t, func(t *testing.T) {
		r := start(t, nil)
		r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })

		var ticks atomic.Int64
		r.onLoop(func() { every(t, r.root.runtime, 5*time.Millisecond, func() { ticks.Add(1) }) })
		r.until("the clock to tick", func() bool { return ticks.Load() >= 2 })

		r.quit()
		if err := r.wait(); err != nil {
			t.Fatalf("program: %v", err)
		}
		time.Sleep(30 * time.Millisecond)
		settled := ticks.Load()
		time.Sleep(60 * time.Millisecond)
		if grown := ticks.Load() - settled; grown != 0 {
			t.Fatalf("the clock ticked %d more times after the program ended", grown)
		}
	})
}

func TestEveryDoesNotReplayTicksMissedWhileTheInterfaceIsBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHost(t)
		root := &blockingComponent{entered: make(chan struct{}), release: make(chan struct{})}
		done := make(chan error, 1)
		go func() {
			done <- runFixture(t.Context(), program.ScreenConfig{
				Host: h, Build: func(runtime *program.Runtime) (scene.Element, error) {
					root.runtime = runtime
					return fixtureElement(root), nil
				},
			})
		}()
		waitFor(t, done, h, "the opening frame", func() bool { return h.frames.size() > 0 })

		var ticks atomic.Int64
		var stop func()
		onLoop(t, root.runtime, func() {
			stop = every(t, root.runtime, time.Millisecond, func() {
				ticks.Add(1)
				stop()
			})
		})
		h.rune('b')
		<-root.entered
		time.Sleep(100 * time.Millisecond)
		close(root.release)
		waitFor(t, done, h, "the current tick", func() bool { return ticks.Load() > 0 })
		time.Sleep(20 * time.Millisecond)
		if got := ticks.Load(); got != 1 {
			t.Fatalf("the clock replayed %d missed ticks, want one current advance", got)
		}
		onLoop(t, root.runtime, root.runtime.Quit)
		if err := <-done; err != nil {
			t.Fatalf("program: %v", err)
		}
	})
}

func TestAnIntervalOfNothingIsNotAClock(t *testing.T) {
	r := start(t, nil)
	r.until("opening frame", func() bool { return r.host.frames.size() > 0 })
	r.onLoop(func() {
		scope, err := r.root.runtime.NewScope(program.ScopeConfig{})
		if err != nil {
			t.Error(err)
			return
		}
		defer scope.Close()
		if _, err := scope.Every(0, func() { t.Error("invalid clock ran") }); err == nil {
			t.Error("zero interval accepted")
		}
		if _, err := scope.Every(time.Millisecond, nil); err == nil {
			t.Error("nil callback accepted")
		}
	})
	r.quit()
	if err := r.wait(); err != nil {
		t.Fatal(err)
	}
}

func TestPostAfterTheProgramHasStoppedIsDropped(t *testing.T) {
	// Blocking a caller for ever would be worse than losing work there is nothing left
	// to show.
	r := start(t, nil)
	r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })
	runtime := r.root.runtime
	dispatch := runtime.Dispatcher()
	onLoop(t, runtime, runtime.Quit)
	if err := r.wait(); err != nil {
		t.Fatalf("program: %v", err)
	}

	settled := make(chan struct{})
	go func() {
		defer close(settled)
		for range 100 {
			if err := dispatch.Post(func() {}); err == nil {
				t.Error("refused operation reported success")
			}
		}
		if err := dispatch.Post(nil); err == nil {
			t.Error("refused operation reported success")
		}
	}()
	select {
	case <-settled:
	case <-time.After(5 * time.Second):
		t.Fatal("posting to a program that has stopped blocked the caller")
	}
}

func TestTheInputEndingEndsTheProgram(t *testing.T) {
	r := start(t, nil)
	r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })
	r.host.endInput(nil)
	if err := r.wait(); err != nil {
		t.Fatalf("program: %v", err)
	}
}

func TestAnInputFailureEndsTheProgramWithItsCause(t *testing.T) {
	r := start(t, nil)
	r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })
	cause := errors.New("ssh transport disconnected")
	r.host.endInput(cause)
	if err := r.wait(); !errors.Is(err, cause) {
		t.Fatalf("program error = %v, want input cause", err)
	}
}

func TestACancelledContextEndsTheProgramWithoutAnError(t *testing.T) {
	// Being asked to stop is not a failure.
	h := newHost(t)
	root := &component{text: "ready", consume: true}
	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		done <- runFixture(ctx, program.ScreenConfig{Host: h, Build: func(*program.Runtime) (scene.Element, error) { return fixtureElement(root), nil }})
	}()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("program: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the program ignored the cancellation")
	}
}

func TestAResizeChangesTheGeometryAndRepaints(t *testing.T) {
	r := start(t, nil)
	r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })
	r.host.send(input.Resize{Width: 20, Height: 4})
	// A full repaint at the new size positions the cursor on a row only the new geometry
	// has.
	r.until("a frame at the new size", func() bool {
		return strings.Contains(r.host.frames.String(), "\x1b[4;")
	})
	// It is the program's own event: the component is never offered it, because it has
	// nothing to decide about it.
	if got := r.root.handled.Load(); got != 0 {
		t.Fatalf("the component was offered %d events, want none", got)
	}
	r.quit()
	if err := r.wait(); err != nil {
		t.Fatalf("program: %v", err)
	}
}

func TestHostSizesAreValidatedBeforeTheyReachTheGrid(t *testing.T) {
	for _, size := range []image.Point{
		{},
		image.Pt(-1, 10),
		image.Pt(10, -1),
		image.Pt(grid.MaxTerminalCells, 2),
	} {
		t.Run(size.String(), func(t *testing.T) {
			host := &minimalHost{w: size.X, h: size.Y}
			built := false
			err := runFixture(t.Context(), program.ScreenConfig{
				Host: host, Build: func(*program.Runtime) (scene.Element, error) {
					built = true
					return fixtureElement(&component{}), nil
				},
			})
			if !errors.Is(err, grid.ErrInvalidTerminalSize) {
				t.Fatalf("error = %v, want ErrInvalidSize", err)
			}
			if built {
				t.Fatal("component was built for an invalid surface")
			}
		})
	}
	if err := grid.ValidateTerminalSize(grid.MaxTerminalCells, 1); err != nil {
		t.Fatalf("maximum bounded surface was rejected: %v", err)
	}
}

func TestAnInvalidResizeEndsTheProgramInsteadOfAllocatingIt(t *testing.T) {
	r := start(t, nil)
	r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })
	r.host.send(input.Resize{Width: grid.MaxTerminalCells, Height: 2})
	if err := r.wait(); !errors.Is(err, grid.ErrInvalidTerminalSize) {
		t.Fatalf("program error = %v, want ErrInvalidSize", err)
	}
	if got := r.root.handled.Load(); got != 0 {
		t.Fatalf("component was offered invalid host geometry %d time(s)", got)
	}
}

func TestRegainingFocusRepaintsAndReachesTheApplication(t *testing.T) {
	// Another program may have written to the terminal while this one was not in front,
	// so what it is showing can no longer be assumed. The application is told as well:
	// it hears FocusOut, and an attention policy built on one half is guesswork.
	r := start(t, nil)
	r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })
	settled := r.host.frames.size()
	r.host.send(input.FocusIn{})
	r.until("a repaint", func() bool { return r.host.frames.size() > settled })
	r.until("the focus report", func() bool { return r.root.handled.Load() == 1 })
	r.quit()
	if err := r.wait(); err != nil {
		t.Fatalf("program: %v", err)
	}
}

func TestAnIdleProgramStopsWriting(t *testing.T) {
	// The reason the presenter exists: a terminal written to on every pass is a terminal
	// whose cursor never blinks and whose remote session never settles.
	//
	// Four hundred milliseconds of a bubble's clock, which pass the moment there is
	// nothing left for the program to do — so this asks whether an idle program has
	// anything to do at all, rather than whether it managed to stay quiet for a while.
	synctest.Test(t, func(t *testing.T) {
		r := start(t, nil)
		r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })
		time.Sleep(150 * time.Millisecond)
		settled := r.host.frames.size()
		time.Sleep(400 * time.Millisecond)
		if grown := r.host.frames.size() - settled; grown != 0 {
			t.Fatalf("an idle program wrote %d more bytes", grown)
		}
		r.quit()
		if err := r.wait(); err != nil {
			t.Fatalf("program: %v", err)
		}
	})
}

func TestABurstOfUpdatesIsCoalescedIntoFewerFrames(t *testing.T) {
	// A stream of updates arriving faster than a terminal can be redrawn must not become
	// a frame each, or the interface spends its time drawing instead of keeping up.
	synctest.Test(t, func(t *testing.T) {
		r := start(t, nil)
		r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })
		before := r.root.drawn.Load()

		const updates = 200
		settled := make(chan struct{})
		for i := range updates {
			if err := r.root.runtime.Dispatcher().Post(func() {
				r.root.text = strings.Repeat(".", i%20)
				if i == updates-1 {
					close(settled)
				}
			}); err != nil {
				t.Error(err)

				// Long enough for every frame the throttle held back to come due, which in a
				// bubble is however long the program still has something waiting to happen.
			}
		}
		<-settled

		time.Sleep(100 * time.Millisecond)
		if frames := r.root.drawn.Load() - before; frames >= updates {
			t.Fatalf("%d updates produced %d frames, want them coalesced", updates, frames)
		}
		r.quit()
		if err := r.wait(); err != nil {
			t.Fatalf("program: %v", err)
		}
	})
}

func TestTheLastUpdateOfABurstIsStillDrawn(t *testing.T) {
	// Coalescing must not lose the tail: a frame turned away for arriving too soon has
	// to come due, or the final state of a stream is never shown.
	synctest.Test(t, func(t *testing.T) {
		r := start(t, nil)
		showing := func(value string) bool {
			screen, err := ptytest.NewScreen(ptytest.Size{Cols: r.host.w, Rows: r.host.h})
			if err != nil {
				t.Fatal(err)
			}
			if err := screen.Apply([]byte(r.host.frames.String())); err != nil {
				t.Fatal(err)
			}
			if err := screen.Flush(); err != nil {
				t.Fatal(err)
			}
			return strings.Contains(strings.Join(screen.Rows(), "\n"), value)
		}
		r.until("the opening frame", func() bool { return r.host.frames.size() > 0 })
		for range 20 {
			if err := r.root.runtime.Dispatcher().Post(func() { r.root.text = "middle" }); err != nil {
				t.Error(err)
			}
		}
		r.until("the intermediate update to be drawn", func() bool {
			return showing("middle")
		})
		if err := r.root.runtime.Dispatcher().Post(func() { r.root.text = "final" }); err != nil {
			t.Error(err)
		}
		r.until("the last update to be drawn", func() bool {
			return showing("final")
		})
		r.quit()
		if err := r.wait(); err != nil {
			t.Fatalf("program: %v", err)
		}
	})
}

func TestAFailedTerminalEndsTheProgramWithItsError(t *testing.T) {
	// An interface that cannot reach its terminal has nothing left to do, and a runtime
	// that kept going would spin on the same error for ever.
	h := newHost(t)
	faultWriter := term.NewWriter(term.WriterConfig{Destination: brokenTerminal{}})
	t.Cleanup(func() { _ = faultWriter.Close() })
	h.writer = faultWriter
	done := make(chan error, 1)
	go func() {
		done <- runFixture(t.Context(), program.ScreenConfig{Host: h, Build: func(*program.Runtime) (scene.Element, error) { return fixtureElement(&component{text: "ready"}), nil }})
	}()
	select {
	case err := <-done:
		if !errors.Is(err, errBrokenTerminal) {
			t.Fatalf("program returned %v, want the write failure", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the program kept going after the terminal failed")
	}
}

func TestAPartialTerminalWriteStopsPublicationAndPreservesItsCause(t *testing.T) {
	// Once an unknown prefix of a frame has reached the terminal, retrying the frame
	// would duplicate that prefix and continuing would put later output after a frame
	// whose state is unknown. The only sound result is to stop with the cause intact.
	dst := &partialTerminal{}
	faultWriter := term.NewWriter(term.WriterConfig{Destination: dst})
	t.Cleanup(func() { _ = faultWriter.Close() })
	h := newHost(t)
	h.writer = faultWriter

	err := runFixture(t.Context(), program.ScreenConfig{
		Host: h, Build: func(*program.Runtime) (scene.Element, error) {
			return fixtureElement(&component{text: "a frame long enough to be only partly written"}), nil
		},
	})
	if !errors.Is(err, errBrokenTerminal) {
		t.Fatalf("program error = %v, want partial-write cause", err)
	}
	prefix, calls := dst.result()
	if prefix == "" {
		t.Fatal("the injected failure did not write a visible prefix")
	}
	if calls != 1 {
		t.Fatalf("terminal Write called %d times after partial failure, want 1", calls)
	}
}

func TestAProgramWithNoComponentIsRefused(t *testing.T) {
	if err := runFixture(t.Context(), program.ScreenConfig{Host: newHost(t)}); err == nil {
		t.Fatal("a program with nothing to draw was accepted")
	}
	if err := runFixture(t.Context(), program.ScreenConfig{Host: newHost(t), Build: func(*program.Runtime) (scene.Element, error) { return fixtureElement(nil), nil }}); err == nil {
		t.Fatal("a builder that returned no component was accepted")
	}
}

func TestAFrameWriterMustProvideALiveChangesStream(t *testing.T) {
	root := func(*program.Runtime) (scene.Element, error) { return fixtureElement(&component{text: "ready"}), nil }
	withoutChanges := &protocolHost{
		events: make(chan input.Event), writer: &protocolWriter{},
	}
	if err := runFixture(t.Context(), program.ScreenConfig{Host: withoutChanges, Build: root}); err == nil || !strings.Contains(err.Error(), "no changes channel") {
		t.Fatalf("nil changes stream returned %v", err)
	}

	closed := make(chan struct{})
	close(closed)
	closedChanges := &protocolHost{
		events: make(chan input.Event), writer: &protocolWriter{changes: closed},
	}
	if err := runFixture(t.Context(), program.ScreenConfig{Host: closedChanges, Build: root}); err == nil || !strings.Contains(err.Error(), "changes channel closed") {
		t.Fatalf("closed changes stream returned %v", err)
	}

	cause := errors.New("writer transport ended")
	failedChanges := &protocolHost{
		events: make(chan input.Event), writer: &protocolWriter{changes: closed, err: cause},
	}
	if err := runFixture(t.Context(), program.ScreenConfig{Host: failedChanges, Build: root}); !errors.Is(err, cause) {
		t.Fatalf("closed failed changes stream returned %v, want its cause", err)
	}
}

func TestAFrameWriterMustAssignMonotonicNonzeroSequences(t *testing.T) {
	for name, sequences := range map[string][]uint64{
		"zero":     {0},
		"repeated": {1, 1},
	} {
		t.Run(name, func(t *testing.T) {
			writer := &sequenceWriter{sequences: sequences, changes: make(chan struct{}, 1)}
			host := &protocolHost{events: make(chan input.Event), writer: writer}
			err := runFixture(t.Context(), program.ScreenConfig{
				Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
					component := &component{text: "first", runtime: runtime}
					if len(sequences) > 1 {
						if err := runtime.Dispatcher().Post(func() { component.text = "second" }); err != nil {
							t.Error(err)
						}
					}
					return fixtureElement(component), nil
				},
			})
			if !errors.Is(err, program.ErrInvalidFrameSequence) {
				t.Fatalf("Run error = %v, want ErrInvalidFrameSequence", err)
			}
		})
	}
}

func TestShutdownPreservesAFrameFailureNotYetReportedByChanges(t *testing.T) {
	cause := errors.New("frame failed during shutdown")
	changes := make(chan struct{})
	host := &protocolHost{
		events: make(chan input.Event),
		writer: &protocolWriter{changes: changes, err: cause},
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := runFixture(ctx, program.ScreenConfig{
		Host: host, Build: func(*program.Runtime) (scene.Element, error) {
			cancel()
			return fixtureElement(&component{text: "last frame"}), nil
		},
	})
	if !errors.Is(err, cause) {
		t.Fatalf("shutdown returned %v, want pending writer failure", err)
	}
}

func TestAFrameConstructionFailureNeverBecomesAPresentedFrame(t *testing.T) {
	cause := errors.New("image encoder failed")
	for _, inline := range []bool{false, true} {
		name := "screen"
		if inline {
			name = "inline"
		}
		t.Run(name, func(t *testing.T) {
			writer := &protocolWriter{changes: make(chan struct{})}
			host := &protocolHost{events: make(chan input.Event), writer: writer}
			painter := &brokenPainter{cause: cause}
			var err error
			if inline {
				err = runFixture(t.Context(), program.InlineConfig{Host: host, Build: func(*program.InlineRuntime) (scene.Element, error) {
					return fixtureElement(paintedComponent{painter: painter}), nil
				}})
			} else {
				err = runFixture(t.Context(), program.ScreenConfig{Host: host, Build: func(*program.Runtime) (scene.Element, error) {
					return fixtureElement(paintedComponent{painter: painter}), nil
				}})
			}

			if !errors.Is(err, cause) {
				t.Fatalf("Run error = %v, want painter cause", err)
			}
			if painter.calls != 1 {
				t.Fatalf("painter called %d times, want no teardown retry after failure", painter.calls)
			}
			wantFrames := uint64(0)
			if inline {
				// The failed logical frame is absent; only the independent cursor-restoring
				// tail that gives the terminal back is accepted.
				wantFrames = 1
			}
			if got := writer.queued.Load(); got != wantFrames {
				t.Fatalf("writer accepted %d frame(s), want %d", got, wantFrames)
			}
		})
	}
}

func TestAFrameFailureDuringHandoverEndsTheSameProgramState(t *testing.T) {
	cause := errors.New("image erase failed")
	host := newHost(t)
	root := &paintedHandover{painter: &handoverPainter{cause: cause}, id: 1}
	done := make(chan error, 1)
	go func() {
		done <- runFixture(t.Context(), program.InlineConfig{
			Host: host, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
				root.runtime = runtime
				return fixtureElement(root), nil
			},
		})
	}()
	waitFor(t, done, host, "the opening picture", func() bool {
		return strings.Contains(host.frames.String(), "<picture>")
	})

	host.send(input.Key{Code: input.Character, Rune: 'h'})
	if err := <-done; !errors.Is(err, cause) {
		t.Fatalf("Run error = %v, want handover frame cause", err)
	}
	if !errors.Is(root.handErr, cause) {
		t.Fatalf("Hand error = %v, want frame cause", root.handErr)
	}
	if root.painter.paintCalls != 1 || root.painter.eraseCalls != 1 {
		t.Fatalf("painter calls = paint %d erase %d, want no retry after handover failure",
			root.painter.paintCalls, root.painter.eraseCalls)
	}
	if host.timesHanded() != 0 {
		t.Fatal("host received ownership after the handover frame failed")
	}
}

func TestAFailedDisplayIsNotBuiltAgainForASecondHandover(t *testing.T) {
	cause := errors.New("image erase failed")
	host := newHost(t)
	root := &insistentHandover{}
	root.painter, root.id = &handoverPainter{cause: cause}, 1
	done := make(chan error, 1)
	go func() {
		done <- runFixture(t.Context(), program.InlineConfig{
			Host: host, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
				root.runtime = runtime
				return fixtureElement(root), nil
			},
		})
	}()
	waitFor(t, done, host, "the opening picture", func() bool {
		return strings.Contains(host.frames.String(), "<picture>")
	})

	host.send(input.Key{Code: input.Character, Rune: 'h'})
	if err := <-done; !errors.Is(err, cause) {
		t.Fatalf("Run error = %v, want handover frame cause", err)
	}
	if !errors.Is(root.handErr, cause) {
		t.Fatalf("first Hand = %v, want frame cause", root.handErr)
	}
	if !errors.Is(root.second, program.ErrDisplayFailed) {
		t.Fatalf("second Hand = %v, want ErrDisplayFailed", root.second)
	}
	// The painter belongs to the application. A construction known to fail must not
	// make its side effects happen again.
	if root.painter.paintCalls != 1 || root.painter.eraseCalls != 1 {
		t.Fatalf("painter calls = paint %d erase %d, want one of each",
			root.painter.paintCalls, root.painter.eraseCalls)
	}
	if host.timesHanded() != 0 {
		t.Fatal("host received ownership after the display failed")
	}
}

func TestAHandoverFailureIsReportedWhenTheComponentStopsTheProgram(t *testing.T) {
	cause := errors.New("image erase failed")
	host := newHost(t)
	root := &quittingHandover{paintedHandover{painter: &handoverPainter{cause: cause}, id: 1}}
	done := make(chan error, 1)
	go func() {
		done <- runFixture(t.Context(), program.InlineConfig{
			Host: host, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
				root.runtime = runtime
				return fixtureElement(root), nil
			},
		})
	}()
	waitFor(t, done, host, "the opening picture", func() bool {
		return strings.Contains(host.frames.String(), "<picture>")
	})

	host.send(input.Key{Code: input.Character, Rune: 'h'})
	err := <-done
	if !errors.Is(root.handErr, cause) {
		t.Fatalf("Hand error = %v, want frame cause", root.handErr)
	}
	// Quit ends the loop before it can draw again, so nothing but the recorded
	// failure is left to carry the cause out of Run.
	if !errors.Is(err, cause) {
		t.Fatalf("Run error = %v, want the recorded failure to survive Quit", err)
	}
}

func TestZeroRuntimesAreInert(t *testing.T) {
	var runtime program.Runtime
	runtime.Refresh()
	runtime.Quit()
	if err := runtime.Dispatcher().Post(func() { t.Error("zero dispatcher ran work") }); !errors.Is(err, program.ErrStopped) {
		t.Fatal(err)
	}
	if _, err := runtime.NewScope(program.ScopeConfig{}); !errors.Is(err, program.ErrStopped) {
		t.Fatal(err)
	}
	var scope program.Scope
	if _, err := scope.Start(program.Work[int]{Run: func(context.Context) (int, error) {
		t.Error("zero scope started a worker")
		return 0, nil
	}}); !errors.Is(err, program.ErrScopeClosed) {
		t.Fatal(err)
	}
	if _, err := scope.After(time.Nanosecond, func() { t.Error("zero timer ran") }); !errors.Is(err, program.ErrScopeClosed) {
		t.Fatal(err)
	}
	if _, err := scope.Every(time.Nanosecond, func() { t.Error("zero timer ran") }); !errors.Is(err, program.ErrScopeClosed) {
		t.Fatal(err)
	}
	var inline program.InlineRuntime
	if err := publish(&inline, measurer{
		measure: func(int) int { t.Error("zero runtime measured content"); return 1 },
		draw:    func(grid.View) { t.Error("zero runtime drew content") },
	}); !errors.Is(err, program.ErrStopped) {
		t.Fatal(err)
	}
}

func TestSuspendRequiresAHandoverHost(t *testing.T) {
	host := newHost(t)
	result := make(chan error, 1)
	called := false
	err := runFixture(t.Context(), program.ScreenConfig{
		Host: &minimalHost{events: host.events, writer: host.writer, w: host.w, h: host.h}, Build: func(runtime *program.Runtime) (scene.Element, error) {
			handErr := runtime.Session().Hand(func() error { called = true; return nil })
			if !errors.Is(handErr, errors.ErrUnsupported) {
				t.Errorf("Hand without capability = %v", handErr)
			}
			result <- runtime.Session().Suspend()
			runtime.Quit()
			return fixtureElement(&component{text: "ready"}), nil
		},
	})
	if err != nil {
		t.Fatalf("program: %v", err)
	}
	if called {
		t.Fatal("Hand ran without host ownership capability")
	}
	if err := <-result; !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("Suspend = %v, want errors.ErrUnsupported", err)
	}
}

func TestDisplayOwnershipDoesNotChangeBeforeFramesDrain(t *testing.T) {
	host := &stalledHost{events: make(chan input.Event), writer: newStalledWriter()}
	called := false
	var handErr error
	err := runFixture(t.Context(), program.ScreenConfig{
		Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
			handErr = runtime.Session().Hand(func() error {
				called = true
				return nil
			})
			runtime.Quit()
			return fixtureElement(&component{text: "ready"}), nil
		},
	})
	if !errors.Is(handErr, program.ErrFrameTimeout) {
		t.Fatalf("Hand error = %v, want ErrFrameTimeout", handErr)
	}
	if called || host.handed.Load() {
		t.Fatal("display ownership changed while an earlier frame was still pending")
	}
	if !errors.Is(err, program.ErrFrameTimeout) {
		t.Fatalf("Run error = %v, want the final undrained frame reported", err)
	}
}

func TestDisplayOwnershipDoesNotChangeAfterAWriterFailure(t *testing.T) {
	cause := errors.New("terminal output failed")
	host := &handoverProtocolHost{protocolHost: &protocolHost{
		events: make(chan input.Event),
		writer: &protocolWriter{changes: make(chan struct{}), err: cause},
	}}
	called := false
	var handErr error
	err := runFixture(t.Context(), program.ScreenConfig{
		Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
			handErr = runtime.Session().Hand(func() error {
				called = true
				return nil
			})
			runtime.Quit()
			return fixtureElement(&component{text: "ready"}), nil
		},
	})
	if !errors.Is(handErr, cause) {
		t.Fatalf("Hand error = %v, want writer failure", handErr)
	}
	if called || host.handed.Load() {
		t.Fatal("display ownership changed after the output transport had failed")
	}
	if !errors.Is(err, cause) {
		t.Fatalf("Run error = %v, want writer failure", err)
	}
}

func TestTheComponentIsGivenItsLoopBeforeItIsDrawn(t *testing.T) {
	// So that a component can hand the runtime to whatever fetches on its behalf from the
	// moment it exists, rather than having to wait for a first frame.
	h := newHost(t)
	done := make(chan error, 1)
	// The runtime comes back over a channel rather than through a variable the test
	// watches: the claim is that the component was handed one when it was built, and
	// a channel says exactly that, at the moment it happened.
	built := make(chan *program.Runtime, 1)
	go func() {
		done <- runFixture(t.Context(), program.ScreenConfig{
			Host: h, Build: func(runtime *program.Runtime) (scene.Element, error) {
				built <- runtime
				return fixtureElement(&component{text: "ready"}), nil
			},
		})
	}()
	var quit *program.Runtime
	select {
	case quit = <-built:
	case err := <-done:
		t.Fatalf("the program ended before it built anything: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("the component was never built")
	}
	if quit == nil {
		t.Fatal("the component was built without a runtime")
	}
	onLoop(t, quit, quit.Quit)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("program: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the program never returned")
	}
}

func TestAnInlineBuilderMayUseTheSessionBeforeItsRootExists(t *testing.T) {
	host := newHost(t)
	called := false
	err := runFixture(t.Context(), program.InlineConfig{
		Host: host, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
			if err := runtime.Session().Hand(func() error {
				called = true
				return nil
			}); err != nil {
				t.Fatalf("Hand during construction: %v", err)
			}
			runtime.Quit()
			return fixtureElement(&printer{text: "ready", runtime: runtime}), nil
		},
	})
	if err != nil {
		t.Fatalf("program: %v", err)
	}
	if !called || host.timesHanded() != 1 {
		t.Fatal("the session was not handed over during component construction")
	}
}

// brokenTerminal fails every write.
type brokenTerminal struct{}

var errBrokenTerminal = errors.New("the terminal went away")

func (brokenTerminal) Write([]byte) (int, error) { return 0, errBrokenTerminal }

// partialTerminal accepts a prefix and fails in the same Write call. That is the
// ambiguous transport outcome: the program can know the frame did not land whole,
// but cannot know which cells the user saw.
type partialTerminal struct {
	mu    sync.Mutex
	b     bytes.Buffer
	calls int
}

func (p *partialTerminal) Write(frame []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	n := min(7, len(frame))
	_, _ = p.b.Write(frame[:n])
	return n, errBrokenTerminal
}

func (p *partialTerminal) result() (string, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.b.String(), p.calls
}

// The inline mode's own tests. What they are about is placement: an interface that
// shares the terminal has to reach its own rows without ever naming one, and has to
// leave the terminal usable when it stops.

// printer is a component that draws a line and can send finished output above itself.
type printer struct {
	runtime *program.InlineRuntime

	text  string
	drawn atomic.Int64
	// hand is what to give the terminal to on the next event, if anything.
	hand func() error
	// handErr is what handing it over came to.
	handErr atomic.Pointer[error]
}

func (p *printer) Draw(v grid.View) {
	p.drawn.Add(1)
	v.Text(0, 0, p.text, grid.Style{})
}

func (p *printer) Handle(input.Event) bool {
	if p.hand != nil {
		run := p.hand
		p.hand = nil
		err := p.runtime.Session().Hand(run)
		p.handErr.Store(&err)
	}
	return true
}

func startInline(t *testing.T) (*host, *printer, chan error) {
	t.Helper()
	h := newHost(t)
	root := &printer{text: "prompt"}
	done := make(chan error, 1)
	go func() {
		done <- runFixture(t.Context(), program.InlineConfig{
			Host: h, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
				root.runtime = runtime
				return fixtureElement(root), nil
			},
		})
	}()
	waitFor(t, done, h, "the inline interface to draw", func() bool {
		return strings.Contains(h.frames.String(), "prompt")
	})
	return h, root, done
}

func waitFor(t *testing.T, done chan error, h *host, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		select {
		case err := <-done:
			t.Fatalf("the program ended waiting for %s: %v (frames: %q)", what, err, h.frames.String())
		case <-time.After(2 * time.Millisecond):
		}
	}
	t.Fatalf("timed out waiting for %s (frames: %q)", what, h.frames.String())
}

func TestRenderingModeIsSelectedByTheConstructedType(t *testing.T) {
	if _, exists := reflect.TypeFor[term.Features]().FieldByName("AltScreen"); exists {
		t.Fatal("duplicate screen mode setting")
	}
	if _, exists := reflect.TypeFor[program.Runtime]().MethodByName("Publisher"); exists {
		t.Fatal("screen runtime acquired publication")
	}
	if _, err := program.NewScreen(program.ScreenConfig{}); err == nil {
		t.Fatal("screen without Build accepted")
	}
	if _, err := program.NewInline(program.InlineConfig{}); err == nil {
		t.Fatal("inline without Build accepted")
	}
}

func TestAFrameIntervalCannotBeNegative(t *testing.T) {
	cfg := program.ScreenConfig{
		Host:          newHost(t),
		FrameInterval: -time.Millisecond, Build: func(*program.Runtime) (scene.Element, error) { return fixtureElement(&component{}), nil },
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("a negative frame interval passed validation")
	}
	if err := runFixture(t.Context(), cfg); err == nil {
		t.Fatal("a negative frame interval was accepted")
	}
}

func TestAnInlineInterfaceNeverNamesARowOfTheTerminal(t *testing.T) {
	// The program's rows are wherever the session's output left them, and nothing here
	// is allowed to assume otherwise.
	h, root, done := startInline(t)
	if err := root.runtime.Dispatcher().Post(func() { root.text = "typing" }); err != nil {
		t.Error(err)
	}
	waitFor(t, done, h, "the next frame", func() bool {
		return strings.Contains(h.frames.String(), "typing")
	})
	onLoop(t, root.runtime, root.runtime.Quit)
	if err := <-done; err != nil {
		t.Fatalf("program: %v", err)
	}
	if got := h.frames.String(); strings.Contains(got, "\x1b[1;1H") || strings.Contains(got, ";1H") {
		t.Fatalf("an inline frame addressed a row of the terminal: %q", got)
	}
}

func TestPrintedOutputReachesTheTerminalAboveTheInterface(t *testing.T) {
	h, root, done := startInline(t)
	if err := root.runtime.Dispatcher().Post(func() {
		if err := publish(root.runtime, measurer{
			measure: func(int) int { return 1 },
			draw:    func(v grid.View) { v.Text(0, 0, "finished", grid.Style{}) },
		}); err != nil {
			t.Error(err)
		}
	}); err != nil {
		t.Error(err)
	}
	waitFor(t, done, h, "the printed row", func() bool {
		return strings.Contains(h.frames.String(), "finished")
	})
	onLoop(t, root.runtime, root.runtime.Quit)
	if err := <-done; err != nil {
		t.Fatalf("program: %v", err)
	}

	got := h.frames.String()
	printed := strings.Index(got, "finished")
	// The interface is drawn again below what was printed, which is what pushes the
	// printed row up and into the terminal's scrollback.
	if after := strings.Index(got[printed:], "prompt"); after < 0 {
		t.Fatalf("the interface was not redrawn below the printed row: %q", got)
	}
}

func TestPrintedOutputIsNotLostToTheExit(t *testing.T) {
	// Printing and then quitting in the same breath is what a one-shot run does: say
	// the answer, then stop. Pacing must not be able to swallow the answer.
	h, root, done := startInline(t)
	if err := root.runtime.Dispatcher().Post(func() {
		if err := publish(root.runtime, measurer{
			measure: func(int) int { return 1 },
			draw:    func(v grid.View) { v.Text(0, 0, "the answer", grid.Style{}) },
		}); err != nil {
			t.Error(err)
		}
		root.runtime.Quit()
	}); err != nil {
		t.Error(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("program: %v", err)
	}
	if got := h.frames.String(); !strings.Contains(got, "the answer") {
		t.Fatalf("the printed row never reached the terminal: %q", got)
	}
}

func TestEarlyWriterCloseReportsUndeliveredPrint(t *testing.T) {
	h, root, done := startInline(t)
	if err := root.runtime.Dispatcher().Post(func() {
		if err := publish(root.runtime, measurer{
			measure: func(int) int { return 1 },
			draw:    func(v grid.View) { v.Text(0, 0, "must survive", grid.Style{}) },
		}); err != nil {
			t.Error(err)
		}
		if err := h.writer.Close(); err != nil {
			t.Error(err)
		}
		root.runtime.Quit()
	}); err != nil {
		t.Error(err)
	}
	if err := <-done; !errors.Is(err, term.ErrClosed) {
		t.Fatalf("Run = %v, want undelivered frame error", err)
	}
}

func TestTheLastStateOfAnInlineInterfaceIsWhatStays(t *testing.T) {
	// It is not taken down on the way out — it is the last thing the session said, and
	// the cursor has to end up below it so the next prompt does not land on top.
	h, root, done := startInline(t)
	if err := root.runtime.Dispatcher().Post(func() { root.text = "goodbye" }); err != nil {
		t.Error(err)
	}
	onLoop(t, root.runtime, root.runtime.Quit)
	if err := <-done; err != nil {
		t.Fatalf("program: %v", err)
	}
	got := h.frames.String()
	if !strings.Contains(got, "goodbye") {
		t.Fatalf("the last state was never drawn: %q", got)
	}
	if !strings.HasSuffix(got, "\r\n\x1b]8;;\x1b\\\x1b[0m\x1b[0 q\x1b[?25h") {
		t.Fatalf("the terminal was not handed back below the interface: %q", got)
	}
}

// measurer is a grid.Drawable built from two functions.
type measurer struct {
	measure func(width int) int
	draw    func(v grid.View)
}

func (m measurer) HeightForWidth(width int) int { return m.measure(width) }
func (m measurer) Draw(v grid.View)             { m.draw(v) }

func TestPrintingMeasuresAgainstTheBlocksOwnWidth(t *testing.T) {
	// The width is the program's to know. A caller that had to remember how wide the
	// last frame was would be keeping a copy of state the runtime already has — and
	// measuring a mutable widget from their own goroutine while they were at it.
	h, root, done := startInline(t)

	measured := make(chan int, 1)
	if err := root.runtime.Dispatcher().Post(func() {
		if err := publish(root.runtime, measurer{
			measure: func(width int) int { measured <- width; return 1 },
			draw:    func(v grid.View) { v.Text(0, 0, "printed", grid.Style{}) },
		}); err != nil {
			t.Error(err)
		}
	}); err != nil {
		t.Error(err)
	}
	waitFor(t, done, h, "the printed row", func() bool {
		return strings.Contains(h.frames.String(), "printed")
	})
	onLoop(t, root.runtime, root.runtime.Quit)
	if err := <-done; err != nil {
		t.Fatalf("program: %v", err)
	}
	if got := <-measured; got != h.w {
		t.Fatalf("measured against width %d, want the block's own %d", got, h.w)
	}
}

func TestPermanentContentIsCapturedAtAdmission(t *testing.T) {
	h, root, done := startInline(t)
	value := "accepted"
	onLoop(t, root.runtime, func() {
		if err := publish(root.runtime, measurer{measure: func(int) int { return 1 }, draw: func(v grid.View) { v.Text(0, 0, value, grid.Style{}) }}); err != nil {
			t.Error(err)
		}
		value = "changed after acceptance"
		root.runtime.Quit()
	})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if output := h.frames.String(); !strings.Contains(output, "accepted") || strings.Contains(output, "changed after acceptance") {
		t.Fatalf("publication was mutable: %q", output)
	}
}

func TestOverBudgetContentIsRefusedBeforeDrawing(t *testing.T) {
	_, root, done := startInline(t)
	onLoop(t, root.runtime, func() {
		err := publish(root.runtime, measurer{measure: func(int) int { return 1 << 28 }, draw: func(grid.View) { t.Error("over-budget content drawn") }})
		if err == nil {
			t.Error("unbounded capture accepted")
		}
		root.runtime.Quit()
	})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestPrintingNothingIsIgnored(t *testing.T) {
	h, root, done := startInline(t)
	onLoop(t, root.runtime, func() {
		if err := publish(root.runtime, nil); err != nil {
			t.Error(err)
		}
	})
	onLoop(t, root.runtime, root.runtime.Quit)
	if err := <-done; err != nil {
		t.Fatalf("program: %v", err)
	}
	_ = h
}

// startOn runs a program over a host the caller prepared, so a test can say what
// the terminal would have answered. The program is stopped when the test ends.
func startOn(t *testing.T, h *host, root func(*program.Runtime) (scene.Element, error)) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- runFixture(ctx, program.ScreenConfig{Host: h, Build: root}) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("program: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("the program never returned after its context was cancelled")
		}
	})
	return &running{host: h, done: done, t: t}
}

func TestAComponentLearnsWhatTheTerminalDrawsOn(t *testing.T) {
	// The one fact a look cannot be built without and cannot work out for itself.
	// A component reads it from the runtime it already holds.
	h := newHost(t)
	h.ground = grid.Ground{BG: grid.RGBColor(0xfd, 0xf6, 0xe3)}

	learned := make(chan grid.Ground, 1)
	r := startOn(t, h, func(l *program.Runtime) (scene.Element, error) {
		learned <- l.Environment().Ground()
		return fixtureElement(&component{text: "ready", consume: true, runtime: l}), nil
	})
	r.until("the opening frame", func() bool { return h.frames.size() > 0 })

	got := <-learned
	if got.BG.Default() {
		t.Fatal("the component was told the background was unknown")
	}
	if want := (grid.RGB{R: 0xfd, G: 0xf6, B: 0xe3}); got.BG.RGB() != want {
		t.Errorf("background = %+v, want %+v", got.BG.RGB(), want)
	}
	if got.BG.RGB().Dark() {
		t.Error("a paper-white background was taken as dark")
	}
}

// TestTheFrameIsDrawnAgainstWhatTheTerminalSaid closes the chain that starts with
// the startup probe. A widget that floats one thing over another mixes with what is
// underneath, and a cell nobody coloured has no numbers of its own — so the answer
// has to reach the surface being drawn on, not only the component. Nothing above
// this carries it: the view already knows which terminal it is bound for.
func TestTheFrameIsDrawnAgainstWhatTheTerminalSaid(t *testing.T) {
	h := newHost(t)
	h.ground = grid.Ground{FG: grid.RGBColor(0xC0, 0xCA, 0xF5), BG: grid.RGBColor(0x1A, 0x1B, 0x26)}

	drawnAgainst := make(chan grid.Ground, 1)
	r := startOn(t, h, func(l *program.Runtime) (scene.Element, error) {
		return fixtureElement(&drawer{runtime: l, seen: drawnAgainst}), nil
	})
	r.until("the opening frame", func() bool { return h.frames.size() > 0 })

	if got := <-drawnAgainst; got != h.ground {
		t.Errorf("the frame was drawn against %+v, want what the terminal said", got)
	}
}

// drawer reports the ground the frame it was handed resolves defaults against.
type drawer struct {
	runtime *program.Runtime
	seen    chan grid.Ground
}

func (d *drawer) Draw(v grid.View) {
	select {
	case d.seen <- v.Ground():
	default:
	}
	v.Text(0, 0, "ready", grid.Style{})
}

func (d *drawer) Handle(input.Event) bool { return true }

func TestAComponentIsToldWhenTheTerminalNeverSaid(t *testing.T) {
	// There is no safe guess, so the unknown has to be reportable as unknown rather
	// than as the zero colour — which is black, and would silently mean "dark" to
	// everything above it.
	h := newHost(t)

	known, dark := make(chan bool, 1), make(chan bool, 1)
	r := startOn(t, h, func(l *program.Runtime) (scene.Element, error) {
		ground := l.Environment().Ground()
		known <- !ground.BG.Default()
		dark <- ground.BG.RGB().Dark()
		return fixtureElement(&component{text: "ready", consume: true, runtime: l}), nil
	})
	r.until("the opening frame", func() bool { return h.frames.size() > 0 })

	if <-known {
		t.Fatal("a host that said nothing was reported as having said something")
	}
	if !<-dark {
		t.Error("the zero colour is not black, so this test asserts nothing")
	}
}

// recorder is a component that keeps what it was handed, so a test can assert on
// which event a reply turned into.
type recorder struct {
	runtime *program.Runtime
	handled atomic.Int64
	mu      sync.Mutex
	pastes  []string
}

func (r *recorder) Draw(v grid.View) { v.Text(0, 0, "ready", grid.Style{}) }

func (r *recorder) Handle(ev input.Event) bool {
	r.handled.Add(1)
	r.mu.Lock()
	defer r.mu.Unlock()
	if paste, ok := ev.(input.Paste); ok {
		r.pastes = append(r.pastes, paste.Text)
	}
	return true
}

func (r *recorder) pasted() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.pastes)
}

func startRecording(t *testing.T) (*running, *recorder) {
	t.Helper()
	h := newHost(t)
	rec := &recorder{}
	r := startOn(t, h, func(l *program.Runtime) (scene.Element, error) {
		rec.runtime = l
		return fixtureElement(rec), nil
	})
	r.until("the opening frame", func() bool { return h.frames.size() > 0 })
	return r, rec
}

func TestCopyGoesToTheHost(t *testing.T) {
	// Who does the copying is the host's business. A component asks, and what it
	// asked for is observable without anyone parsing an escape sequence.
	r, rec := startRecording(t)
	if !r.fromLoop(rec.runtime, func() bool { return rec.runtime.Clipboard().Copy("hello") == nil }) {
		t.Fatal("a copy the host accepts was reported as refused")
	}
	if got := r.host.copies(); len(got) != 1 || got[0] != "hello" {
		t.Errorf("the host was given %q, want [hello]", got)
	}
}

func TestCopyReportsAHostThatWillNotTakeIt(t *testing.T) {
	r, rec := startRecording(t)
	r.host.clipMu.Lock()
	r.host.refuse = true
	r.host.clipMu.Unlock()

	if r.fromLoop(rec.runtime, func() bool { return rec.runtime.Clipboard().Copy("hello") == nil }) {
		t.Error("a refused copy was reported as asked for")
	}
	if got := r.host.copies(); len(got) != 0 {
		t.Errorf("the host recorded %q after refusing", got)
	}
}

func TestClipboardReadCompletesOnItsOwnerWithoutBecomingInput(t *testing.T) {
	r, rec := startRecording(t)
	r.host.clipMu.Lock()
	r.host.pasteFor = "copied"
	r.host.clipMu.Unlock()
	result := make(chan string, 1)
	if !r.fromLoop(rec.runtime, func() bool {
		return rec.runtime.Clipboard().Read(t.Context(), func(value string, err error) {
			if err != nil {
				t.Error(err)
			}
			result <- value
		}) == nil
	}) {
		t.Fatal("read admission refused")
	}
	if value := <-result; value != "copied" {
		t.Fatalf("read = %q", value)
	}
	if got := rec.pasted(); len(got) != 0 {
		t.Fatalf("solicited read became user input: %q", got)
	}
}

func TestUnansweredReadDoesNotBlockInputAndCancellationRevokesDelivery(t *testing.T) {
	r, rec := startRecording(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if !r.fromLoop(rec.runtime, func() bool {
		return rec.runtime.Clipboard().Read(ctx, func(string, error) { t.Error("cancelled read delivered") }) == nil
	}) {
		t.Fatal("read admission refused")
	}
	r.until("the host to be asked", func() bool { return r.host.timesAsked() == 1 })
	cancel()
	r.host.rune('z')
	r.until("the key after the unanswered request", func() bool { return rec.handled.Load() >= 1 })
	if got := rec.pasted(); len(got) != 0 {
		t.Fatalf("unanswered read produced input %q", got)
	}
}

func (h *host) Wheel() input.Wheel { return h.wheel }

func (h *host) Keyboard() (input.KeyboardFeatures, bool) { return h.keys, h.saidKeys }

// ReportDirectory does nothing, which is what a host with no terminal to tell has to
// do — and reports no error, because there was nothing to fail.
func (h *host) ReportDirectory(path string) error {
	h.clipMu.Lock()
	defer h.clipMu.Unlock()
	h.directory = path
	return nil
}

func TestAComponentLearnsWhatANotchIs(t *testing.T) {
	// The fact a scroll cannot work out for itself and a component cannot read from
	// anywhere else.
	h := newHost(t)
	h.wheel = input.Wheel{Reports: 1, Rows: 3}

	got := make(chan input.Wheel, 1)
	r := startOn(t, h, func(l *program.Runtime) (scene.Element, error) {
		got <- l.Environment().Wheel()
		return fixtureElement(&component{text: "ready", consume: true, runtime: l}), nil
	})
	r.until("the opening frame", func() bool { return h.frames.size() > 0 })

	if want := (input.Wheel{Reports: 1, Rows: 3}); <-got != want {
		t.Errorf("the component was told %+v", want)
	}
}

func TestAComponentLearnsWhatTheKeyboardActuallyDoes(t *testing.T) {
	// The case this exists for: the protocol is live and no release will ever arrive.
	// Nothing in the events says so, so a component that cannot ask cannot choose a
	// different interaction.
	h := newHost(t)
	h.keys, h.saidKeys = input.KeyboardDisambiguate, true

	got := make(chan input.KeyboardFeatures, 1)
	said := make(chan bool, 1)
	r := startOn(t, h, func(l *program.Runtime) (scene.Element, error) {
		flags, ok := l.Environment().Keyboard()
		got <- flags
		said <- ok
		return fixtureElement(&component{text: "ready", consume: true, runtime: l}), nil
	})
	r.until("the opening frame", func() bool { return h.frames.size() > 0 })

	if !<-said {
		t.Fatal("the component was told nothing was known")
	}
	flags := <-got
	if !flags.Has(input.KeyboardDisambiguate) {
		t.Error("disambiguation was not reported")
	}
	if flags.Has(input.KeyboardReportEvents) {
		t.Error("releases were reported by a terminal that turned them off")
	}
}

func TestAComponentCanTellTheTerminalWhereItIs(t *testing.T) {
	// The other half of leaving a relative path to the terminal: it can only resolve
	// one against a directory it knows.
	h := newHost(t)
	done := make(chan error, 1)
	r := startOn(t, h, func(l *program.Runtime) (scene.Element, error) {
		done <- l.Session().ReportDirectory("/tmp/work")
		return fixtureElement(&component{text: "ready", consume: true, runtime: l}), nil
	})
	r.until("the opening frame", func() bool { return h.frames.size() > 0 })

	if err := <-done; err != nil {
		t.Fatalf("ReportDirectory: %v", err)
	}
	h.clipMu.Lock()
	defer h.clipMu.Unlock()
	if h.directory != "/tmp/work" {
		t.Errorf("the host was told %q", h.directory)
	}
}

func TestTheBlockIsLeftBehindBeforeAnythingElseGetsTheTerminal(t *testing.T) {
	// An editor, a pager, anything that wants the terminal for itself. The interface
	// is left in the terminal's own output with the cursor below it, so the child
	// starts on a line of its own rather than on top of a block that is no longer
	// being redrawn.
	h, root, done := startInline(t)

	var (
		drawnDuring atomic.Int64
		drawnBy     atomic.Int64
		seenDuring  atomic.Value
	)
	root.hand = func() error {
		seenDuring.Store(h.frames.String())
		before := root.drawn.Load()
		// A queued redraw cannot run until display ownership returns. Posting one here
		// gives the assertion a causal edge instead of asking the scheduler for a quiet
		// interval and hoping the request had time to run.
		root.runtime.Refresh()
		drawnDuring.Store(root.drawn.Load() - before)
		drawnBy.Store(root.drawn.Load())
		return nil
	}
	h.send(input.Key{Code: input.Character, Rune: 'e'})

	waitFor(t, done, h, "the terminal to be handed over and taken back", func() bool {
		return root.handErr.Load() != nil
	})
	if err := *root.handErr.Load(); err != nil {
		t.Fatalf("handing the terminal over: %v", err)
	}
	if h.timesHanded() != 1 {
		t.Fatalf("the host was handed the terminal %d times", h.timesHanded())
	}

	// The cursor is shown and the block finished before the child ran, and what was
	// queued had reached the terminal: a frame arriving in the middle of a child's
	// output is a frame drawn over it.
	seen, _ := seenDuring.Load().(string)
	if !strings.HasSuffix(seen, "\x1b[?25h") {
		t.Errorf("the child was given a terminal still holding the block: %q", seen)
	}
	if n := drawnDuring.Load(); n != 0 {
		t.Errorf("the interface drew %d frames while a child owned the terminal", n)
	}

	// And it is drawn again afterwards, in full, because what a child did to the
	// screen is not knowable. Against what it had drawn while the terminal was
	// somebody else's, not against now: the redraw may well have happened already.
	waitFor(t, done, h, "the interface to be drawn again", func() bool {
		return root.drawn.Load() > drawnBy.Load()
	})

	onLoop(t, root.runtime, root.runtime.Quit)
	if err := <-done; err != nil {
		t.Fatalf("the program ended with %v", err)
	}
}

func TestAnInterfaceCanSayThingsThatAreNotDrawn(t *testing.T) {
	// A window title, a bell, a notification. All three reach somebody who is looking
	// at another window, which is the one thing an interface cannot do by drawing —
	// and all three are the host's, because what they mean depends entirely on what
	// is at the other end.
	r := start(t, nil)
	r.until("the first frame", func() bool { return r.root.drawn.Load() > 0 })

	r.onLoop(func() {
		if err := r.root.runtime.Session().SetTitle("building oolong"); err != nil {
			t.Error(err)
		}
		if err := r.root.runtime.Session().Bell(); err != nil {
			t.Error(err)
		}
		if err := r.root.runtime.Session().Notify("tests passed"); err != nil {
			t.Error(err)
		}
	})
	r.until("what was said to reach the terminal", func() bool {
		title, rang, notified := r.host.said()
		return title == "building oolong" && rang == 1 && len(notified) == 1
	})

	r.quit()
	if err := r.wait(); err != nil {
		t.Fatalf("the program ended with %v", err)
	}
}

func (h *host) ReleaseImage(img graphics.Resource) error {
	return h.imageOwner.Release(img, func(wire graphics.Image) error { h.releasedImages = append(h.releasedImages, wire); return nil })
}
