// Command markdown prepares an immutable document so drawing and measurement
// consume one complete source snapshot.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Tangerg/oolong/examples/internal/drawn"
	"github.com/Tangerg/oolong/examples/internal/markdownlook"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/kit"
)

func main() {
	app := program.ScreenConfig{Terminal: term.Features{Probe: true}, Build: buildMarkdown}
	if err := app.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "markdown:", err)
		os.Exit(1)
	}
}

func buildMarkdown(runtime *program.Runtime) (scene.Element, error) {
	theme := kit.Suited(runtime.Environment().Ground(), runtime.Environment().Locale())
	doc, err := markdown.Render(context.Background(), markdownSource, markdownlook.New(theme, runtime.Environment().Locale()))
	return drawn.Document(drawn.DocumentConfig{
		Key: "markdown", Title: "Markdown", Theme: theme, Draw: doc.Draw, Err: err, Quit: runtime.Quit,
	}), nil
}

const markdownSource = `# Structured text stays structured

A finished document becomes **immutable blocks** that still know how to lay
themselves out at the width they finally receive.

- paragraphs wrap at the drawing boundary
- lists retain their marker and spacing
- links keep [their destination](https://example.com)

> Parsing, measuring, drawing, and selection share one document model.

| Value | Owner |
| --- | --- |
| syntax | Markdown |
| cells | final grid |`
