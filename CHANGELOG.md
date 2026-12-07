# Changelog

## [Unreleased]

### Breaking API migration

#### ui

- Remove `base.(*Scroll).SetWheel` and `core/input.(*WheelAccumulator).SetWheel`. A session stamps its terminal's batching on each wheel report as `input.Mouse.Wheel`, so every scroll view measures a notch the same way without being told. Delete the calls; read `program.Environment.Wheel` only to know the batching before a report arrives.
- `core/input.(*WheelAccumulator).Accumulate` takes the wheel report itself, `Accumulate(report input.Mouse) int`, in place of a time and a report count. Pass each report once; any other mouse action returns zero and leaves the gesture untouched.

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
