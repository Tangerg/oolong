// Package outcome is how the example applications report the end of a piece of
// background work: one typed result that their status lines and native progress
// project, instead of a label each caller spells.
package outcome

import (
	"cmp"
	"context"
	"strings"

	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/kit"
)

type Kind uint8

const (
	// Notice is not a result: the status line says what it was last told, or ready.
	Notice Kind = iota
	Completed
	Cancelled
	Failed
)

// Outcome is the last settled result. Its zero value is a ready status line.
type Outcome struct {
	Kind   Kind
	Detail string
}

// Of classifies how work ended. Only bare cancellation is a cancelled outcome: a
// wrapped or joined cancellation carries other diagnostics and stays a failure.
func Of(err error) Outcome {
	switch {
	case err == context.Canceled: //nolint:errorlint // Wrapped cancellation still carries failure diagnostics.
		return Outcome{Kind: Cancelled}
	case err != nil:
		return Outcome{Kind: Failed, Detail: err.Error()}
	default:
		return Outcome{Kind: Completed}
	}
}

// WithPublication projects a current output refusal alongside the source
// result. Keep the source result so a later successful retry clears the warning.
func (o Outcome) WithPublication(refusal error) Outcome {
	if refusal == nil {
		return o
	}
	message := "output: " + refusal.Error()
	switch o.Kind {
	case Completed, Notice:
		// The refusal replaces a success or an informational label.
	case Failed:
		message = o.Detail + "\n" + message
	case Cancelled:
		message = "cancelled\n" + message
	}
	return Outcome{Kind: Failed, Detail: message}
}

// Label is the outcome as a status line shows it. It has no spinner: a spinner
// beside a settled result would claim work that is no longer happening.
func (o Outcome) Label(theme kit.Theme, glyphs kit.Glyphs) kit.Label {
	label := kit.Label{Style: theme.Muted, Ellipsis: glyphs.Ellipsis}
	switch o.Kind {
	case Notice:
		label.Text = cmp.Or(o.Detail, "ready")
	case Completed:
		label.Text, label.Style = "complete", theme.Success
	case Cancelled:
		label.Text, label.Style = "cancelled", theme.Warning
	case Failed:
		label.Text, label.Style = "failed: "+strings.ReplaceAll(o.Detail, "\n", "; "), theme.Danger
	}
	return label
}

// Progress is the outcome as a terminal's native progress indicator shows it.
func (o Outcome) Progress() term.Progress {
	const completedPercent = 100
	switch o.Kind {
	case Completed:
		return term.Progress{State: term.ProgressNormal, Percent: completedPercent}
	case Cancelled:
		return term.Progress{State: term.ProgressWarning, Percent: completedPercent}
	case Failed:
		return term.Progress{State: term.ProgressError, Percent: completedPercent}
	default:
		return term.Progress{}
	}
}
