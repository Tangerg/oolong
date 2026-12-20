package main

import (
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
	"github.com/Tangerg/oolong/ui/uitest"
)

// Inline output includes committed scrollback as well as the active frame.
func awaitText(t *testing.T, host *uitest.Host, want ...string) {
	t.Helper()
	host.Until(t, fmt.Sprintf("terminal output containing %q", want), func() bool {
		output := host.Frames()
		for _, text := range want {
			if !strings.Contains(output, text) {
				return false
			}
		}
		return true
	})
}

type state struct {
	active, open, dialog bool
	blocks               int
	first                base.BlockID
	tail                 *base.TranscriptItem
	status               string
	prompt               string
}

// statusLine is the status row as the user sees it, so a settled outcome that
// still drew a spinner would not compare equal.
func statusLine(c *chat) string {
	surface := grid.NewSurface(120, 1)
	c.drawStatus(surface.View())
	return strings.TrimSpace(surface.Rows()[0])
}

func stateOf(t *testing.T, c *chat) state {
	t.Helper()
	var result state
	if err := c.runtime.Dispatcher().Dispatch(t.Context(), func() error {
		tail := c.content.ItemAt(c.content.Len() - 1)
		result = state{
			active: c.document != nil, open: tail != nil && tail.State() == base.ContentLive,
			dialog: c.dialog.Controller().Open(), blocks: c.content.Len(), first: c.content.FirstBlock(),
			status: statusLine(c), prompt: c.composer.Controller().Text(),
			tail: tail,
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

func startChat(t *testing.T, source replySource) (*uitest.Host, *chat) {
	t.Helper()
	return startChatWithLimits(t, source, publication.Limits{})
}

func startChatWithLimits(t *testing.T, source replySource, limits publication.Limits) (*uitest.Host, *chat) {
	t.Helper()
	host := uitest.New(t, uitest.Config{Width: 60, Height: 12})
	started := make(chan *chat, 1)
	app := program.InlineConfig{Host: host, Publication: limits, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
		c, chatErr := newChatWithSource(runtime, source)
		if chatErr != nil {
			return scene.Element{}, chatErr
		}
		started <- c
		return c.Element(), nil
	}}
	session := uitest.Start(t, app.Run)
	return host, uitest.Await(session, "chat construction", started)
}

func approve(t *testing.T, h *uitest.Host, c *chat, prompt string) {
	t.Helper()
	h.Type(prompt)
	h.Press(input.Enter)
	awaitState(t, c, func(s state) bool { return s.dialog })
	awaitText(t, h, "Approve prompt")
	h.Press(input.Enter)
}

func TestThePlaceholderIsUpBeforeAnybodyTypes(t *testing.T) {
	h, _ := startChat(t, func(context.Context, string, io.Writer) error { return nil })

	awaitText(t, h, "Ask something")
}

func TestApprovalOwnsTheTransitionIntoBackgroundWork(t *testing.T) {
	called := make(chan string, 1)
	h, c := startChat(t, func(_ context.Context, prompt string, dst io.Writer) error {
		called <- prompt
		_, err := io.WriteString(dst, "# Answer\n\napproved\n")
		return err
	})

	awaitText(t, h, "Ask something")

	h.Type("what is this")
	h.Press(input.Enter)
	awaitText(t, h, "Approve prompt", "Send this prompt?")
	if !stateOf(t, c).dialog {
		t.Fatal("the dialog is visible but its controller is not open")
	}
	select {
	case prompt := <-called:
		t.Fatalf("the source started before approval with %q", prompt)
	default:
	}

	h.Press(input.Enter)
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
	chunks := make(chan string)
	h, c := startChat(t, func(ctx context.Context, _ string, dst io.Writer) error {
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

	awaitText(t, h, "Ask something")
	approve(t, h, c, "show the lifecycle")
	awaitText(t, h, "you")

	for i := range 9 {
		chunks <- fmt.Sprintf("section %d\n\n", i)
		want := fmt.Sprintf("section %d", i)
		awaitText(t, h, want)
	}
	before := stateOf(t, c)
	if !before.open || written(before.tail) {
		t.Fatal("receiving Markdown was finalized before EOF")
	}
	close(chunks)
	got := awaitState(t, c, func(s state) bool { return !s.active && s.blocks == 0 && written(before.tail) })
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
	cause := errors.New("upstream broke")
	h, c := startChat(t, func(_ context.Context, _ string, dst io.Writer) error {
		_, _ = io.WriteString(dst, "accepted before failure\n\nopen tail")
		return cause
	})

	awaitText(t, h, "Ask something")
	approve(t, h, c, "fail deliberately")
	awaitText(t, h, "accepted before failure", "upstream broke")
	got := awaitState(t, c, func(s state) bool { return !s.active })
	if got.status != "failed: upstream broke" {
		t.Fatalf("status is %q", got.status)
	}
}

func TestCancellationSettlesSeparatelyFromFailure(t *testing.T) {
	entered := make(chan struct{})
	h, c := startChat(t, func(ctx context.Context, _ string, _ io.Writer) error {
		close(entered)
		<-ctx.Done()
		return context.Cause(ctx)
	})

	awaitText(t, h, "Ask something")
	approve(t, h, c, "wait forever")
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("the source did not start")
	}
	h.Send(input.Key{Code: input.Character, Rune: 'x', Mods: input.Ctrl})
	awaitText(t, h, "cancelled")
	got := awaitState(t, c, func(s state) bool { return !s.active })
	if got.status != "cancelled" {
		t.Fatalf("status is %q", got.status)
	}
}

// The status line derives each phase from the reply and its producer, so a
// spinner is drawn exactly while work is still happening.
func TestTheStatusLineFollowsTheReplyLifecycle(t *testing.T) {
	release := make(chan struct{})
	stop := sync.OnceFunc(func() { close(release) })
	t.Cleanup(stop)
	h, c := startChat(t, func(ctx context.Context, _ string, _ io.Writer) error {
		<-ctx.Done()
		<-release
		return context.Cause(ctx)
	})

	awaitText(t, h, "Ask something")
	if got := stateOf(t, c); got.status != "ready" {
		t.Fatalf("idle status is %q", got.status)
	}
	approve(t, h, c, "stop slowly")
	awaitState(t, c, func(s state) bool { return s.active && strings.HasSuffix(s.status, " receiving") })
	h.Send(input.Key{Code: input.Character, Rune: 'x', Mods: input.Ctrl})
	awaitState(t, c, func(s state) bool { return s.active && strings.HasSuffix(s.status, " cancelling") })
	stop()
	if got := awaitState(t, c, func(s state) bool { return !s.active }); got.status != "cancelled" {
		t.Fatalf("settled status is %q", got.status)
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
			h, c := startChat(t, func(context.Context, string, io.Writer) error { return tc.cause })

			approve(t, h, c, "fail")
			got := awaitState(t, c, func(s state) bool { return !s.active && !s.dialog })
			if !strings.HasPrefix(got.status, "failed:") || !strings.Contains(got.status, "source failed") {
				t.Fatalf("status hid the source failure: %q", got.status)
			}
		})
	}
}

func TestAnEmptyMessageDoesNotOpenApproval(t *testing.T) {
	called := make(chan string, 1)
	h, c := startChat(t, func(_ context.Context, prompt string, _ io.Writer) error {
		called <- prompt
		return nil
	})

	awaitText(t, h, "Ask something")
	h.Press(input.Enter)
	h.Type("x")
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
	started := make(chan io.Writer, 2)
	_, c := startChat(t, func(ctx context.Context, _ string, dst io.Writer) error {
		started <- dst
		<-ctx.Done()
		return context.Cause(ctx)
	})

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
		if c.document == nil || c.document.Snapshot().Final() || c.document.Snapshot().Text() != "" || !strings.Contains(statusLine(c), "receiving") {
			t.Errorf("old bytes or EOF changed next reply: %s", statusLine(c))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSemanticDismissDropsOnlyTheUnsubmittedPrompt(t *testing.T) {
	h, c := startChat(t, func(context.Context, string, io.Writer) error { return nil })

	h.Type("unsubmitted")
	h.Press(input.Enter)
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

func TestPublicationRefusalIsVisible(t *testing.T) {
	host, c := startChatWithLimits(t, func(_ context.Context, _ string, out io.Writer) error {
		_, err := io.WriteString(out, strings.Repeat("long answer\n\n", 50))
		return err
	}, publication.Limits{MaxItemBytes: 1024})
	approve(t, host, c, "go")
	awaitText(t, host, "long answer")
	got := awaitState(t, c, func(s state) bool { return !s.active })
	if got.blocks != 1 || !strings.Contains(got.status, grid.ErrCaptureLimit.Error()) {
		t.Fatalf("settled status %q with %d retained items", got.status, got.blocks)
	}
	if err := c.runtime.Dispatcher().Invoke(t.Context(), func() error {
		if !errors.Is(got.tail.Err(), grid.ErrCaptureLimit) {
			return errors.New("the retained answer lost its capture refusal")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
