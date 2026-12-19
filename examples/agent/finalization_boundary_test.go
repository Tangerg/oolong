package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/Tangerg/oolong/examples/internal/docprep"
	"github.com/Tangerg/oolong/examples/internal/outcome"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
)

func fillPreparationQueue(t *testing.T, dispatch program.Dispatcher, c *conversation) func() {
	t.Helper()
	entered, gate := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	t.Cleanup(release)
	signal := sync.OnceFunc(func() { close(entered) })
	render := func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
		signal()
		<-gate
		return preparedAnswer{}, nil
	}
	if err := dispatch.Invoke(t.Context(), func() error {
		for range 256 {
			doc, err := pendingDocument()
			if err != nil {
				return err
			}
			err = c.prepare.Prepare(doc, render, nil)
			if errors.Is(err, docprep.ErrCapacity) {
				return nil
			}
			if err != nil {
				return err
			}
		}
		return errors.New("pending preparation did not reach its admission bound")
	}); err != nil {
		t.Fatal(err)
	}
	<-entered
	return release
}

func TestFinalPreparationRefusalSettlesItsDocument(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newTestConversation(t, 8, false)
		release := fillPreparationQueue(t, fixture.runtime.Dispatcher(), fixture.conversation)
		var refused *content.StreamDocument
		sourceErr := errors.New("source disconnected")
		if err := fixture.runtime.Dispatcher().Invoke(t.Context(), func() error {
			c := fixture.conversation
			if _, err := c.beginMarkdown(); err != nil {
				return err
			}
			refused = c.document
			if err := refused.Append([]byte("rejected final answer")); err != nil {
				return err
			}
			if err := c.endMarkdown(sourceErr); !errors.Is(err, docprep.ErrCapacity) || !errors.Is(err, sourceErr) {
				t.Errorf("final admission = %v, want capacity refusal", err)
			}
			change := refused.Current()
			if c.document != nil || !refused.Snapshot().Final() || change.State != content.Failed || change.PreparedRevision != change.Revision || !errors.Is(change.SourceError, sourceErr) || !errors.Is(change.PrepareError, docprep.ErrCapacity) {
				t.Errorf("refused EOF has no settled owner: %+v; receiving=%t", change, c.document != nil)
			}
			c.prepare.Clear()
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		release()
		synctest.Wait()
		if err := fixture.runtime.Dispatcher().Invoke(t.Context(), func() error {
			if change := refused.Current(); change.State != content.Failed || !errors.Is(change.SourceError, sourceErr) || !errors.Is(change.PrepareError, docprep.ErrCapacity) {
				t.Errorf("later worker completion changed refused EOF: %+v", change)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestRefusedRunReportsEachFailureOnce(t *testing.T) {
	sourceErr := errors.New("source disconnected")
	for _, tc := range []struct {
		name  string
		batch program.ByteBatch
		want  error
	}{
		{"preview", program.ByteBatch{Data: []byte("busy")}, docprep.ErrCapacity},
		{"final", program.ByteBatch{Data: []byte("last bytes"), Final: true, Err: sourceErr}, errors.Join(sourceErr, docprep.ErrCapacity)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				started := make(chan *agentBridge, 1)
				host, _ := runAgent(t, captureRuns{started}, 90, 24)
				host.Type("run with busy renderer")
				host.Press(input.Enter)
				bridge := <-started
				release := fillPreparationQueue(t, bridge.dispatch, bridge.owner.conversation)
				if err := bridge.dispatch.Invoke(t.Context(), func() error {
					bridge.owner.accept(bridge.run, tc.batch)
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				release()
				synctest.Wait()
				if err := bridge.dispatch.Invoke(t.Context(), func() error {
					if got, want := bridge.owner.outcome, outcome.Of(tc.want); got != want {
						t.Errorf("settled = %+v want %+v", got, want)
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			})
		})
	}
}

type finalizingBackend struct {
	started chan<- *agentBridge
	finish  <-chan struct{}
}

func (b finalizingBackend) Run(ctx context.Context, _ runRequest, output agentOutput) error {
	b.started <- output.(*agentBridge)
	select {
	case <-b.finish:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func TestCancelSourceDoesNotMisreportFinalPreparation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started, sourceDone := make(chan *agentBridge, 1), make(chan struct{})
		host, _ := runAgent(t, finalizingBackend{started: started, finish: sourceDone}, 90, 24)
		entered, gate := make(chan struct{}), make(chan struct{})
		release := sync.OnceFunc(func() { close(gate) })
		defer release()
		host.Type("finish the source")
		host.Press(input.Enter)
		bridge := <-started
		if err := bridge.dispatch.Invoke(t.Context(), func() error {
			c := bridge.owner.conversation
			c.render = func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
				close(entered)
				<-gate
				return preparedAnswer{}, nil
			}
			// Keep the renderer cold until the real source EOF admits its final revision.
			if _, err := c.beginMarkdown(); err != nil {
				return err
			}
			return c.document.Append([]byte("final answer"))
		}); err != nil {
			t.Fatal(err)
		}
		close(sourceDone)
		<-entered
		synctest.Wait()
		if err := bridge.dispatch.Invoke(t.Context(), func() error {
			a := bridge.owner
			if a.run != bridge.run || a.run.phase != runFinishing || a.run.task.Snapshot().State != program.TaskSucceeded || a.run.status.Label != "preparing final answer" {
				t.Errorf("source EOF did not enter final preparation: run=%+v", a.run)
			}
			before := a.run.status.Label
			a.stopSource()
			if a.run != bridge.run || a.run.status.Label != before || a.outcome != (outcome.Outcome{}) {
				t.Errorf("cancel-source changed finished source: run=%+v outcome=%+v", a.run, a.outcome)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		release()
		synctest.Wait()
		if err := bridge.dispatch.Invoke(t.Context(), func() error {
			a := bridge.owner
			if a.run != nil || a.outcome.Kind != outcome.Completed {
				t.Errorf("prepared final answer did not complete: run=%+v outcome=%+v", a.run, a.outcome)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

// pendingDocument has source awaiting preparation; an empty open document has
// nothing to prepare and would not occupy the queue.
func pendingDocument() (*content.StreamDocument, error) {
	document, err := content.NewStreamDocument(content.StreamConfig{})
	if err != nil {
		return nil, err
	}
	return document, document.Append([]byte("pending"))
}

func TestClosedScopeRejectsLateSourceAndReportsTheFailureOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := make(chan *agentBridge, 1)
		host, _ := runAgent(t, captureRuns{started}, 90, 24)
		host.Type("finish")
		host.Press(input.Enter)
		bridge := <-started
		cause := errors.New("source disconnected")
		if err := bridge.dispatch.Invoke(t.Context(), func() error {
			a := bridge.owner
			a.scope.Close()
			if err := a.conversation.AppendMarkdown(program.ByteBatch{Data: []byte("late")}); !errors.Is(err, program.ErrScopeClosed) || a.conversation.document != nil {
				t.Errorf("source after close: err %v, document %v", err, a.conversation.document)
			}
			a.finishRun(cause)
			if got, want := a.outcome, outcome.Of(errors.Join(cause, program.ErrScopeClosed)); got != want {
				t.Errorf("closed result = %+v want %+v", got, want)
			}
			a.startRun("after close")
			if a.run != nil || a.outcome != outcome.Of(program.ErrScopeClosed) {
				t.Errorf("refused prompt started a run or inherited the last failure: %+v", a.outcome)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}
