// Command latex uses one immutable formula so drawing, measurement and selection
// share the same two-dimensional layout.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Tangerg/oolong/examples/internal/drawn"
	"github.com/Tangerg/oolong/examples/internal/latexlook"
	"github.com/Tangerg/oolong/extensions/latex"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/kit"
)

func main() {
	app := program.ScreenConfig{Terminal: term.Features{Probe: true}, Build: buildLatex}
	if err := app.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "latex:", err)
		os.Exit(1)
	}
}

func buildLatex(runtime *program.Runtime) (scene.Element, error) {
	theme := kit.Suited(runtime.Environment().Ground(), runtime.Environment().Locale())
	look := latexlook.New(theme, runtime.Environment().Locale())
	look.Align = layout.Center
	formula := latex.Render(latexSource, look)
	return drawn.Document(drawn.DocumentConfig{
		Key: "latex", Title: "LaTeX", Theme: theme, Quit: runtime.Quit,
		Draw: func(view grid.View) {
			width, height := view.Size()
			wanted := min(formula.HeightForWidth(width), height)
			top := (height - wanted) / 2
			formula.Draw(view.Sub(grid.Area(0, top, width, wanted)))
		},
	}), nil
}

const latexSource = `x = \frac{-b \pm \sqrt{b^2 - 4ac}}{2a}`
