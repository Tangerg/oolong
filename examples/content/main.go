// Command content binds peer renderers at the application boundary so parser
// dependencies and format policies remain independent.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Tangerg/oolong/examples/internal/codelook"
	"github.com/Tangerg/oolong/examples/internal/latexlook"
	"github.com/Tangerg/oolong/examples/internal/markdownlook"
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
	app := program.ScreenConfig{Terminal: term.Features{Probe: true}, Build: buildContent}
	if err := app.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "content:", err)
		os.Exit(1)
	}
}

type contentScreen struct {
	shortcuts *base.Shortcuts
	runtime   *program.Runtime
	theme     kit.Theme
	body      grid.Drawable
	registry  *content.Registry
	renderErr error
}

const (
	goFormat       content.Format = "go"
	latexFormat    content.Format = "latex"
	markdownFormat content.Format = markdown.Format
)

// The key actions name what a key does; the formats name what the registry
// renders. They are separate vocabularies even where one action shows one format.
const (
	showMarkdown keymap.Action = "show-markdown"
	showCode     keymap.Action = "show-code"
	showFormula  keymap.Action = "show-formula"
	quitContent  keymap.Action = "quit"
)

func buildContent(runtime *program.Runtime) (scene.Element, error) {
	screen, err := newContent(runtime)
	if err != nil {
		return scene.Element{}, err
	}
	return screen.shortcuts.Element(), nil
}

func newContent(runtime *program.Runtime) (*contentScreen, error) {
	theme := kit.Suited(runtime.Environment().Ground(), runtime.Environment().Locale())
	look := markdownlook.New(theme, runtime.Environment().Locale())
	highlighter, err := codelook.New(runtime.Environment().Ground())
	if err != nil {
		return nil, err
	}
	formulaLook := latexlook.New(theme, runtime.Environment().Locale())
	screen := &contentScreen{runtime: runtime, theme: theme}
	keys := &keymap.Map{}
	keys.Bind(showMarkdown, input.Chord{Rune: '1'})
	keys.Bind(showCode, input.Chord{Rune: '2'})
	keys.Bind(showFormula, input.Chord{Rune: '3'})
	keys.Bind(quitContent, input.Chord{Rune: 'q'})
	keys.Bind(quitContent, input.Ctrl.Rune('c'))
	screen.shortcuts = base.NewShortcuts(base.ShortcutsConfig{
		Content: scene.NewElement(scene.ElementConfig{Key: "content", Paint: func(frame scene.Frame) { screen.draw(frame.View) }}),
		Keys:    keys, Do: screen.do,
	})
	look.RenderCode = func(ctx context.Context, info, source string) (grid.Drawable, error) {
		if content.Format(info) != goFormat {
			return nil, markdown.ErrUnhandled
		}
		return screen.registry.Render(ctx, goFormat, source)
	}
	look.RenderMath = func(ctx context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
		return screen.registry.Render(ctx, latexFormat, source)
	}
	registry, err := content.New(content.Config{Bindings: []content.Binding{
		{Format: goFormat, Render: func(_ context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
			return text.NewBlock(text.BlockConfig{Lines: highlighter.Lines(string(goFormat), source), Wrap: true}), nil
		}},
		{Format: latexFormat, Render: func(_ context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
			formula := latex.Render(source, formulaLook)
			return formula, formula.Err()
		}},
		{Format: markdownFormat, Render: look.Renderer()},
	}})
	if err != nil {
		return nil, err
	}
	screen.registry = registry
	screen.show(markdownFormat, contentSource)
	return screen, nil
}

func (s *contentScreen) show(format content.Format, source string) {
	s.body, s.renderErr = s.registry.Render(context.Background(), format, source)
	s.shortcuts.Element().Invalidate()
}

func (s *contentScreen) draw(view grid.View) {
	rows := view.Subs((layout.Flow{Axis: layout.Down}).Rects(view.Bounds().Size(), []layout.Slot{
		{Size: layout.Fixed(1)},
		{Size: layout.Flex(1)},
		{Size: layout.Fixed(1)},
	}))
	kit.Label{Text: "Composed content", Style: s.theme.Heading}.Draw(rows[0])
	if s.body != nil {
		s.body.Draw(rows[1])
	}
	if s.renderErr != nil {
		kit.Label{Text: s.renderErr.Error(), Style: s.theme.Danger}.Draw(rows[2])
		return
	}
	kit.Help{Theme: s.theme, Keys: s.shortcuts.Bindings(), Show: []keymap.Action{showMarkdown, showCode, showFormula, quitContent}}.Draw(rows[2])
}

func (s *contentScreen) do(action keymap.Action) bool {
	switch action {
	case showMarkdown:
		s.show(markdownFormat, contentSource)
	case showCode:
		s.show(goFormat, "func main() { println(\"Oolong\") }")
	case showFormula:
		s.show(latexFormat, `x = \frac{-b \pm \sqrt{b^2 - 4ac}}{2a}`)
	case quitContent:
		s.runtime.Quit()
	default:
		return false
	}
	return true
}

const contentSource = `# Three peers, one document

Markdown recognizes the semantic blocks. The application chooses their renderers.

~~~go
highlighter, err := highlight.New("github-dark")
~~~

$$
x = \frac{-b \pm \sqrt{b^2 - 4ac}}{2a}
$$

The modules share a drawable contract. Each owns its layout and optional text projection.`
