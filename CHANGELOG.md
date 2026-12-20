# Changelog

## [Unreleased]

The [standalone examples](examples/go.mod) depend on the UI fixes for completion, pixel resize events and image cleanup. The PNG viewer waits for usable cell dimensions, and both image viewers resize an existing placement without a second upload. The examples also use `StreamDocument.NeedsPreparation` and `StreamDocument.IsCurrent` so a display refresh reaches the renderer even after completion.

The agent and composer examples follow cursor movement inside a word and replace its suffix on acceptance. Indented slash text in the agent example is an ordinary prompt.

In the standalone examples, a streamed Markdown table keeps the number in a header such as `2. item` when the separator arrives in chunks.

The reader, agent and streaming examples report refused output and keep preparing a retained body after the source ends. Resizing the terminal can let the pending output through.

## [extensions/markdown/v0.35.0] — 2026-12-20

A prepared Markdown layout now implements `text.IncrementalProjector`. At a fixed width, Transcript can reuse rows shared with the last displayed snapshot even when intermediate frames were never committed. This release requires UI v0.41.0.

Streaming resumes at the original block opening, preserving table headers that look like list items or indented code. Later paragraphs reuse settled link definitions. New definitions still update earlier links. Editing a returned extension error leaves subsequent snapshots unchanged.

## [ui/v0.41.0] — 2026-12-20

Transcript search uses the same logical text as copy. A block with no text adds no newline. A projected blank row still does. Reflow keeps the selected occurrence even when several matches share a display cell.

`text.Line.MapColumnRanges` maps ordered byte ranges to whole display cells in one pass. Renderers can implement `text.IncrementalProjector` to share unchanged rows with the last committed frame. Transcript rebuilds a wrapped line when a revision extends or removes its continuation.
