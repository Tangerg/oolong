package main

import (
	"context"
	"io"

	"github.com/Tangerg/oolong/ui/core/diff"
)

type planningMode string

const (
	planningFast     planningMode = "fast"
	planningCareful  planningMode = "careful"
	planningArgument              = "<" + string(planningFast) + "|" + string(planningCareful) + ">"
)

func parsePlanningMode(value string) (planningMode, bool) {
	switch mode := planningMode(value); mode {
	case planningFast, planningCareful:
		return mode, true
	default:
		return "", false
	}
}

type runRequest struct {
	prompt       string
	planningMode planningMode
}

type changeProposal struct {
	Path          string
	Summary       string
	Before, After []string
}

func (c changeProposal) title() string { return c.Path + " — " + c.Summary }

func (c changeProposal) hunks() []diff.Hunk {
	return diff.Between(c.Before, c.After).Hunks(diffContextLines)
}

type toolResult struct {
	Name, Summary string
	Change        changeProposal
}

// agentBackend runs one request. It returns a bare context.Canceled if it was canceled. Any
// other error is shown to the user.
type agentBackend interface {
	Run(ctx context.Context, request runRequest, output agentOutput) error
}

// agentOutput receives what a run produces. Text is written, and everything else has a
// method of its own.
type agentOutput interface {
	io.Writer
	Step(ctx context.Context, update stepUpdate) error
	Review(ctx context.Context, proposal changeProposal) (bool, error)
	Tool(ctx context.Context, result toolResult) error
}
