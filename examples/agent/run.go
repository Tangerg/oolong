package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/Tangerg/oolong/examples/internal/outcome"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/kit"
)

const elapsedFormat = "%4.1fs"

// runPhase tells whether a run still accepts output. A finishing run waits until the answer
// is rendered.
type runPhase uint8

const (
	runStreaming runPhase = iota
	runFinishing
)

// agentRun is the state of one run. Its address tells the late callbacks of an earlier run
// apart.
type agentRun struct {
	phase   runPhase
	task    *program.Task
	clock   *program.Timer
	started time.Time
	status  kit.Status
}

func (r *agentRun) tick() {
	r.status.Tick()
	r.status.Elapsed = fmt.Sprintf(elapsedFormat, time.Since(r.started).Seconds())
}

func (a *agent) streaming(run *agentRun) bool {
	return run != nil && a.run == run && run.phase == runStreaming
}

func (a *agent) startRun(prompt string) {
	if err := a.conversation.User(prompt); err != nil {
		a.outcome = outcome.Of(err)
		a.updateProgress()
		return
	}
	run := &agentRun{started: time.Now(), status: kit.Status{Theme: a.theme}}
	a.run = run
	a.outcome = outcome.Outcome{}
	a.composer.Controller().Clear()
	a.workflow.Reset()
	request := runRequest{prompt: prompt, planningMode: a.planningMode}
	a.inform("planning with " + string(request.planningMode))
	a.updateProgress()

	var err error
	if run.clock, err = a.scope.Every(statusTickInterval, run.tick); err != nil {
		a.finishRun(err)
		return
	}
	dispatch := a.runtime.Dispatcher()
	backend := a.backend
	run.task, err = a.scope.StartStream(program.StreamWork{
		Limit: ingressSize,
		Produce: func(ctx context.Context, dst io.Writer) error {
			return backend.Run(ctx, request, &agentBridge{Writer: dst, dispatch: dispatch, owner: a, run: run})
		},
		Consume: func(batch program.ByteBatch) { a.accept(run, batch) },
	})
	if err != nil {
		a.finishRun(err)
	}
}

// accept ignores the batches of a finished run, which can still arrive after it was
// canceled.
func (a *agent) accept(run *agentRun, batch program.ByteBatch) {
	if !a.streaming(run) {
		return
	}
	if len(batch.Data) > 0 {
		if err := a.conversation.AppendMarkdown(batch); err != nil {
			a.finishRun(errors.Join(batch.Err, err))
			return
		}
	}
	if batch.Final {
		a.finishRun(batch.Err)
	}
}

func (a *agent) finishRun(err error) {
	run := a.run
	if !a.streaming(run) {
		return
	}
	run.phase = runFinishing
	a.withdrawReview(context.Canceled)
	run.task.Cancel()
	a.inform("preparing final answer")
	a.conversation.SettleRun(err, func(result outcome.Outcome) {
		if a.run != run {
			return
		}
		run.clock.Stop()
		a.run = nil
		a.outcome = result
		a.updateProgress()
		if a.status().Kind == outcome.Completed {
			_ = a.runtime.Session().Notify("mock agent completed") // The page tells it anyway.
		}
	})
}

func (a *agent) stopSource() {
	run := a.run
	if !a.streaming(run) || !run.task.Cancel() {
		return
	}
	a.inform("canceling")
	a.withdrawReview(context.Canceled)
}

// updateProgress shows the run in the progress indicator of the terminal, and its result
// for a short time. A terminal without an indicator refuses, and the page is enough then.
func (a *agent) updateProgress() {
	a.progressReset.Stop()
	a.progressReset = nil
	session := a.runtime.Session()
	if a.run != nil {
		_ = session.SetProgress(term.Progress{State: term.ProgressIndeterminate})
		return
	}
	clearProgress := func() {
		a.progressReset = nil
		_ = session.SetProgress(term.Progress{})
	}
	if err := session.SetProgress(a.status().Progress()); err != nil {
		// The terminal may still show the running state.
		clearProgress()
		return
	}
	timer, err := a.scope.After(settledProgressDuration, clearProgress)
	if err != nil {
		clearProgress()
		return
	}
	a.progressReset = timer
}
