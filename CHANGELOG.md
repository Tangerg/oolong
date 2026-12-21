# Changelog

## [Unreleased]

The [standalone examples](examples/go.mod) depend on the UI fixes for completion, pixel resize events and image cleanup. The PNG viewer waits for usable cell dimensions, and both image viewers resize an existing placement without a second upload. The examples also use `StreamDocument.NeedsPreparation` and `StreamDocument.IsCurrent` so a display refresh reaches the renderer even after completion.

The agent and composer examples follow cursor movement inside a word and replace its suffix on acceptance. Indented slash text in the agent example is an ordinary prompt.

In the standalone examples, a streamed Markdown table keeps the number in a header such as `2. item` when the separator arrives in chunks. Growing tables can reuse unchanged display rows.

The reader, agent and streaming examples report refused output and keep preparing a retained body after the source ends. Resizing the terminal can let the pending output through.

## [extensions/markdown/v0.35.1] — 2026-12-21

Streaming uses one replay boundary for paragraphs, lists, quotations and fenced code. A growing table can reuse its leading display rows when column widths, alignment and styled cell contents still agree. Markdown still parses the complete table so edits to earlier links or headings remain visible.

This release uses UI v0.41.1.

## [ui/v0.41.1] — 2026-12-21

Transcript search reuses byte ranges when the same query sees identical text after a resize. It maps them to the current display rows and searches again if clipping changes the text. Standalone scans use the same displayed text as copying.

Streaming a transcript now builds each block’s complete text and selection fingerprint on demand. Readers can still use an older committed layout concurrently.
