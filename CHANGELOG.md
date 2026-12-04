# Changelog

## [extensions/mermaid/v0.30.0] — 2026-12-04

Diagrams are parsed in process with Sketch. One parsed diagram can produce terminal text, SVG and PNG.

### Breaking API migration

#### extensions/mermaid

- Replace `mermaid.New`, `mermaid.Renderer` and `mermaid.(*Renderer).Render` with `mermaid.Parse(source, config)`. Its `Diagram` draws Unicode text at a column width, returns SVG and writes PNG to an `io.Writer`. Replace `mermaid.Image`, `mermaid.(*Image).PNG` and `mermaid.(*Image).Size` with the chosen output. Calls are synchronous. Scope revocation discards obsolete results and a running Sketch call finishes on its worker.
- `mermaid.Config.Theme` takes a Sketch theme name. `mermaid.Theme`, `mermaid.ThemeBase`, `mermaid.ThemeDark`, `mermaid.ThemeDefault`, `mermaid.ThemeForest` and `mermaid.ThemeNeutral` are removed. Empty selects the default palette.
- Remove `mermaid.Config.Executable`, `mermaid.Config.Node`, `mermaid.Config.Browser`, `mermaid.Config.Timeout`, `mermaid.Config.Width`, `mermaid.Config.Height`, `mermaid.Config.MaxEdges`, `mermaid.Config.MaxOutputBytes`, `mermaid.Config.MaxPixels` and `mermaid.Config.MaxSourceBytes`. Sketch and the extension enforce input and drawing limits in process. Parse failures carry Sketch error codes in place of `mermaid.ErrLimit`. Syntax follows Pele 1.13.0.

## [extensions/markdown/v0.31.0] — 2026-12-04

Rendering returns an immutable snapshot that can be measured, drawn and shared. Preparing a snapshot at the same width preserves its layout during concurrent measurements.

### Breaking API migration

#### extensions/markdown

- Replace `markdown.(*Look).SetRenderer` and its callback types `markdown.Renderer` and `markdown.ExtensionRenderer` with the fields `Look.RenderCode` and `Look.RenderMath`. Code receives the caller context, language and source. Math receives the context and source. A nil field displays the original source.
- Replace `markdown.NewRenderer` and `markdown.RendererConfig` with `look.Renderer()` for repeated preparation. A direct call takes the same context in `markdown.Render(ctx, source, look)`. Cancellation stops the next block and returns its cause together with any diagnostics already reported.

- `markdown.Render` returns a `*markdown.Snapshot`. Replace `markdown.Doc` and its `SetBlocks` call with `doc, err := markdown.Render(ctx, source, look)`. Assign the returned pointer on replacement. For incremental input, append bytes to a `content.StreamDocument` and prepare its complete source. Use `doc.Blocks()` when a caller needs individual blocks. A failed embedded renderer can return a diagnostic alongside a readable outer document. Both rendering entry points preserve that result.
