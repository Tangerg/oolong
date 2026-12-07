# Changelog

## [Unreleased]

### Breaking API migration

#### ui

- Remove `base.(*Scroll).SetWheel` and `core/input.(*WheelAccumulator).SetWheel`. A session stamps its terminal's batching on each wheel report as `input.Mouse.Wheel`, so every scroll view measures a notch the same way without being told. Delete the calls; read `program.Environment.Wheel` only to know the batching before a report arrives.
- `core/input.(*WheelAccumulator).Accumulate` takes the wheel report itself, `Accumulate(report input.Mouse) int`, in place of a time and a report count. Pass each report once; any other mouse action returns zero and leaves the gesture untouched.
- `core/content.Renderer` takes the caller's earlier result: `func(ctx context.Context, source string, earlier grid.Drawable) (grid.Drawable, error)`. `SourceSnapshot.Prepare` passes the body accepted when the snapshot was taken; `Registry.Render` passes nil. Add the parameter to every renderer; one that keeps nothing ignores it.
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
