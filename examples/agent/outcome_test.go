package main

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/examples/internal/outcome"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/kit"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestIdleCommandFeedbackHasItsOwnOutcome(t *testing.T) {
	a := &agent{theme: kit.Dark(kit.Unicode()), outcome: outcome.Of(errors.New("old failure"))}
	a.inform("failed is a word in this notice")
	if a.outcome != (outcome.Outcome{Detail: "failed is a word in this notice"}) {
		t.Fatalf("idle feedback = %+v", a.outcome)
	}
}

type progressHost struct {
	*uitest.Host
	rejectFinal bool
	current     term.Progress
}

func (h *progressHost) SetProgress(p term.Progress) error {
	if h.rejectFinal && p.State == term.ProgressNormal {
		return errors.New("host declined completed progress")
	}
	h.current = p
	return p.State.Validate()
}

func TestNativeProgressCannotRewriteOrOutliveTheRun(t *testing.T) {
	for _, tc := range []struct {
		name        string
		resources   int
		rejectFinal bool
		want        error
	}{
		{name: "timer unavailable", resources: 1, want: program.ErrCapacity},
		{name: "host declines result", rejectFinal: true},
		{name: "briefly show result"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				host := &progressHost{Host: uitest.New(t, uitest.Config{Width: 90, Height: 24}), rejectFinal: tc.rejectFinal}
				built := make(chan *agent, 1)
				app := program.InlineConfig{Host: host, Resources: tc.resources, Build: func(rt *program.InlineRuntime) (scene.Element, error) {
					a, err := newAgent(rt, failedBackend{})
					if err != nil {
						return scene.Element{}, err
					}
					built <- a
					return a.Element(), nil
				}}
				session := uitest.Start(t, app.Run)
				a := uitest.Await(session, "agent construction", built)
				host.Type("show native progress")
				host.Press(input.Enter)
				check := func(progress term.Progress) {
					t.Helper()
					synctest.Wait()
					if err := a.runtime.Dispatcher().Invoke(t.Context(), func() error {
						if got, want := a.outcome, outcome.Of(tc.want); got != want {
							t.Errorf("settled = %+v want %+v", got, want)
						}
						if host.current != progress {
							t.Errorf("progress = %+v want %+v", host.current, progress)
						}
						return nil
					}); err != nil {
						t.Fatal(err)
					}
				}
				if !tc.rejectFinal && tc.want == nil {
					check(outcome.Of(nil).Progress())
					time.Sleep(settledProgressDuration)
				}
				check(term.Progress{})
			})
		})
	}
}
