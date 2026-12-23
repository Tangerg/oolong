package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/Tangerg/oolong/examples/internal/outcome"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
	"github.com/Tangerg/oolong/ui/uitest"
)

type conversationTest struct {
	conversation *conversation
	runtime      *program.Runtime
	host         *uitest.Host
}

func newTestConversation(t *testing.T, height int, publish bool) *conversationTest {
	t.Helper()
	host := uitest.New(t, uitest.Config{Width: 40, Height: height})
	started := make(chan *conversationTest, 1)
	app := program.InlineConfig{Host: host, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
		scope, err := runtime.NewScope(program.ScopeConfig{})
		if err != nil {
			return scene.Element{}, err
		}
		var publisher base.TranscriptPublisher
		if publish {
			publisher = runtime.Publisher()
		}
		c, err := newConversation(conversationConfig{Runtime: runtime.Runtime, Scope: scope, Theme: kit.Dark(kit.Unicode()), Publisher: publisher})
		if err != nil {
			return scene.Element{}, err
		}
		root := scene.NewGroup(scene.GroupConfig{Overlay: true, Element: scene.ElementConfig{Detached: func() { scope.Close(); c.Close() }}, Items: []scene.Item{{Element: c.Element()}}})
		started <- &conversationTest{conversation: c, runtime: runtime.Runtime, host: host}
		return root.Element(), nil
	}}
	session := uitest.Start(t, app.Run)
	return uitest.Await(session, "conversation construction", started)
}

// apply runs fn and draws what it led to. It belongs in a synctest bubble, which knows
// when a preview has landed.
func (c *conversationTest) apply(t *testing.T, fn func(*conversation) error) {
	t.Helper()
	if err := c.runtime.Dispatcher().Invoke(t.Context(), func() error { return fn(c.conversation) }); err != nil {
		t.Fatal(err)
	}
	synctest.Wait()
	if err := c.runtime.Dispatcher().Invoke(t.Context(), func() error { return c.conversation.resultErr }); err != nil {
		t.Fatal(err)
	}
	if _, err := c.host.Repaint(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestAnAnswerThatEndsWithNothingLeftStillEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newTestConversation(t, 10, true)
		var first *base.TranscriptItem
		c.apply(t, func(c *conversation) error {
			var err error
			first, err = c.beginMarkdown()
			if err != nil {
				return err
			}
			if err := c.AppendMarkdown(program.ByteBatch{Data: []byte("<")}); err != nil {
				return err
			}
			if err := c.AppendMarkdown(program.ByteBatch{Data: []byte("!-- hidden -->")}); err != nil {
				return err
			}
			return c.FinishMarkdown()
		})
		c.apply(t, func(_ *conversation) error {
			if first.State() == base.ContentLive {
				t.Error("the answer remained live after EOF preparation")
			}
			return nil
		})
		for range retainedCompletedItems + 1 {
			c.apply(t, func(c *conversation) error {
				if err := c.AppendMarkdown(program.ByteBatch{Data: []byte("a line\n\n")}); err != nil {
					return err
				}
				return c.FinishMarkdown()
			})
		}
		c.apply(t, func(c *conversation) error {
			if c.transcript.Len() != retainedCompletedItems || first.State() != base.ContentRetired || !published(first) {
				t.Error("settled content did not transfer to the publisher")
			}
			return nil
		})
	})
}

func TestMoreOfTheSameAnswerDoesNotTakeTheReaderBackToIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newTestConversation(t, 6, false)
		c.apply(t, func(c *conversation) error {
			if err := c.User(strings.Repeat("a long prompt that fills the window\n", 20)); err != nil {
				return err
			}
			return c.AppendMarkdown(program.ByteBatch{Data: []byte("first\n\n<!-- separator -->\n\n")})
		})
		c.apply(t, func(c *conversation) error {
			c.transcript.Scroll().ToTop()
			if c.transcript.Scroll().FollowingEnd() {
				t.Error("the reader is at the end after scrolling to the top")
			}
			return c.AppendMarkdown(program.ByteBatch{Data: []byte("second\n\nthird\n")})
		})
		c.apply(t, func(c *conversation) error {
			if c.transcript.Scroll().FollowingEnd() {
				t.Error("more of the same answer took the reader back to the end of it")
			}
			return nil
		})
	})
}

func TestTextThatTurnedOutToBeACommentStopsBeingOnTheScreen(t *testing.T) {
	for _, settle := range []string{"open", "flushed"} {
		t.Run(settle, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := newTestConversation(t, 8, false)
				c.apply(t, func(c *conversation) error {
					return c.AppendMarkdown(program.ByteBatch{Data: []byte("<")})
				})
				c.host.Shows(t, "<")
				c.apply(t, func(c *conversation) error {
					if err := c.AppendMarkdown(program.ByteBatch{Data: []byte("!-- hidden -->")}); err != nil {
						return err
					}
					if settle == "flushed" {
						return c.FinishMarkdown()
					}
					return nil
				})
				c.host.Hides(t, "<")
			})
		})
	}
}

func TestLastBatchPreparesTheCompletedSourceOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newTestConversation(t, 8, false)
		calls := 0
		fixture.apply(t, func(c *conversation) error {
			c.render = func(_ context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
				calls++
				if source != "complete answer" {
					t.Errorf("rendered %q", source)
				}
				return preparedAnswer{}, nil
			}
			if err := c.AppendMarkdown(program.ByteBatch{Data: []byte("complete answer"), Final: true}); err != nil {
				return err
			}
			return c.FinishMarkdown()
		})
		if calls != 1 {
			t.Fatalf("prepared the last batch %d times", calls)
		}
	})
}

func TestFinalRendererFailureCannotAnnounceRunSuccess(t *testing.T) {
	started := make(chan *agentBridge, 1)
	host, _ := runAgent(t, captureRuns{started}, 90, 24)
	host.Type("verify final document")
	host.Press(input.Enter)
	bridge := <-started
	failure := errors.New("final projection failed")
	settled := make(chan struct{})
	if err := bridge.dispatch.Invoke(t.Context(), func() error {
		a := bridge.owner
		a.conversation.render = func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
			return nil, failure
		}
		if err := a.conversation.AppendMarkdown(program.ByteBatch{Data: []byte("retained source")}); err != nil {
			return err
		}
		a.finishRun(nil)
		a.conversation.Settled(func(error) {
			label := a.status().Label(a.theme)
			if a.run != nil || a.outcome.Kind != outcome.Failed || !strings.Contains(label.Text, failure.Error()) {
				t.Errorf("failed final renderer produced outcome %+v with run %+v", a.outcome, a.run)
			}
			close(settled)
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-settled:
	case <-t.Context().Done():
		t.Fatal(t.Context().Err())
	}
}

func TestSourceErrorDoesNotPoisonTheNextRun(t *testing.T) {
	started := make(chan *agentBridge, 2)
	host, _ := runAgent(t, captureRuns{started}, 90, 24)
	host.Type("first")
	host.Press(input.Enter)
	first := <-started
	settled := make(chan struct{})
	if err := first.dispatch.Invoke(t.Context(), func() error {
		a := first.owner
		a.accept(a.run, program.ByteBatch{Data: make([]byte, maxMarkdownSourceBytes+1)})
		a.conversation.Settled(func(error) {
			if a.run != nil || a.outcome.Kind != outcome.Failed {
				t.Errorf("oversized first run: outcome=%+v run=%+v", a.outcome, a.run)
			}
			a.startRun("independent next run")
			if a.run == nil || a.outcome != (outcome.Outcome{}) {
				t.Errorf("previous failure leaked to next run: outcome=%+v", a.outcome)
			}
			close(settled)
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-settled:
	case <-t.Context().Done():
		t.Fatal(t.Context().Err())
	}
}

func published(item *base.TranscriptItem) bool {
	_, ok := item.Receipt()
	return ok
}
