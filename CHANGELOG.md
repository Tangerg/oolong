# Changelog

## [Unreleased]

The [standalone examples](examples/go.mod) depend on the UI fixes for completion, pixel resize events and image cleanup. The PNG viewer waits for usable cell dimensions, and both image viewers resize an existing placement without a second upload. The examples also use `StreamDocument.NeedsPreparation` and `StreamDocument.IsCurrent` so a display refresh reaches the renderer even after completion.

The agent and composer examples follow cursor movement inside a word and replace its suffix on acceptance. Indented slash text in the agent example is an ordinary prompt.

The reader, agent and streaming examples report refused output and keep preparing a retained body after the source ends. Resizing the terminal can let the pending output through.

## [ui/v0.41.0] — 2026-12-20

Transcript search uses the same logical text as copy. A block with no text adds no newline. A projected blank row still does. Reflow keeps the selected occurrence even when several matches share a display cell.

`text.Line.MapColumnRanges` maps ordered byte ranges to whole display cells in one pass. Renderers can implement `text.IncrementalProjector` to share unchanged rows with the last committed frame. Transcript rebuilds a wrapped line when a revision extends or removes its continuation.

## [extensions/ssh/v0.30.2] — 2026-12-20

The [SSH extension](extensions/ssh/go.mod) uses the UI frame delivery and terminal restoration contracts. The final frame and shutdown share a single result, so a failed channel write reaches the caller once. The module uses `golang.org/x/crypto` v0.62.0. This release requires UI v0.40.0.
