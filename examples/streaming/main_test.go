package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
)

// host is a terminal-shaped fault boundary: events enter causally through one source
// and encoded frames leave through a synchronized buffer. The deeper program and term
// suites inject partial writes, drain timeouts and teardown faults at this same seam;
// these tests keep the canonical interface focused on its product transitions.
type host struct {
	events chan input.Event
	out    *buffer
	writer *term.Writer
}

func newHost(t *testing.T) *host {
	t.Helper()
	b := &buffer{}
	h := &host{events: make(chan input.Event, 64), out: b, writer: term.NewWriter(term.WriterConfig{Destination: b})}
	t.Cleanup(func() {
		if err := h.writer.Close(); err != nil {
			t.Errorf("close test writer: %v", err)
		}
	})
	return h
}

func (h *host) Input() program.EventSource  { return h }
func (h *host) Events() <-chan input.Event  { return h.events }
func (h *host) Err() error                  { return nil }
func (h *host) Writer() program.FrameWriter { return h.writer }
func (h *host) Size() (int, int, error)     { return 60, 12, nil }
func (h *host) Ground() grid.Ground         { return grid.Ground{} }
func (h *host) Copy(string) error           { return errors.ErrUnsupported }
func (h *host) Wheel() input.Wheel          { return input.Wheel{} }

func (h *host) Keyboard() (input.KeyboardFeatures, bool) {
	return 0, false
}

func (h *host) ReportDirectory(string) error { return nil }
func (h *host) SetTitle(string) error        { return nil }
func (h *host) Bell() error                  { return nil }
func (h *host) Notify(string) error          { return nil }

func (h *host) Hand(prepare, run func() error) error {
	if run == nil {
		return nil
	}
	if prepare != nil {
		if err := prepare(); err != nil {
			return err
		}
	}
	return run()
}

func (h *host) typeText(s string) {
	for _, r := range s {
		h.events <- input.Key{Code: input.Character, Rune: r}
	}
}

type buffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func awaitText(t *testing.T, h *host, want ...string) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		output := h.out.String()
		found := true
		for _, text := range want {
			found = found && strings.Contains(output, text)
		}
		if found {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("never saw %q on the terminal; what arrived was:\n%s", want, h.out.String())
}

type state struct {
	active, open, dialog bool
	blocks               int
	first                base.BlockID
	written              bool
	status               string
	prompt               string
}

func stateOf(t *testing.T, c *chat) state {
	t.Helper()
	var result state
	if err := c.runtime.Dispatcher().Dispatch(t.Context(), func() error {
		result = state{
			active: c.document != nil, open: c.item != nil && c.item.State() == base.ContentLive,
			dialog: c.dialog.Controller().Open(), blocks: c.content.Len(), first: c.content.FirstBlock(),
			status: c.status.Label, prompt: c.composer.Controller().Text(),
			written: c.item != nil && written(c.item),
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return result
}

func awaitState(t *testing.T, c *chat, want func(state) bool) state {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	var got state
	for time.Now().Before(deadline) {
		got = stateOf(t, c)
		if want(got) {
			return got
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("state did not settle; last state was %+v", got)
	return got
}

func runSource(t *testing.T, h *host, source replySource) (*chat, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	started := make(chan *chat, 1)
	done := make(chan error, 1)
	go func() {
		app, err := program.NewInline(program.InlineConfig{Host: h, Build: func(runtime *program.InlineRuntime) (scene.Element, error) { //nolint:contextcheck // Runtime scopes inherit ctx from Run; the app does not own a second parent lifetime.
			c, chatErr := newChatWithSource(runtime, source)
			if chatErr != nil {
				return scene.Element{}, chatErr
			}
			started <- c
			return c.Element(), nil
		}})
		if err == nil {
			err = app.Run(ctx)
		}
		done <- err
	}()

	var c *chat
	select {
	case c = <-started:
	case err := <-done:
		t.Fatalf("the program stopped during startup: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("the program did not start")
	}
	stop := func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("the program ended with %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Error("the program did not stop when its context was cancelled")
		}
	}
	return c, stop
}

func approve(t *testing.T, h *host, c *chat, prompt string) {
	t.Helper()
	h.typeText(prompt)
	h.events <- input.Key{Code: input.Enter}
	awaitState(t, c, func(s state) bool { return s.dialog })
	awaitText(t, h, "Approve prompt")
	h.events <- input.Key{Code: input.Enter}
}

func TestThePlaceholderIsUpBeforeAnybodyTypes(t *testing.T) {
	h := newHost(t)
	_, stop := runSource(t, h, func(context.Context, string, io.Writer) error { return nil })
	defer stop()
	awaitText(t, h, "Ask something")
}

func TestApprovalOwnsTheTransitionIntoBackgroundWork(t *testing.T) {
	h := newHost(t)
	called := make(chan string, 1)
	c, stop := runSource(t, h, func(_ context.Context, prompt string, dst io.Writer) error {
		called <- prompt
		_, err := io.WriteString(dst, "# Answer\n\napproved\n")
		return err
	})
	defer stop()
	awaitText(t, h, "Ask something")

	h.typeText("what is this")
	h.events <- input.Key{Code: input.Enter}
	awaitText(t, h, "Approve prompt", "Send this prompt?")
	if !stateOf(t, c).dialog {
		t.Fatal("the dialog is visible but its controller is not open")
	}
	select {
	case prompt := <-called:
		t.Fatalf("the source started before approval with %q", prompt)
	default:
	}

	h.events <- input.Key{Code: input.Enter}
	awaitText(t, h, "you", "what is this", "Answer")
	select {
	case prompt := <-called:
		if prompt != "what is this" {
			t.Errorf("source received %q", prompt)
		}
	case <-time.After(time.Second):
		t.Fatal("approval did not start the source")
	}
	awaitState(t, c, func(s state) bool { return !s.active && !s.dialog })
}

func TestFinalDocumentTransfersOnlyAfterEOFAndWritingSettles(t *testing.T) {
	h := newHost(t)
	chunks := make(chan string)
	c, stop := runSource(t, h, func(ctx context.Context, _ string, dst io.Writer) error {
		for {
			select {
			case <-ctx.Done():
				return context.Cause(ctx)
			case chunk, ok := <-chunks:
				if !ok {
					return nil
				}
				if _, err := io.WriteString(dst, chunk); err != nil {
					return err
				}
			}
		}
	})
	defer stop()
	awaitText(t, h, "Ask something")
	approve(t, h, c, "show the lifecycle")
	awaitText(t, h, "you")

	for i := range 9 {
		chunks <- fmt.Sprintf("section %d\n\n", i)
		want := fmt.Sprintf("section %d", i)
		awaitText(t, h, want)
	}
	if got := stateOf(t, c); !got.open || got.written {
		t.Fatal("receiving Markdown was finalized before EOF")
	}
	close(chunks)
	got := awaitState(t, c, func(s state) bool { return !s.active && s.written })
	if got.first <= 1 {
		t.Fatal("no stable prefix was transferred to terminal scrollback")
	}
	if got.blocks != 0 {
		t.Fatalf("retained %d finalized items after publisher accepted ownership", got.blocks)
	}
	if got.open {
		t.Fatal("the open tail survived source completion")
	}
	// The oldest section is absent from the live window but present in encoded terminal
	// output, proving transfer rather than deletion.
	awaitText(t, h, "section 0", "section 8", "complete")
}

func TestSourceFailureKeepsAcceptedOutputAndBecomesDomainState(t *testing.T) {
	h := newHost(t)
	cause := errors.New("upstream broke")
	c, stop := runSource(t, h, func(_ context.Context, _ string, dst io.Writer) error {
		_, _ = io.WriteString(dst, "accepted before failure\n\nopen tail")
		return cause
	})
	defer stop()
	awaitText(t, h, "Ask something")
	approve(t, h, c, "fail deliberately")
	awaitText(t, h, "accepted before failure", "upstream broke")
	got := awaitState(t, c, func(s state) bool { return !s.active })
	if got.status != "failed: upstream broke" {
		t.Fatalf("status is %q", got.status)
	}
}

func TestCancellationSettlesSeparatelyFromFailure(t *testing.T) {
	h := newHost(t)
	entered := make(chan struct{})
	c, stop := runSource(t, h, func(ctx context.Context, _ string, _ io.Writer) error {
		close(entered)
		<-ctx.Done()
		return context.Cause(ctx)
	})
	defer stop()
	awaitText(t, h, "Ask something")
	approve(t, h, c, "wait forever")
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("the source did not start")
	}
	h.events <- input.Key{Code: input.Character, Rune: 'x', Mods: input.Ctrl}
	awaitText(t, h, "cancelled")
	got := awaitState(t, c, func(s state) bool { return !s.active })
	if got.status != "cancelled" {
		t.Fatalf("status is %q", got.status)
	}
}

func TestCancellationCannotHideASourceFailure(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cause error
	}{
		{name: "joined", cause: errors.Join(context.Canceled, errors.New("source failed"))},
		{name: "wrapped", cause: fmt.Errorf("source failed: %w", context.Canceled)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHost(t)
			c, stop := runSource(t, h, func(context.Context, string, io.Writer) error { return tc.cause })
			defer stop()
			approve(t, h, c, "fail")
			got := awaitState(t, c, func(s state) bool { return !s.active && !s.dialog })
			if !strings.HasPrefix(got.status, "failed:") || !strings.Contains(got.status, "source failed") {
				t.Fatalf("status hid the source failure: %q", got.status)
			}
		})
	}
}

func TestAnEmptyMessageDoesNotOpenApproval(t *testing.T) {
	h := newHost(t)
	called := make(chan string, 1)
	c, stop := runSource(t, h, func(_ context.Context, prompt string, _ io.Writer) error {
		called <- prompt
		return nil
	})
	defer stop()
	awaitText(t, h, "Ask something")
	h.events <- input.Key{Code: input.Enter}
	h.typeText("x")
	got := awaitState(t, c, func(s state) bool { return s.prompt == "x" })
	if got.dialog {
		t.Fatal("an empty prompt opened approval")
	}
	select {
	case prompt := <-called:
		t.Fatalf("an empty prompt reached the source as %q", prompt)
	default:
	}
}

func TestLateIngressCannotChangeTheNextReply(t *testing.T) {
	h := newHost(t)
	defer func() {
		if err := h.writer.Close(); err != nil {
			t.Error(err)
		}
	}()
	started := make(chan io.Writer, 2)
	c, stop := runSource(t, h, func(ctx context.Context, _ string, dst io.Writer) error {
		started <- dst
		<-ctx.Done()
		return context.Cause(ctx)
	})
	defer stop()
	owner := c.runtime.Dispatcher()
	if err := owner.Invoke(t.Context(), func() error { c.startReply("first"); return nil }); err != nil {
		t.Fatal(err)
	}
	first := <-started
	var previousTask *program.Task
	if err := owner.Invoke(t.Context(), func() error {
		if _, err := first.Write([]byte("late first reply")); err != nil {
			return err
		}
		previous := c.document
		previousTask = c.producer
		cause := errors.New("local preparation failed")
		c.setOutcome(cause)
		if state := previous.Current(); state.State != content.Failed || state.SourceError != nil || !errors.Is(state.PrepareError, cause) {
			t.Errorf("retired source still needs an owner: %+v", state)
		}
		c.startReply("second")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	<-started
	<-previousTask.Settled()
	if err := owner.Dispatch(t.Context(), func() error {
		if c.document == nil || c.document.Snapshot().Final() || c.document.Snapshot().Text() != "" || !strings.Contains(c.status.Label, "receiving") {
			t.Errorf("old bytes or EOF changed next reply: %s", c.status.Label)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSemanticDismissDropsOnlyTheUnsubmittedPrompt(t *testing.T) {
	h := newHost(t)
	c, stop := runSource(t, h, func(context.Context, string, io.Writer) error { return nil })
	defer stop()
	h.typeText("unsubmitted")
	h.events <- input.Key{Code: input.Enter}
	awaitState(t, c, func(s state) bool { return s.dialog })
	if err := c.runtime.Dispatcher().Invoke(t.Context(), func() error {
		_, invokeErr := c.runtime.Scene().Invoke(t.Context(), c.dialog.Element().Target(), scene.ActionDismiss, nil)
		if c.pending != "" || c.dialog.Controller().Open() || c.document != nil || c.composer.Controller().Text() != "unsubmitted" {
			t.Errorf("dismissal left pending=%q open=%t live=%t draft=%q", c.pending, c.dialog.Controller().Open(), c.document != nil, c.composer.Controller().Text())
		}
		return invokeErr
	}); err != nil {
		t.Fatal(err)
	}
}

func written(item *base.TranscriptItem) bool {
	receipt, ok := item.Receipt()
	return ok && receipt.Snapshot().State == publication.Written
}
