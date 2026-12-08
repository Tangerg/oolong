# Changelog

## [Unreleased]

Permanent output keeps a captured row as runs of display atoms that share an appearance, rather than as a cell for every column, so a captured Markdown reply keeps about a fifteenth of the bytes it did and `core/publication.Limits.MaxItemBytes` admits a reply about fifteen times longer. A cell takes 48 bytes instead of 56, which shrinks every surface's buffers by a seventh.

### Breaking API migration

#### ui

- `core/fuzzy.FilterFunc` returns all source indices in order for an empty query and skips the text projection. Perform any required per-item work when loading the source.
- `core/grid.(*Screen).Prepare`, `core/grid.(*Inline).Prepare` and `core/grid.(*Inline).PrepareFinish` return a `grid.Output` value. Copies share settlement. Replace `core/grid.(*Output).Bytes` and `core/grid.(*Output).Len` with `payload := output.TakeBytes()` and `len(payload)`. Take the buffer once, pass it to the writer, then commit on acceptance or abort on refusal.

- Replace `core/scene.(*Group).CheckSet`, `core/scene.(*Group).CheckChildItems` and `core/scene.(*Group).SetChildItems` with `Group.Replace(settle, updates...)`. Update accompanying state inside `settle` after admission. Pass nil for a structural edit, or use `Group.Set` to set one group directly.
- Paint search results by ranging over `base.(*Transcript).MatchesIn`. It yields the original result index and one absolute cell rectangle per intersecting row. Use `Matches()` for complete detached results. `base.Scan` returns `base.ErrSearchRows` for a negative absolute start row or an unrepresentable exclusive end.
- Pass the layout to `base.(*Selection).Set` and `base.(*Selection).Extend` as their first argument. Each returns whether it accepted the range. A change to any selected block can make its range stale. Replace `base.(*Selection).Rects` with `RectsIn(layout, from, to)` with the absolute rows to paint, or with `layout.StartRow(), layout.EndRow()` for the full selection.
- Stream source revisions now begin at 1. Use `DocumentChange.PreparedRevision == 0` to detect a document awaiting its first accepted result. `Transcript.ContentRevision` tracks changes to displayed content. Use `StreamDocument.Current().Revision` to track arriving bytes and EOF.

- Remove `base.(*Scroll).SetWheel` and `core/input.(*WheelAccumulator).SetWheel`. A session stamps its terminal's batching on each wheel report as `input.Mouse.Wheel`, so every scroll view measures a notch the same way without being told. Delete the calls; read `program.Environment.Wheel` only to know the batching before a report arrives.
- `core/input.(*WheelAccumulator).Accumulate` takes the wheel report itself, `Accumulate(report input.Mouse) int`, in place of a time and a report count. Pass each report once; any other mouse action returns zero and leaves the gesture untouched.
- `core/content.Renderer` takes the caller's earlier result: `func(ctx context.Context, source string, earlier grid.Drawable) (grid.Drawable, error)`. `SourceSnapshot.Prepare` passes the body accepted when the snapshot was taken; `Registry.Render` passes nil. Add the parameter to every renderer; one that keeps nothing ignores it.
- Remove `core/grid.CaptureConfig.MaxCells` and `core/publication.Limits.MaxCells`, which `core/publication.Config.MaxCells` promoted. A capture draws content taller than its scratch a window of rows at a time, so the cells it draws through follow the width rather than the content's height, and `CaptureConfig.MaxBytes` and `Limits.MaxItemBytes` alone bound what it keeps. The cell limit counted every row at full width before drawing anything, so under the default limits a publishing transcript refused any item more than 65,536 cells tall and wide, such as a 16 KiB Markdown reply at 120 columns that keeps under 1 MiB, and held every later item back behind it. Delete the field and bound a capture by its bytes. Native paint that overlaps a capture anywhere now refuses it; a region partly outside its view used to be dropped.
- `core/content.(*StreamDocument).Accept` takes any preparation newer than the accepted one, not only one for the current revision, so source that arrives faster than preparation no longer keeps every preview out. Only a result for the revision `End` started settles the document. `core/content.ErrAlreadyPrepared` is removed: a repeated or older result returns `ErrStalePreparation`, and one from another document returns the new `ErrForeignPreparation`.

#### extensions/markdown

- `Look.RenderMath` is a `content.Renderer` and takes the earlier parameter too; Markdown always passes nil to it.
- The renderer from `Look.Renderer` keeps the blocks its earlier `Snapshot` had settled and renders only the rest, carrying that snapshot's layout forward. Streaming a 64 KiB reply in 64-byte chunks costs about 150 times less time and 100 times fewer allocated bytes. A fenced code block still open keeps its lines that have ended as well, so a 64 KiB code block streams about 120 times faster with 170 times fewer allocated bytes; once its closing line ends, the block is kept whole. A top-level list or quotation keeps its items or blocks before the one still being written, so a 64 KiB list or quotation streams about 60 to 110 times faster with about 90 to 110 times fewer allocated bytes, and an extension no longer renders the code in an item or block again once the next one has opened; an item that changes how all of them are drawn, by making the list loose or widening its numbers, draws them again. A document with a link reference definition is still rendered whole.

#### extensions/highlight

- `highlight.New` returns `(Renderer, error)` and refuses a scheme `highlight.Schemes` does not offer, matching how `mermaid.Parse` treats an unknown theme. The empty scheme still selects the fallback, as the zero `Renderer` does. Handle the error where a scheme comes from configuration.

## [ui/v0.32.1] — 2026-12-05

On Unix terminals, a peer that has received a complete frame can immediately answer its modal prompt. The writer publishes the receipt as it delivers the final bytes. A partial frame still waits for the terminal to accept its remaining bytes.

## [extensions/mermaid/v0.30.0] — 2026-12-04

Diagrams are parsed in process with Sketch. One parsed diagram can produce terminal text, SVG and PNG.

### Breaking API migration

#### extensions/mermaid

- Replace `mermaid.New`, `mermaid.Renderer` and `mermaid.(*Renderer).Render` with `mermaid.Parse(source, config)`. Its `Diagram` draws Unicode text at a column width, returns SVG and writes PNG to an `io.Writer`. Replace `mermaid.Image`, `mermaid.(*Image).PNG` and `mermaid.(*Image).Size` with the chosen output. Calls are synchronous. Scope revocation discards obsolete results and a running Sketch call finishes on its worker.
- `mermaid.Config.Theme` takes a Sketch theme name. `mermaid.Theme`, `mermaid.ThemeBase`, `mermaid.ThemeDark`, `mermaid.ThemeDefault`, `mermaid.ThemeForest` and `mermaid.ThemeNeutral` are removed. Empty selects the default palette.
- Remove `mermaid.Config.Executable`, `mermaid.Config.Node`, `mermaid.Config.Browser`, `mermaid.Config.Timeout`, `mermaid.Config.Width`, `mermaid.Config.Height`, `mermaid.Config.MaxEdges`, `mermaid.Config.MaxOutputBytes`, `mermaid.Config.MaxPixels` and `mermaid.Config.MaxSourceBytes`. Sketch and the extension enforce input and drawing limits in process. Parse failures carry Sketch error codes in place of `mermaid.ErrLimit`. Syntax follows Pele 1.13.0.
