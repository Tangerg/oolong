package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"testing"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestParseCommandKeepsProductSyntaxInTheApplication(t *testing.T) {
	for _, tc := range []struct {
		line      string
		name, arg string
		ok        bool
	}{
		{line: "/clear", name: "clear", ok: true},
		{line: "/plan\tfast", name: "plan", arg: "fast", ok: true},
		{line: "/plan\u3000careful", name: "plan", arg: "careful", ok: true},
		{line: "/plan unknown", name: "plan", arg: "unknown", ok: true},
		{line: "/plan   spaced  out  ", name: "plan", arg: "spaced  out", ok: true},
		{line: "/", ok: true},
		{line: "not a command", ok: false},
		{line: "", ok: false},
		{line: " /clear", ok: false},
	} {
		name, arg, ok := parseCommand(tc.line)
		if ok != tc.ok || name != tc.name || arg != tc.arg {
			t.Errorf("%q = (%q, %q, %v), want (%q, %q, %v)", tc.line, name, arg, ok, tc.name, tc.arg, tc.ok)
		}
	}
}

func runAgent(t *testing.T, backend agentBackend, width, height int) (*uitest.Host, func()) {
	t.Helper()
	host := uitest.New(t, uitest.Config{Width: width, Height: height})
	app := program.InlineConfig{Host: host, Build: agentBuilder(backend)}
	return host, uitest.Start(t, app.Run).Wait
}

func TestMockAgentStreamsReviewsAndVerifiesOneRun(t *testing.T) {
	host, wait := runAgent(t, mockBackend{}, 90, 24)
	host.Shows(t, "Ask the mock agent")

	host.Type("move validation into its owner")
	host.Press(input.Enter)
	host.Shows(t, "Review tool call")
	host.Shows(t, "internal/parser.go")
	host.Shows(t, "Allow this tool call?")

	host.Press(input.Enter)
	// The tool label may already belong to terminal history by the time the run
	// completes. Assert the resulting diff instead of requiring committed output
	// to remain in the application's current frame.
	host.Shows(t, "transition remains owned here")
	host.Shows(t, "All checks pass")
	host.Shows(t, "complete")

	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	wait()
}

func TestDenyingAToolCallIsAProductResult(t *testing.T) {
	host, wait := runAgent(t, mockBackend{}, 90, 24)
	host.Shows(t, "Ask the mock agent")
	host.Type("make a risky change")
	host.Press(input.Enter)
	host.Shows(t, "Review tool call")

	host.Press(input.Esc)
	host.Shows(t, "denied")
	host.Shows(t, "left the workspace unchanged")
	host.Shows(t, "complete")

	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	wait()
}

func TestSlashCompletionRunsTheRegisteredCommand(t *testing.T) {
	host, wait := runAgent(t, mockBackend{}, 90, 24)
	host.Shows(t, "Ask the mock agent")
	host.Type("/he")
	host.Shows(t, "show the commands")

	// The first Enter accepts the completion; the second executes the completed line.
	host.Press(input.Enter)
	host.Press(input.Enter)
	host.Shows(t, "/clear")
	host.Shows(t, "/plan <fast|careful>")

	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	wait()
}

type waitingBackend struct{}

func (waitingBackend) Run(ctx context.Context, _ runRequest, output agentOutput) error {
	if err := output.Step(ctx, stepUpdate{Step: stepUnderstand, State: stepRunning}); err != nil {
		return err
	}
	if _, err := io.WriteString(output, "Waiting for a cancellable source.\n"); err != nil {
		return err
	}
	<-ctx.Done()
	return context.Cause(ctx)
}

func TestCancellingSettlesTheBackgroundRun(t *testing.T) {
	host, wait := runAgent(t, waitingBackend{}, 90, 24)
	host.Shows(t, "Ask the mock agent")
	host.Type("wait")
	host.Press(input.Enter)
	host.Shows(t, "Waiting for a cancellable source")

	host.Send(input.Key{Code: input.Character, Rune: 'x', Mods: input.Ctrl})
	host.Shows(t, "cancelled")

	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	wait()
}

type failedBackend struct{ err error }

func (b failedBackend) Run(context.Context, runRequest, agentOutput) error { return b.err }

func TestCancellationCannotHideABackendFailure(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cause error
	}{
		{name: "joined", cause: errors.Join(context.Canceled, errors.New("backend failed"))},
		{name: "wrapped", cause: fmt.Errorf("backend failed: %w", context.Canceled)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, _ := runAgent(t, failedBackend{err: tc.cause}, 90, 24)
			host.Shows(t, "Ask the mock agent")
			host.Type("fail")
			host.Press(input.Enter)
			host.Shows(t, "failed:")
			host.Shows(t, "backend failed")
		})
	}
}

func TestTheChangeUnderReviewCanBeReadOnAShortTerminal(t *testing.T) {
	// The title takes a row and the change has to have one. Counting only the form
	// against the pane's height left the change no rows at all, and somebody was
	// asked to allow a change that was not on the screen.
	host, wait := runAgent(t, mockBackend{}, 37, 8)
	host.Type("move validation into its owner")
	host.Press(input.Enter)
	host.Shows(t, "Allow this tool call?")
	host.Shows(t, "func")
	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	wait()
}

func TestTheWheelScrollsTheChangeItLandedOn(t *testing.T) {
	// A pointer region is staged in the coordinates the report will arrive in.
	// Handing the report straight to the window aimed it at whatever was at the top
	// of the pane, so a wheel anywhere over the change did nothing.
	host, wait := runAgent(t, mockBackend{}, 37, 14)
	host.Type("move validation into its owner")
	host.Press(input.Enter)
	host.Shows(t, "Allow this tool call?")
	host.Shows(t, "func parse")

	for range 6 {
		host.Pointer(input.Mouse{
			// The last row of the change: the row a report has furthest to travel
			// to, and the one an untranslated report falls outside.
			Pos:    image.Pt(10, 8),
			Action: input.WheelDown,
		})
	}
	host.Hides(t, "func parse")
	host.Press(input.Esc)
	host.Shows(t, "complete")

	host.Type("review another proposal")
	host.Press(input.Enter)
	host.Shows(t, "Allow this tool call?")
	host.Shows(t, "func parse")
	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	wait()
}

type panickingBackend struct{}

func (panickingBackend) Run(_ context.Context, _ runRequest, output agentOutput) error {
	if _, err := io.WriteString(output, "partial response"); err != nil {
		return err
	}
	panic(errors.New("producer failed"))
}

func TestBackendPanicKeepsTheSessionAndPartialResponse(t *testing.T) {
	host, _ := runAgent(t, panickingBackend{}, 90, 24)
	host.Type("start")
	host.Press(input.Enter)
	host.Shows(t, "partial response")
	host.Shows(t, "producer failed")
}

func TestPlanCommandSelectsThePlanningModeForTheNextRequest(t *testing.T) {
	host, _ := runAgent(t, mockBackend{}, 90, 24)
	host.Shows(t, "Ask the mock agent")
	host.Send(input.Paste{Text: "/plan fast"})
	host.Press(input.Enter)
	host.Shows(t, "planning mode: fast")
	host.Type("audit")
	host.Press(input.Enter)
	host.Shows(t, "Review tool call")
	host.Press(input.Enter)
	host.Shows(t, "skipped")
}

func TestSlashCompletionFollowsCursorInsideTheCommand(t *testing.T) {
	host, wait := runAgent(t, mockBackend{}, 90, 24)
	host.Shows(t, "Ask the mock agent")
	host.Type("/hez")
	host.Shows(t, "/hez")
	host.Press(input.Left)
	host.Shows(t, "show the commands")
	host.Press(input.Enter)
	host.Shows(t, "/help")
	host.Hides(t, "show the commands")
	host.Press(input.Enter)
	host.Shows(t, "/plan <fast|careful>")
	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	wait()
}

func TestIndentedSlashIsOrdinaryPromptText(t *testing.T) {
	host, wait := runAgent(t, waitingBackend{}, 90, 24)
	host.Shows(t, "Ask the mock agent")
	host.Type(" /quit")
	host.Press(input.Enter)
	host.Shows(t, "Waiting for a cancellable source")
	host.Send(input.Key{Code: input.Character, Rune: 'x', Mods: input.Ctrl})
	host.Shows(t, "cancelled")
	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	wait()
}

func TestCommandDescriptionSelectsItsVisibleCommand(t *testing.T) {
	host, wait := runAgent(t, mockBackend{}, 90, 24)
	host.Shows(t, "Ask the mock agent")
	host.Type("/careful")
	host.Shows(t, "choose fast or careful planning")
	host.Press(input.Enter)
	host.Type(" fast")
	host.Press(input.Enter)
	host.Shows(t, "planning mode: fast")
	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	wait()
}
