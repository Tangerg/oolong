// Command read prepares whole-source snapshots because a late reference definition
// can change an earlier Markdown link.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/oolong/examples/internal/codelook"
	"github.com/Tangerg/oolong/examples/internal/docprep"
	"github.com/Tangerg/oolong/examples/internal/latexlook"
	"github.com/Tangerg/oolong/examples/internal/markdownlook"
	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/extensions/latex"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

func main() {
	app := program.InlineConfig{Terminal: term.Features{Probe: true}, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
		r, err := newReader(runtime)
		if err != nil {
			return scene.Element{}, err
		}
		return r.Element(), nil
	}}
	if err := app.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "read:", err)
		os.Exit(1)
	}
}

type reader struct {
	runtime  *program.InlineRuntime
	theme    kit.Theme
	element  scene.Element
	document *content.StreamDocument
	render   content.Renderer
	view     *kit.Transcript
	pieces   [][]byte
	at       int
	timer    *program.Timer
	prepare  *docprep.Queue
	spinner  kit.Spinner
	keys     keymap.Map
}

// Tests control the mock delivery pace without introducing real-time waits.
const (
	piece               = 7
	pace                = 60 * time.Millisecond
	leave keymap.Action = "leave"
)

func newReader(runtime *program.InlineRuntime) (*reader, error) {
	return newPacedReader(runtime, piece, pace)
}

func newPacedReader(runtime *program.InlineRuntime, size int, every time.Duration) (*reader, error) {
	theme := kit.Suited(runtime.Environment().Ground())
	glyphs := kit.GlyphsFor(runtime.Environment().Locale())
	code, err := codelook.New(runtime.Environment().Ground())
	if err != nil {
		return nil, err
	}

	r := &reader{
		runtime: runtime,
		theme:   theme,
		pieces:  slices.Collect(slices.Chunk([]byte(answer()), size)),
		spinner: kit.Spinner{Theme: theme, Glyphs: glyphs, Label: "writing"},
	}
	r.keys.Bind(leave, input.Ctrl.Rune('c'))
	r.render = documentLook(theme, code, runtime.Environment().Locale()).Renderer()
	r.document, err = content.NewStreamDocument(content.StreamConfig{})
	if err != nil {
		return nil, err
	}
	r.view = kit.NewTranscript(kit.TranscriptConfig{Behavior: base.TranscriptConfig{Publisher: runtime.Publisher()}, Scope: theme.Scope(), Glyphs: glyphs})
	if _, err = r.view.Controller().AddDocument(r.document); err != nil {
		r.view.Controller().Close()
		return nil, err
	}
	scope, err := runtime.NewScope(program.ScopeConfig{})
	if err != nil {
		r.view.Controller().Close()
		return nil, err
	}
	r.prepare = docprep.New(docprep.Config{Runtime: runtime.Runtime, Scope: scope, Failed: r.fail})
	closeReader := func() {
		scope.Close()
		r.prepare.Close()
		r.view.Controller().Close()
	}
	if err = runtime.SetFramePreparation(func(width, _ int) (bool, error) { return r.prepare.Ready(width, r.view.Controller()) }); err != nil {
		closeReader()
		return nil, err
	}
	status := scene.NewElement(scene.ElementConfig{Paint: r.paintStatus})
	r.element = scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Element: scene.ElementConfig{
		Key: "read", Preview: func(event scene.Event) scene.EventResult { return event.Result(r.Handle(event.Input())) },
		Detached: closeReader,
	}, Items: []scene.Item{{Element: r.view.Element(), Size: layout.Flex(1)}, {Element: status, Size: layout.Fixed(1)}}}).Element()
	if r.timer, err = scope.Every(every, r.advance); err != nil {
		closeReader()
		return nil, err
	}
	_ = runtime.Session().SetTitle("reading")
	return r, nil
}

func (r *reader) advance() {
	r.spinner.Tick()
	if r.at >= len(r.pieces) {
		r.finish(nil)
		return
	}
	if err := r.document.Append(r.pieces[r.at]); err != nil {
		r.finish(err)
		return
	}
	r.at++
	if err := r.prepare.Prepare(r.document, r.render, nil); err != nil {
		r.fail(err)
		return
	}
	r.element.Invalidate()
}

func (r *reader) finish(cause error) {
	// EOF stops input. Retained content can still need a new layout after a resize.
	r.timer.Stop()
	if err := r.document.End(cause); err != nil {
		r.fail(errors.Join(cause, err))
		return
	}
	if err := r.prepare.Prepare(r.document, r.render, r.notify); err != nil {
		r.notify(err)
	}
}

func (r *reader) fail(err error) {
	r.timer.Stop()
	r.prepare.Clear()
	r.notify(r.document.Abort(err).Err())
}

func (r *reader) notify(err error) {
	_ = r.runtime.Session().SetTitle("")
	message := "the answer is finished"
	if problem := r.problem(err); problem != nil {
		message = problem.Error()
	}
	_ = r.runtime.Session().Notify(message)
}

func (r *reader) problem(source error) error {
	return errors.Join(source, r.view.Controller().PublicationError())
}

func (r *reader) paintStatus(frame scene.Frame) {
	change := r.document.Current()
	switch err := r.problem(change.Err()); {
	case err != nil:
		kit.Label{Text: err.Error(), Style: r.theme.Danger}.Draw(frame.View)
	case change.State == content.Final:
		x := frame.Text(0, 0, "that is the whole answer — ", r.theme.Muted)
		width, _ := frame.Size()
		kit.Help{Theme: r.theme, Keys: &r.keys, Show: []keymap.Action{leave}}.
			Draw(frame.View.Sub(grid.Area(x, 0, width-x, 1)))
	default:
		r.spinner.Draw(frame.View)
	}
}

func (r *reader) Element() scene.Element { return r.element }

func (r *reader) Handle(ev input.Event) bool {
	key, ok := ev.(input.Key)
	if !ok {
		return false
	}
	if action, bound := r.keys.ActionFor(key); bound && action == leave {
		r.runtime.Quit()
		return true
	}
	return false
}

func answer() string {
	return strings.Join([]string{
		"# What is happening here",
		"",
		"This answer is arriving a few characters at a time. You are looking at",
		"a **preview**: even an earlier [reference][guide] can change when its",
		"definition arrives. Nothing here is permanent until the answer ends.",
		"",
		"- This list grows as its items arrive.",
		"- Each preview uses the whole source received so far.",
		"",
		"> A quotation keeps its bar down every row, including the rows a wrap made.",
		"",
		"```go",
		"func main() {",
		"\tfmt.Println(\"a fenced block is never cut in half\")",
		"}",
		"```",
		"",
		"A semantic extension can keep mathematical structure two-dimensional too:",
		"",
		"$$",
		`x = \frac{-b \pm \sqrt{b^2 - 4ac}}{2a}`,
		"$$",
		"",
		"The definition below completes the earlier link. At EOF the final document",
		"is offered to the terminal's scrollback as one publication.",
		"",
		"[guide]: https://github.com/Tangerg/oolong",
		"",
	}, "\n")
}

// documentLook is application composition: the three peer modules still share no
// import edge and expose only their core text boundary to one another.
func documentLook(theme kit.Theme, code highlight.Renderer, locale string) markdown.Look {
	look := markdownlook.New(theme, locale)
	formulaLook := latexlook.New(theme, locale)
	look.RenderMath = func(_ context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
		formula := latex.Render(source, formulaLook)
		return formula, formula.Err()
	}
	look.RenderCode = func(_ context.Context, info, source string) (grid.Drawable, error) {
		return text.NewBlock(text.BlockConfig{Lines: code.Lines(info, source), Wrap: true}), nil
	}
	return look
}
