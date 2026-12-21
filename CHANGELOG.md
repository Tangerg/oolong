# Changelog

## [Unreleased]

The [standalone examples](examples/go.mod) depend on the UI fixes for completion, pixel resize events and image cleanup. The PNG viewer waits for usable cell dimensions, and both image viewers resize an existing placement without a second upload. The examples also use `StreamDocument.NeedsPreparation` and `StreamDocument.IsCurrent` so a display refresh reaches the renderer even after completion.

The agent and composer examples follow cursor movement inside a word and replace its suffix on acceptance. Indented slash text in the agent example is an ordinary prompt.

In the standalone examples, a streamed Markdown table keeps the number in a header such as `2. item` when the separator arrives in chunks. Growing tables can reuse unchanged display rows.

The reader, agent and streaming examples report refused output and keep preparing a retained body after the source ends. Resizing the terminal can let the pending output through.

## [extensions/highlight/v0.28.2] — 2026-12-21

Highlight now requires UI v0.41.2. Standalone consumers get the same text block allocation improvements as highlighted code in the workspace.

## [extensions/markdown/v0.35.2] — 2026-12-21

Preparing Markdown at a new width now shares immutable text and styling between the layout and its rows. Editing rows returned by a block, a snapshot or a prepared layout leaves the document and earlier revisions unchanged.

This release uses UI v0.41.2.
