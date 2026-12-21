# Changelog

## [Unreleased]

The [standalone examples](examples/go.mod) depend on the UI fixes for completion, pixel resize events and image cleanup. The PNG viewer waits for usable cell dimensions, and both image viewers resize an existing placement without a second upload. The examples also use `StreamDocument.NeedsPreparation` and `StreamDocument.IsCurrent` so a display refresh reaches the renderer even after completion.

The agent and composer examples follow cursor movement inside a word and replace its suffix on acceptance. Indented slash text in the agent example is an ordinary prompt.

In the standalone examples, a streamed Markdown table keeps the number in a header such as `2. item` when the separator arrives in chunks. Growing tables can reuse unchanged display rows.

The reader, agent and streaming examples report refused output and keep preparing a retained body after the source ends. Resizing the terminal can let the pending output through.

## [ui/v0.41.2] — 2026-12-21

Searching across transcript blocks after a resize now compares each block with the previous search text before joining the blocks. Unchanged text reuses the matches and maps them to the new rows. A clipped block or a changed line break still triggers a fresh search.

Text blocks reserve space for their logical lines before wrapping. A scene root now allocates a change notification only when a reader subscribes.

## [extensions/markdown/v0.35.1] — 2026-12-21

Streaming uses one replay boundary for paragraphs, lists, quotations and fenced code. A growing table can reuse its leading display rows when column widths, alignment and styled cell contents still agree. Markdown still parses the complete table so edits to earlier links or headings remain visible.

This release uses UI v0.41.1.
