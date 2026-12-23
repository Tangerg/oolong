package base_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

type invalidConfirmControl struct{ failure error }

func (*invalidConfirmControl) Snapshot() base.ConfirmSnapshot { return base.ConfirmSnapshot{} }
func (*invalidConfirmControl) Subscribe(func()) func()        { return func() {} }
func (c *invalidConfirmControl) Change(context.Context, base.ConfirmRequest) (scene.ActionResult[base.ConfirmSnapshot], error) {
	return scene.ActionResult[base.ConfirmSnapshot]{State: scene.Started + 1}, c.failure
}

func TestConfirmRejectsUnknownOutcomesAcrossRequestPaths(t *testing.T) {
	problem := errors.New("confirmation owner failed")
	field := base.NewConfirm(base.ConfirmConfig{Control: &invalidConfirmControl{failure: problem}})
	t.Cleanup(field.Close)
	root := semanticOwner(t, field.Element())
	result, err := field.Request(t.Context(), base.ConfirmRequest{Value: true})
	assertRejectedOutcome(t, result.State, err, problem)
	if !root.Handle(input.Key{Rune: ' '}) {
		t.Fatal("confirmation input was not handled")
	}
	assertRejectedOutcome(t, scene.Unchanged, field.ChangeError(), problem)
	invoked, err := root.Invoke(t.Context(), field.Element().Target(), scene.ActionSetValue, true)
	assertRejectedOutcome(t, invoked.State, err, problem)
	if field.Answer() {
		t.Fatal("controller invented an accepted answer")
	}
}

func TestAListRejectsUnknownOutcomesAcrossRequestPaths(t *testing.T) {
	problem := errors.New("item owner failed")
	list := base.NewList(base.ListConfig[string]{
		Items: []string{"volume"},
		Act: func(context.Context, string, keymap.Action) (scene.ActionState, error) {
			return scene.Started + 1, problem
		},
	})
	state, err := list.Request(t.Context(), 0, base.Activate)
	assertRejectedOutcome(t, state, err, problem)
	if !list.Do(base.Activate) {
		t.Fatal("a failed action was handed on as if nobody had taken it")
	}
	assertRejectedOutcome(t, scene.Unchanged, list.Error(), problem)
	root := semanticOwner(t, list.Element())
	address := base.CollectionIndex{ContentRevision: semanticRevision(t, root, list.Element())}
	invoked, err := root.Invoke(t.Context(), list.Element().Target(), scene.ActionActivate, address)
	assertRejectedOutcome(t, invoked.State, err, problem)
}

func TestFormUsesTheSceneOutcomeAdmissionRule(t *testing.T) {
	problem := errors.New("submission owner failed")
	form := base.NewForm(base.FormConfig{Submit: func(base.SubmissionID) (scene.ActionState, error) {
		return scene.Started + 1, problem
	}})
	result, err := form.Submit()
	assertRejectedOutcome(t, result.State, err, problem)
	assertRejectedOutcome(t, scene.Unchanged, form.Error(), problem)
	if form.Submission().State != base.SubmissionFailed {
		t.Fatalf("invalid callback left submission in state %v", form.Submission().State)
	}
}

func assertRejectedOutcome(t *testing.T, state scene.ActionState, err, problem error) {
	t.Helper()
	if state != scene.Unchanged || !errors.Is(err, scene.ErrInvalid) || !errors.Is(err, problem) {
		t.Fatalf("invalid owner outcome escaped its boundary: state=%d, error=%v", state, err)
	}
}
