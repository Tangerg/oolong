// Command run publishes completed lines to terminal scrollback so only the open
// line remains revisable by the application.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/process"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	shellSignalBase     = 128
	commandUnavailable  = 127
	commandDenied       = 126
	spinnerTickInterval = 120 * time.Millisecond
	// An unfinished line has no publication receipt to bound its retained strings
	// or style metadata; command admission supplies both budgets.
	maxCommandLineBytes               = 64 << 10
	maxCommandLineSpans               = 1024
	leaveRunner         keymap.Action = "leave"
	openEditor          keymap.Action = "editor"
	suspendRunner       keymap.Action = "suspend"
)

func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "run:", err)
	}
	os.Exit(code)
}

func run(command []string) (int, error) {
	if len(command) > 0 && command[0] == "--" {
		command = command[1:]
	}
	if len(command) == 0 {
		command = []string{"go", "version"}
	}
	var view *runner
	app := program.InlineConfig{Terminal: term.Features{Probe: true}, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
		var err error
		view, err = newRunner(runtime, command, text.DecoderConfig{MaxLineBytes: maxCommandLineBytes, MaxLineSpans: maxCommandLineSpans})
		if err != nil {
			return scene.Element{}, err
		}
		return view.Element(), nil
	}}
	err := app.Run(context.Background())
	if view == nil && errors.Is(err, term.ErrNotTerminal) {
		// Open refused a redirected descriptor before taking terminal ownership.
		// Inherit the original streams and let the invoked program own the pipeline.
		code, launchErr := process.Relaunch(command, nil)
		if launchErr != nil {
			return commandStatus(launchErr), launchErr
		}
		return code, nil
	}
	if err != nil {
		return 1, err
	}
	if view == nil || view.outcome == nil {
		return shellSignalBase + int(syscall.SIGINT), nil
	}
	return commandStatus(view.outcome.err), nil
}

func commandStatus(err error) int {
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return shellSignalBase + int(status.Signal())
		}
		return exit.ExitCode()
	}
	switch {
	case err == nil:
		return 0
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, os.ErrNotExist):
		return commandUnavailable
	case errors.Is(err, os.ErrPermission), errors.Is(err, exec.ErrDot), invalidExecutable(err):
		return commandDenied
	default:
		return 1
	}
}

type runner struct {
	shortcuts *base.Shortcuts
	runtime   *program.InlineRuntime
	theme     kit.Theme
	command   []string

	// Escape sequences may span command chunks, so one decoder must retain colour
	// and partial-sequence state for the whole output stream.
	out     *text.Decoder
	spinner kit.Spinner
	// outcome is nil while the command runs and set once when it settles.
	outcome   *runOutcome
	actionErr error
}

type runOutcome struct{ err error }

func (o runOutcome) String() string {
	if o.err != nil {
		return "failed: " + strings.ReplaceAll(o.err.Error(), "\n", "; ")
	}
	return "done"
}

func newRunner(runtime *program.InlineRuntime, command []string, decoding text.DecoderConfig) (*runner, error) {
	theme := kit.Suited(runtime.Environment().Ground(), runtime.Environment().Locale())
	decoding.Base = theme.Text
	out, err := text.NewDecoder(decoding)
	if err != nil {
		return nil, err
	}
	r := &runner{runtime: runtime, theme: theme, command: command, out: out}
	r.compose()
	r.spinner = kit.Spinner{Theme: theme}

	// Terminal metadata is optional; the visible status remains authoritative
	// when a host cannot show window titles or notifications.
	_ = runtime.Session().SetTitle(strings.Join(command, " "))
	scope, err := runtime.NewScope(program.ScopeConfig{})
	if err != nil {
		r.finish(err)
		return r, nil
	}
	if _, err := scope.Every(spinnerTickInterval, r.spinner.Tick); err != nil {
		scope.Close()
		r.finish(err)
		return r, nil
	}
	if _, err := r.start(scope); err != nil {
		r.finish(err)
	}
	return r, nil
}

// compose builds the screen around a runner whose fields say what it shows.
func (r *runner) compose() {
	keys := new(keymap.Map)
	keys.Bind(leaveRunner, input.Ctrl.Rune('c'))
	keys.Bind(openEditor, input.Ctrl.Rune('e'))
	keys.Bind(suspendRunner, input.Ctrl.Rune('z'))
	r.shortcuts = base.NewShortcuts(base.ShortcutsConfig{
		Content: scene.NewElement(scene.ElementConfig{Key: "run", Paint: func(frame scene.Frame) { r.draw(frame.View) }}),
		Keys:    keys, Do: r.do,
	})
}

func (r *runner) hint(action keymap.Action) string {
	bound := r.shortcuts.Bindings().Keys(action)
	if len(bound) == 0 {
		return ""
	}
	return bound[0].String() + ": " + action.String()
}

func (r *runner) start(scope *program.Scope) (*program.Task, error) {
	progress := make(chan struct{}, 1)
	unsubscribe := r.runtime.Publisher().Subscribe(func() {
		select {
		case progress <- struct{}{}:
		default:
		}
	})
	pump := r.pump(progress)
	task, err := scope.Start(program.Work[struct{}]{
		Run: func(ctx context.Context) (struct{}, error) { return struct{}{}, pump.run(ctx) },
		Apply: func(_ struct{}, err error) {
			unsubscribe()
			scope.Close()
			r.finish(err)
		},
	})
	if err != nil {
		unsubscribe()
		scope.Close()
	}
	return task, err
}

func (r *runner) pump(progress <-chan struct{}) *outputPump {
	return &outputPump{
		command:  r.command,
		owner:    r.runtime.Dispatcher(),
		progress: progress,
		feed:     r.out.Feed,
		flush:    r.out.Flush,
		offer:    r.offer,
	}
}

// offer publishes lines into scrollback until publication runs out of room and
// returns the lines it could not take yet.
func (r *runner) offer(lines []text.Line) ([]text.Line, error) {
	for len(lines) != 0 {
		paragraph := &kit.Paragraph{}
		paragraph.SetText(lines[:1])
		if _, err := r.runtime.Publisher().TryPublish(paragraph); err != nil {
			return lines, err
		}
		lines = lines[1:]
	}
	return nil, nil
}

func (r *runner) finish(err error) {
	r.outcome = &runOutcome{err: err}
	_ = r.runtime.Session().SetTitle("")
	_ = r.runtime.Session().Bell()
	_ = r.runtime.Session().Notify(strings.Join(r.command, " ") + ": " + r.outcome.String())
}

func (r *runner) draw(v grid.View) {
	slots := []layout.Slot{
		{Size: layout.Fixed(1)},
		{Size: layout.Fixed(1)},
	}
	if r.actionErr != nil {
		slots = append(slots, layout.Slot{Size: layout.Fixed(1)})
	}
	rows := v.Subs((layout.Flow{Axis: layout.Down}).Rects(v.Bounds().Size(), slots))
	if r.actionErr != nil {
		kit.Label{Text: r.actionErr.Error(), Style: r.theme.Danger}.Draw(rows[2])
	}
	// The open line is drawn rather than printed: it is not finished, and what is
	// printed is finished for good.
	r.out.Open().Draw(rows[0], 0, 0)

	if r.outcome != nil {
		// The editor and suspension stay available after the command settles, so
		// their hints stay too: what is shown is what the keys do.
		label := r.outcome.String() + "   " + r.hints(leaveRunner, openEditor, suspendRunner)
		kit.Label{Text: label, Style: r.theme.Muted}.Draw(rows[1])
		return
	}
	spinner := r.spinner
	spinner.Label = strings.Join(r.command, " ")
	if hints := r.hints(openEditor, suspendRunner); hints != "" {
		spinner.Label += " — " + hints
	}
	spinner.Draw(rows[1])
}

func (r *runner) hints(actions ...keymap.Action) string {
	var hints []string
	for _, action := range actions {
		if hint := r.hint(action); hint != "" {
			hints = append(hints, hint)
		}
	}
	return strings.Join(hints, ", ")
}

func (r *runner) do(action keymap.Action) bool {
	switch action {
	case leaveRunner:
		r.runtime.Quit()
	case openEditor:
		r.actionErr = r.runtime.Session().Hand(edit)
	case suspendRunner:
		r.actionErr = r.runtime.Session().Suspend()
	default:
		return false
	}
	return true
}

func edit() error {
	editor := cmp.Or(os.Getenv("EDITOR"), defaultEditor)
	file, err := os.CreateTemp("", "oolong-*.txt")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	if err = file.Close(); err != nil {
		return err
	}

	cmd, err := editorCommand(context.Background(), editor, file.Name())
	if err != nil {
		return err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func (r *runner) Element() scene.Element { return r.shortcuts.Element() }
