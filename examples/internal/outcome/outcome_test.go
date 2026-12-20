package outcome_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/examples/internal/outcome"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestOutcomeOwnsStatusAndNativeProgress(t *testing.T) {
	theme := kit.Dark()
	for _, test := range []struct {
		name     string
		cause    error
		text     string
		style    grid.Style
		progress term.ProgressState
	}{
		{name: "complete", text: "complete", style: theme.Success, progress: term.ProgressNormal},
		{name: "cancelled", cause: context.Canceled, text: "cancelled", style: theme.Warning, progress: term.ProgressWarning},
		{name: "failed", cause: errors.New("cancelled by upstream failure"), text: "failed: cancelled by upstream failure", style: theme.Danger, progress: term.ProgressError},
		{name: "wrapped cancellation", cause: fmt.Errorf("backend: %w", context.Canceled), text: "failed: backend: context canceled", style: theme.Danger, progress: term.ProgressError},
		{name: "joined cancellation", cause: errors.Join(context.Canceled, errors.New("backend failure")), text: "failed: context canceled; backend failure", style: theme.Danger, progress: term.ProgressError},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := outcome.Of(test.cause)
			surface := grid.NewSurface(80, 1)
			result.Label(theme, kit.Unicode()).Draw(surface.View())
			if got := strings.TrimSpace(surface.Rows()[0]); got != test.text {
				t.Fatalf("status text = %q, want %q", got, test.text)
			}
			cell, _ := surface.CellAt(0, 0)
			if cell.Style != test.style {
				t.Fatalf("status style = %+v, want %+v", cell.Style, test.style)
			}
			if progress := result.Progress(); progress.State != test.progress || progress.Percent != 100 {
				t.Fatalf("native progress = %+v", progress)
			}
		})
	}
}

func TestANoticeIsNotASettledResult(t *testing.T) {
	theme := kit.Dark()
	for _, notice := range []outcome.Outcome{{}, {Detail: "failed is a word in this notice"}} {
		label := notice.Label(theme, kit.Unicode())
		if want := notice.Detail; want == "" && label.Text != "ready" || want != "" && label.Text != want || label.Style != theme.Muted {
			t.Fatalf("notice %+v = %+v", notice, label)
		}
		if progress := notice.Progress(); progress != (term.Progress{}) {
			t.Fatalf("notice %+v advertises native progress %+v", notice, progress)
		}
	}
}

func TestPublicationFailureIsOnlyVisibleWhileBlocked(t *testing.T) {
	refusal := errors.New("no space")
	for _, test := range []struct {
		source error
		want   string
	}{
		{nil, "failed: output: no space"},
		{context.Canceled, "failed: cancelled; output: no space"},
		{errors.New("source failed"), "failed: source failed; output: no space"},
	} {
		source := outcome.Of(test.source)
		blocked := source.WithPublication(refusal)
		if label := blocked.Label(kit.Dark(), kit.Unicode()); label.Text != test.want || blocked.Progress().State != term.ProgressError {
			t.Fatalf("status %q, progress %+v", label.Text, blocked.Progress())
		}
		if source.WithPublication(nil) != outcome.Of(test.source) {
			t.Fatal("release changed the source outcome")
		}
	}
}
