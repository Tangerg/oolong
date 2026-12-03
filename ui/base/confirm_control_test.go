package base_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

type confirmDomain struct {
	snapshot     base.ConfirmSnapshot
	notify       func()
	pending      *base.ConfirmRequest
	asynchronous bool
	reject       bool
	problem      error
	requests     int
	closed       int
}

func (d *confirmDomain) Snapshot() base.ConfirmSnapshot { return d.snapshot }
func (d *confirmDomain) Change(_ context.Context, request base.ConfirmRequest) (scene.ActionResult[base.ConfirmSnapshot], error) {
	d.requests++
	if request.ExpectedRevision != d.snapshot.Revision {
		return scene.ActionResult[base.ConfirmSnapshot]{}, base.ErrConfirmStale
	}
	if request.Value == d.snapshot.Value && d.pending == nil {
		return scene.ActionResult[base.ConfirmSnapshot]{State: scene.Unchanged, Value: d.snapshot}, nil
	}
	if d.reject {
		return scene.ActionResult[base.ConfirmSnapshot]{}, d.problem
	}
	if d.asynchronous {
		d.pending = &request
		return scene.ActionResult[base.ConfirmSnapshot]{State: scene.Started, Value: d.snapshot}, d.problem
	}
	d.publish(request.Value)
	return scene.ActionResult[base.ConfirmSnapshot]{State: scene.Applied, Value: d.snapshot}, d.problem
}

func (d *confirmDomain) Subscribe(notify func()) func() {
	d.notify = notify
	return func() { d.closed++; d.notify = nil }
}

func (d *confirmDomain) publish(value bool) {
	d.pending = nil
	d.snapshot = base.ConfirmSnapshot{Value: value, Revision: d.snapshot.Revision + 1}
	if d.notify != nil {
		d.notify()
	}
}

func TestConfirmControlPublishesVersionsWithoutALocalMirror(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	domain := &confirmDomain{snapshot: base.ConfirmSnapshot{Revision: 10}}
	field := base.NewConfirm(base.ConfirmConfig{Label: "Live", Control: domain})
	defer field.Close()
	root := scenes.Mount(field)
	root.Draw(grid.NewSurface(12, 2).View())
	wake := root.Changes()
	domain.publish(true)
	select {
	case <-wake:
	default:
		t.Fatal("domain notification did not invalidate scene")
	}
	if !field.Answer() || field.Revision() != 11 {
		t.Fatal("field did not read the domain's atomic snapshot")
	}
	observation, err := root.Observe(scene.Query{})
	if err != nil || len(observation.Nodes) != 1 || observation.Nodes[0].Value != "true" {
		t.Fatalf("semantic snapshot=%v err=%v", observation, err)
	}
	result, err := field.Request(context.Background(), base.ConfirmRequest{ExpectedRevision: 10, Value: false})
	if !errors.Is(err, base.ErrConfirmStale) || result.State != scene.Unchanged || domain.requests != 1 || !field.Answer() {
		t.Fatal("the owner did not reject the stale request with its value intact")
	}
	root.Handle(input.Key{Rune: ' '})
	if field.Answer() || domain.snapshot.Value || domain.requests != 2 {
		t.Fatal("keyboard wrote a local mirror instead of the domain")
	}
	invoked, err := root.Invoke(context.Background(), field.Element().Target(), scene.ActionSetValue, true)
	if err != nil || invoked.State != scene.Applied || !field.Answer() || domain.requests != 3 {
		t.Fatalf("AX request=%v err=%v", invoked, err)
	}
}

func TestConfirmControlStartedWaitsForDomainPublication(t *testing.T) {
	domain := &confirmDomain{snapshot: base.ConfirmSnapshot{Revision: 1}, asynchronous: true}
	field := base.NewConfirm(base.ConfirmConfig{Control: domain})
	result, err := field.Request(context.Background(), base.ConfirmRequest{ExpectedRevision: 1, Value: true})
	if err != nil || result.State != scene.Started || field.Answer() || domain.pending == nil {
		t.Fatalf("pending result=%v err=%v", result, err)
	}
	domain.publish(domain.pending.Value)
	if !field.Answer() || field.Revision() != 2 {
		t.Fatal("completed domain version was not visible")
	}
	field.Close()
	field.Close()
	if domain.closed != 1 {
		t.Fatal("subscription cancellation was not idempotent")
	}
	_, err = field.Request(context.Background(), base.ConfirmRequest{ExpectedRevision: 2, Value: false})
	if !errors.Is(err, scene.ErrClosed) {
		t.Fatalf("closed controller accepted request: %v", err)
	}
}

func TestConfirmCanWithdrawAnUnpublishedAnswer(t *testing.T) {
	domain := &confirmDomain{asynchronous: true}
	field := base.NewConfirm(base.ConfirmConfig{Control: domain})
	t.Cleanup(field.Close)
	root, err := scene.NewRoot(scene.RootConfig{Element: field.Element()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(root.Close)
	for _, value := range []bool{true, false} {
		result, err := root.Invoke(t.Context(), field.Element().Target(), scene.ActionSetValue, value)
		if err != nil || result.State != scene.Started || domain.pending == nil || domain.pending.Value != value {
			t.Fatalf("set %v with an unpublished answer: result=%v, err=%v, pending=%v", value, result, err, domain.pending)
		}
	}
	domain.publish(domain.pending.Value)
	if field.Answer() {
		t.Fatal("the superseded answer became visible")
	}
}

func TestConfirmControlRejectsPaintRequestsBeforeCallingDomain(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	domain := &confirmDomain{snapshot: base.ConfirmSnapshot{Revision: 1}}
	field := base.NewConfirm(base.ConfirmConfig{Control: domain})
	defer field.Close()
	element := field.Element()
	element.SetPaint(func(scene.Frame) { field.Say(true) })
	root := scenes.Mount(field)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("paint changed controlled answer")
			}
		}()
		root.Draw(grid.NewSurface(8, 1).View())
	}()
	if domain.requests != 0 || domain.snapshot.Value {
		t.Fatal("phase rejection came after a domain mutation")
	}
}
