// Package outcome shows how a piece of background work has ended, in the status line and in
// the progress indicator of the terminal.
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
	// Notice is a message and no result.
	Notice Kind = iota
	Completed
	Cancelled
	Failed
)

// Outcome is the last result. The zero value means ready.
type Outcome struct {
	Kind   Kind
	Detail string
}

// Of reports a bare context.Canceled as canceled. A wrapped or joined one has more to tell
// and is a failure.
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

// WithPublication adds a refusal of output to the result. The receiver stays as it is, so
// that a later success removes the warning.
func (o Outcome) WithPublication(refusal error) Outcome {
	if refusal == nil {
		return o
	}
	message := "output: " + refusal.Error()
	switch o.Kind {
	case Completed, Notice:
		// The refusal replaces a success or a message.
	case Failed:
		message = o.Detail + "\n" + message
	case Cancelled:
		message = "cancelled\n" + message
	}
	return Outcome{Kind: Failed, Detail: message}
}

func (o Outcome) Label(theme kit.Theme) kit.Label {
	label := kit.Label{Style: theme.Muted, Ellipsis: theme.Glyphs.Ellipsis}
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
