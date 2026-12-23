package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/Tangerg/oolong/examples/internal/outcome"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
)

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

func TestARunThatCannotBeRenderedReportsEachFailureOnce(t *testing.T) {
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
			a.accept(a.run, program.ByteBatch{Data: []byte("late"), Final: true, Err: cause})
			if got, want := a.outcome, outcome.Of(errors.Join(cause, program.ErrScopeClosed)); a.run != nil || got != want {
				t.Errorf("closed result = %+v want %+v, run = %+v", got, want, a.run)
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
