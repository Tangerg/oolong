package main

import (
	"fmt"
	"slices"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type stepID string

const (
	stepUnderstand stepID = "understand"
	stepInspect    stepID = "inspect"
	stepReview     stepID = "review"
	stepVerify     stepID = "verify"
)

type stepState uint8

const (
	stepWaiting stepState = iota
	stepRunning
	stepDone
	stepSkipped
)

func (s stepState) valid() bool { return s <= stepSkipped }

type stepUpdate struct {
	Step  stepID
	State stepState
}

type workflowStep struct {
	id    stepID
	label string
	state stepState
}

// workflow is the run plan the backend advances. Its steps are fixed; a run only
// changes their states, so a stale update can never add or reorder a step.
type workflow struct {
	theme kit.Theme
	steps []workflowStep
}

func newWorkflow(theme kit.Theme) workflow {
	return workflow{theme: theme, steps: []workflowStep{
		{id: stepUnderstand, label: "understand request"},
		{id: stepInspect, label: "inspect ownership"},
		{id: stepReview, label: "review and apply"},
		{id: stepVerify, label: "verify invariants"},
	}}
}

func (w *workflow) Reset() {
	for i := range w.steps {
		w.steps[i].state = stepWaiting
	}
}

func (w *workflow) Apply(update stepUpdate) error {
	index := slices.IndexFunc(w.steps, func(step workflowStep) bool { return step.id == update.Step })
	if index < 0 || !update.State.valid() {
		return fmt.Errorf("invalid plan update for step %q with state %d", update.Step, update.State)
	}
	w.steps[index].state = update.State
	return nil
}

func (w *workflow) HeightForWidth(width int) int { return w.block().HeightForWidth(width) }

func (w *workflow) Draw(view grid.View) { w.block().Draw(view) }

// block lays the plan out from atoms: each step's state is pinned against the
// right edge and dropped before it can run into the step it describes.
func (w *workflow) block() kit.Framed {
	steps := make(kit.Stack, 0, len(w.steps))
	for _, step := range w.steps {
		mark, label, style := w.appearance(step.state)
		steps = append(steps, kit.Split{Start: text.Of(mark+" "+step.label, style), End: text.Of(label, style), Ellipsis: w.theme.Glyphs.Ellipsis})
	}
	return kit.Framed{Box: kit.Box{Theme: w.theme, Title: "run plan", Padding: boxPadding}, Body: steps}
}

func (w *workflow) appearance(state stepState) (mark, label string, style grid.Style) {
	switch state {
	case stepRunning:
		return w.theme.Glyphs.Marker, "running", w.theme.Accent
	case stepDone:
		return w.theme.Glyphs.Taken, "done", w.theme.Success
	case stepSkipped:
		return w.theme.Glyphs.Bullet, "skipped", w.theme.Muted
	default:
		return w.theme.Glyphs.Free, "waiting", w.theme.Subtle
	}
}
