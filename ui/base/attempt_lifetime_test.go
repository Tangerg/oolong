package base_test

import (
	"errors"
	"runtime"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestSubmissionReceiptsCannotSettleADifferentForm(t *testing.T) {
	start := func(base.SubmissionID) (scene.ActionState, error) { return scene.Started, nil }
	a, b := base.NewForm(base.FormConfig{Submit: start}), base.NewForm(base.FormConfig{Submit: start})
	x, err := a.Submit()
	testcheck.NoError(t, err)
	y, err := b.Submit()
	testcheck.NoError(t, err)
	if x.Value == y.Value || b.Settle(x.Value, base.SubmissionOutcome{}) || a.Settle(y.Value, base.SubmissionOutcome{}) {
		t.Fatal("foreign receipt authorized settlement")
	}
	if !a.Settle(x.Value, base.SubmissionOutcome{}) || !b.Settle(y.Value, base.SubmissionOutcome{}) {
		t.Fatal("current receipts refused")
	}
}

func TestOnlyAcceptedWorkCanBeSettledAsynchronously(t *testing.T) {
	var form *base.Form
	form = base.NewForm(base.FormConfig{Submit: func(id base.SubmissionID) (scene.ActionState, error) {
		if form.Settle(id, base.SubmissionOutcome{Err: errors.New("foreign completion")}) {
			t.Error("a callback still deciding whether to start was already settleable")
		}
		return scene.Started, nil
	}})
	result, err := form.Submit()
	if err != nil || result.State != scene.Started || form.Submission().State != base.SubmissionPending {
		t.Fatal(result, err, form.Submission())
	}
}

func TestInterruptedSubmitDoesNotLeaveImaginaryPendingWork(t *testing.T) {
	for _, phase := range []string{"panic", "exit"} {
		t.Run(phase, func(t *testing.T) {
			var id base.SubmissionID
			form := base.NewForm(base.FormConfig{Submit: func(v base.SubmissionID) (scene.ActionState, error) {
				id = v
				if phase == "exit" {
					runtime.Goexit()
				}
				panic("start")
			}})
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer func() {
					p := recover()
					if phase == "panic" && p != "start" || phase == "exit" && p != nil {
						t.Errorf("panic %v", p)
					}
				}()
				_, _ = form.Submit()
			}()
			<-done
			if got := form.Submission(); got.State != base.SubmissionFailed || got.Err == nil || got.ID != id || form.Settle(id, base.SubmissionOutcome{}) {
				t.Fatalf("interrupted dispatch %+v", got)
			}
		})
	}
}

func TestFormShowsCurrentFieldProblemsAfterAnUnrelatedDraftChanges(t *testing.T) {
	first, second := errors.New("first"), errors.New("second")
	a, answer := lineField("", "", required(first))
	b, next := lineField("", "", required(second))
	c, other := lineField("", "", nil)
	form := base.NewForm(base.FormConfig{Fields: []*base.Field{a, b, c}})
	if _, err := form.Submit(); !errors.Is(err, first) {
		t.Fatal(err)
	}
	other.SetText("unrelated")
	if err := form.Error(); !errors.Is(err, first) {
		t.Fatalf("unrelated edit cleared a current error: %v", err)
	}
	answer.SetText("valid")
	if err := form.Error(); !errors.Is(err, second) {
		t.Fatalf("next current field problem: %v", err)
	}
	next.SetText("valid")
	if err := form.Error(); err != nil {
		t.Fatalf("the form still displays the rejected old answers: %v", err)
	}
}
