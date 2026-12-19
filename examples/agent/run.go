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

// runPhase orders one backend run. Only a streaming run accepts backend output; a
// finishing run has closed its source and waits for final preparation to settle.
type runPhase uint8

const (
	runStreaming runPhase = iota
	runFinishing
)

// agentRun owns every fact that exists only while one backend run is current. Its
// identity also tells late callbacks from an earlier run apart from this one.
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
	run := &agentRun{started: time.Now(), status: kit.Status{Theme: a.theme, Glyphs: a.glyphs}}
	a.run = run
	a.outcome = outcome.Outcome{}
	a.composer.Controller().Clear()
	a.completion.Dismiss()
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

// accept ignores batches from any run but the streaming one: closing an ingress
// does not withdraw a delivery already queued on the owner.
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
		if result.Kind == outcome.Completed {
			_ = a.runtime.Session().Notify("mock agent completed")
		}
	})
}

func (a *agent) stopSource() {
	run := a.run
	if !a.streaming(run) || !run.task.Cancel() {
		return
	}
	a.inform("cancelling")
	a.withdrawReview(context.Canceled)
}

// Host progress mirrors the run. If a temporary result cannot be cleared
// on a timer, clear it now without changing the result it describes.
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
	if err := session.SetProgress(a.outcome.Progress()); err != nil {
		// The host may still be showing the last accepted running value.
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
