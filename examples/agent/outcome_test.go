package main

import (
	"errors"
	"testing"

	"github.com/Tangerg/oolong/examples/internal/outcome"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestIdleCommandFeedbackHasItsOwnOutcome(t *testing.T) {
	a := &agent{theme: kit.Dark(), outcome: outcome.Of(errors.New("old failure"))}
	a.inform("failed is a word in this notice")
	if a.outcome != (outcome.Outcome{Detail: "failed is a word in this notice"}) {
		t.Fatalf("idle feedback = %+v", a.outcome)
	}
}
