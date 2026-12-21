# Changelog

## [Unreleased]

The [standalone examples](examples/go.mod) depend on the UI fixes for completion, pixel resize events and image cleanup. The PNG viewer waits for usable cell dimensions, and both image viewers resize an existing placement without a second upload. The examples also use `StreamDocument.NeedsPreparation` and `StreamDocument.IsCurrent` so a display refresh reaches the renderer even after completion.

The agent and composer examples follow cursor movement inside a word and replace its suffix on acceptance. Indented slash text in the agent example is an ordinary prompt.

In the standalone examples, a streamed Markdown table keeps the number in a header such as `2. item` when the separator arrives in chunks. Growing tables can reuse unchanged display rows.

The reader, agent and streaming examples report refused output and keep preparing a retained body after the source ends. Resizing the terminal can let the pending output through.

## [ui/v0.41.3] — 2026-12-21

Transcript reuses text rows for drawing and copying. Reading or searching text no longer computes a fingerprint for cursor positions. Dense searches with ordered results use less memory, and pointer hits on plain lines take less work.

Shortening a projected document now releases the removed rows even when the retained rows came from the same allocation.

## [extensions/latex/v0.31.3] — 2026-12-21

LaTeX now requires UI v0.41.2. Standalone consumers use the same UI release as formulas embedded in Markdown.

## [extensions/ssh/v0.30.3] — 2026-12-21

SSH now requires UI v0.41.2. Remote sessions get the same on-demand scene notifications and transcript search improvements as local sessions.
