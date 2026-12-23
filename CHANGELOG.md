# Changelog

## [Unreleased]

The [standalone examples](examples/go.mod) depend on the UI fixes for completion, pixel resize events and image cleanup. The PNG viewer waits for usable cell dimensions, and both image viewers resize an existing placement without a second upload. The examples also use `StreamDocument.NeedsPreparation` and `StreamDocument.IsCurrent` so a display refresh reaches the renderer even after completion.

The agent and composer examples follow cursor movement inside a word and replace its suffix on acceptance. Indented slash text in the agent example is an ordinary prompt.

In the standalone examples, a streamed Markdown table keeps the number in a header such as `2. item` when the separator arrives in chunks. Growing tables can reuse unchanged display rows.

The reader, agent and streaming examples report refused output and keep preparing a retained body after the source ends. Resizing the terminal can let the pending output through.

`Transcript.RevealBlock` shows the item it was asked for even if the window narrows or an item above it grows before the next frame. It used to scroll to the rows the item had before. It works before the first frame too, and no longer measures the transcript: on 1,000 items a request takes 77 ns instead of 16 µs.

A match shown by `Transcript.RevealMatch` stays in view while other items change. `Transcript.SelectMatch` no longer cancels a scroll that is still waiting for its frame.

## [extensions/markdown/v0.36.0] — 2026-12-23

A revision of a document shares the rows it did not change with the one before it, including inside a long list. `Snapshot.RowSequence` returns them as a `persistent.Sequence`, and a transcript uses it to place only the rows that follow a change. Laying out a new document allocates about 15% less memory.

Markdown now requires UI v0.42.0, which defines that sequence.

## [extensions/latex/v0.31.5] — 2026-12-23

Reading the rows of a formula no longer copies its text. LaTeX now requires UI v0.42.0, where the caller owns the rows a projector returns.

## [ui/v0.42.0] — 2026-12-23

A transcript frame no longer copies the text rows and block placements that did not change. With a renderer that shares its rows, such as Markdown v0.36.0, streaming one reply under 1,000 earlier blocks allocates 5.5 MB instead of 20.9 MB. One more chunk at the end of a 512 KiB document allocates 8 KB per frame instead of 707 KB.

The new `core/persistent` package holds the immutable sequence behind this. A revision keeps a prefix of an earlier sequence and appends to it, and both share the storage of what they have in common.

Drawing a character outside ASCII no longer copies its text into the cell. Scrolling a page of Chinese text allocates about as little as scrolling English.

A reader keeps the same row of a block when an earlier block grows. Previously the view moved if the block had no text, such as an image, or was itself still arriving.

Finding the pinned header no longer walks every heading of the session.

### Breaking changes

#### ui

- `core/text.SequenceProjector` replaces `core/text.IncrementalProjector`. Return the rows as a `persistent.Sequence` from `RowSequence(width)` in place of `RowsSince`. The transcript finds the rows that two revisions share with `text.SharedRows`, so a renderer no longer claims a prefix.
- The caller of `core/text.Projector` `Rows` owns the returned rows and spans, and `core/text.ProjectedRows` no longer copies them. A custom projector that returns spans it keeps must copy them first. `kit.Split` did hand out its own spans when its end did not fit.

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
