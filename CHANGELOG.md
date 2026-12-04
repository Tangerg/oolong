# Changelog

## [extensions/markdown/v0.31.0] — 2026-12-04

Rendering returns an immutable snapshot that can be measured, drawn and shared. Preparing a snapshot at the same width preserves its layout during concurrent measurements.

### Breaking API migration

#### extensions/markdown

- Replace `markdown.(*Look).SetRenderer` and its callback types `markdown.Renderer` and `markdown.ExtensionRenderer` with the fields `Look.RenderCode` and `Look.RenderMath`. Code receives the caller context, language and source. Math receives the context and source. A nil field displays the original source.
- Replace `markdown.NewRenderer` and `markdown.RendererConfig` with `look.Renderer()` for repeated preparation. A direct call takes the same context in `markdown.Render(ctx, source, look)`. Cancellation stops the next block and returns its cause together with any diagnostics already reported.

- `markdown.Render` returns a `*markdown.Snapshot`. Replace `markdown.Doc` and its `SetBlocks` call with `doc, err := markdown.Render(ctx, source, look)`. Assign the returned pointer on replacement. For incremental input, append bytes to a `content.StreamDocument` and prepare its complete source. Use `doc.Blocks()` when a caller needs individual blocks. A failed embedded renderer can return a diagnostic alongside a readable outer document. Both rendering entry points preserve that result.

## [extensions/ssh/v0.30.0] — 2026-12-04

The SSH host now uses the same input and frame interfaces as a local terminal. Applications that upgrade to UI v0.32.0 should upgrade this module in the same change. This release also updates `golang.org/x/crypto` to `v0.59.0`.

### Breaking API migration

#### extensions/ssh

- `(*Host).Input` returns `input.Source` and `(*Host).Writer` returns `term.FrameSink`. Both use the same transport contracts as a local terminal.
