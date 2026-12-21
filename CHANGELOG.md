# Changelog

## [Unreleased]

The [standalone examples](examples/go.mod) depend on the UI fixes for completion, pixel resize events and image cleanup. The PNG viewer waits for usable cell dimensions, and both image viewers resize an existing placement without a second upload. The examples also use `StreamDocument.NeedsPreparation` and `StreamDocument.IsCurrent` so a display refresh reaches the renderer even after completion.

The agent and composer examples follow cursor movement inside a word and replace its suffix on acceptance. Indented slash text in the agent example is an ordinary prompt.

In the standalone examples, a streamed Markdown table keeps the number in a header such as `2. item` when the separator arrives in chunks. Growing tables can reuse unchanged display rows.

The reader, agent and streaming examples report refused output and keep preparing a retained body after the source ends. Resizing the terminal can let the pending output through.

## [ui/v0.41.4] — 2026-12-22

Physical pointer reports can reach a frame that finished writing before the scene committed its geometry. The writer must confirm that frame’s exact new sequence at arrival. An aborted frame or a reused sequence cannot redirect a click to another control.

## [extensions/markdown/v0.35.3] — 2026-12-21

Incremental rendering can reuse unchanged table headers and rows even when they fill only part of a chunk. Shortening a document releases discarded rows and errors from earlier renders. Inline rendering follows the existing document tree and uses less memory on long lists of styled words.

Markdown now requires UI v0.41.3 so a transcript can also release rows removed from a document.

## [extensions/highlight/v0.28.3] — 2026-12-21

Highlight now requires UI v0.41.3. Applications that display highlighted lines in a UI text block can reuse the same rows for drawing and copying.

## [extensions/latex/v0.31.4] — 2026-12-21

LaTeX now requires UI v0.41.3, the same version used for formulas in Markdown.

## [extensions/ssh/v0.30.4] — 2026-12-21

SSH now requires UI v0.41.3. Remote sessions get the same transcript and search improvements as local sessions.

## [ui/v0.41.3] — 2026-12-21

Transcript reuses text rows for drawing and copying. Reading or searching text no longer computes a fingerprint for cursor positions. Dense searches with ordered results use less memory, and pointer hits on plain lines take less work.

Shortening a projected document now releases the removed rows even when the retained rows came from the same allocation.
