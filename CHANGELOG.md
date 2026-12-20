# Changelog

## [Unreleased]

Transcript selections now align byte offsets to grapheme boundaries before ordering the endpoints. Copied text and highlighted cells agree when the two ends fall inside one character. `core/text.Layout.Caret` and `Hit` now treat a nil layout as empty. Invalid affinities still panic.

Plain text search reuses matching prefixes on repetitive input. A cancelled `base.Scan` reports the context cause even on a miss. Case-insensitive matches keep their original byte offsets.

The [SSH extension](extensions/ssh/go.mod) uses the UI frame delivery and terminal restoration contracts. The [standalone examples](examples/go.mod) depend on the UI fixes for completion, pixel resize events and image cleanup. The PNG viewer waits for usable cell dimensions, and both image viewers resize an existing placement without a second upload. The examples also use `StreamDocument.NeedsPreparation` and `StreamDocument.IsCurrent` so a display refresh reaches the renderer even after completion. Highlight, LaTeX and Markdown require UI v0.38.0.

The agent and composer examples follow cursor movement inside a word and replace its suffix on acceptance. Indented slash text in the agent example is an ordinary prompt.

LaTeX now spaces custom radical signs using their displayed text. A completely filtered sign or delimiter no longer adds empty rows to a formula. A fraction keeps space for its numerator and denominator.

Mermaid applies the same 64 KiB source limit to all UTF-8 diagrams. `Diagram.WritePNG` reports `io.ErrShortWrite` when a destination silently accepts only part of the image.

Inline transcripts retry retained content after a width change. Read `Transcript.PublicationError()` for the current refusal and keep frame preparation active while a retained body can still need a new layout.

### Breaking changes

#### ui

- Replace `base.(*Transcript).Block` with `transcript.Item(id).Body()`. Replace `base.(*Transcript).BlockAt` with `transcript.ItemAt(index)` and check for nil before calling `ID()`. A saved item retains its receipt after retirement. Use the committed layout’s `Block(id)` for the last displayed projection.

## [ui/v0.39.0] — 2026-12-20

Transcript search keeps navigation entered during a scan and keeps a revealed hit visible across terminal resizes until the reader scrolls away. Use `TranscriptSearch.Pending(layout)` to distinguish a pending scan from zero matches. Replacing reading content twice before a frame commits preserves the mapped anchor.

Undo in the originating editor restores a replaced selection and its direction. Work refused after scope cancellation now reports both `program.ErrScopeClosed` and the cancellation cause through `errors.Is`.

Use `core/text.Line.WrapLimit` to keep a limited number of wrapped rows and find out whether more follow. Capped paragraphs and line previews stop laying out rows once they know there is hidden content. Long separators keep their copyable spaces without storing a styled unit for every column.

Image uploads check the full Kitty frame size before encoding. A cancellation observed before admission leaves no pending reply. A reply with a unique request number but no status reports a malformed reply immediately. Custom hosts can pass `writer.MaxFrameBytes()` to `core/graphics.UploadFrame` to prepare an owned frame within the configured limit.

Use `core/fuzzy.NewMatcher` to score multiple candidates against one pattern. Each `Score` result owns its offsets, and `BestScore` ranks hidden alternatives without collecting offsets. Command names and aliases share a registration and its usage history.

Completion checks the whole preceding grapheme. A decomposed accent in an email address no longer opens a second token at the @ sign.

A bound completion now closes its request when lookup or cancellation panics. A failed initial lookup also removes its editor subscription.

### Breaking changes

#### ui

- `base.(*Commands[T]).Find` now returns `[]base.CommandMatch[T]`. Replace `base.Found` with a match and read its `Value` for the action registered at lookup time. For display, set `kit.Palette.Candidates` from `Commands.Candidates` in place of `kit.Palette.Found`. Replace `base.Candidate.Matched` with `LabelMatches` and `DetailMatches`, each measured in bytes from the start of its own field. Custom renderers can call `DisplayLabel()` to get the visible label.

- Use `core/text.Mark[K].Intersects` to test a byte range. Replace `core/text.Mark[K].Covers` with `mark.Intersects(at, at+1)` for one byte and `core/text.Mark[K].Within` with `mark.Intersects(at, at)` for a caret. A caret can sit on either edge.

- Keep the pointer returned by `core/program.(*Runtime).PrepareImages`. A `core/program.ImageSet` must not be copied. When a caller-owned host refuses to release a revoked upload, `Run` reports the error. Call `Close` again after `Run` to retry only the remaining releases. On Unix, handle `core/input.Resize` even if the row and column counts are unchanged. The event also reports a change in cell pixels.
- Custom `base.TranscriptPublisher` implementations should return `publication.ErrCapacity` or `publication.ErrLayoutNotReady` directly to indicate a wait. Transcript now preserves wrapped refusals in full. Return the same comparable error while a refusal is unchanged.
- `core/grid.Capture` and `core/publication.(*Publisher).TryPublish` require a width that passes `grid.ValidateTerminalSize(width, 1)`. Handle `grid.ErrInvalidTerminalSize` before preparing a layout. Views expire after each drawing callback, including between windows of the same capture. Use `errors.Is` for drawing errors because a single drawing can report multiple refusals.
- `core/term.(*Writer).Close` now reports delivery failures as well as shutdown failures. Check the close result directly. For a final control sequence use `writer.CloseWithFrame(modes.Leave())`. An owner closing a local terminal after a session can use `terminal.CloseAfter(err)` to retain independent errors and report a shared delivery failure once.
- `core/text.Wrapped` now includes `Column`. Use keyed literals and read `row.Column` for the start of a wrapped row in display columns. Several rows can share `row.From` when a tab crosses a line break. Use `line.MapColumns(offsets)` for sorted source byte offsets.
- An element with a `core/scene.ElementConfig.Semantics` callback always contributes an observation node, including when its role and name are empty. For a structural group, omit the callback, key and actions. A full node page defers later callbacks to the next page. An unknown role in a match now returns `scene.ErrInvalid` from `FindUnique`.
- Calls to change bindings or policies on a `core/keymap.Map` require a non-nil, idle map, even when the request would leave the map unchanged. Use a zero-value map for new bindings. From a subscription, make changes in `Changed` after checks and publication finish.
- After `core/content.(*StreamDocument).Refresh` or `core/content.(*StreamDocument).Finish`, renderers receive a nil earlier body until a replacement is accepted. Rebuild all blocks on that call. The displayed body stays visible during preparation.
- Writers passed to `core/program.(*Scope).StartStream` stop accepting bytes on `Task.Cancel`. Return the write error from `Produce` to report cancellation. Bytes already accepted still reach the live scope before or with the final batch.
- Use `start, oldEnd, newEnd := change.Bounds()` in place of `base.ChangeMap.Start`, `base.ChangeMap.OldEnd` and `base.ChangeMap.NewEnd`. For disjoint replacements, use `change.Position(offset)` to track text inside those bounds. Compare revision numbers instead of comparing `base.ChangeMap` values.
- Replace `core/text.(*Layout).Splice` with `layout.ReplaceLines(first, count, lines, revision)`. This updates the receiver in place. Finish reading the layout before editing it. Use `Row` or `Rows` for detached snapshots.
- Replace `base.Caret` with `text.Position` in `base.(*Editor).Cursor`, `base.(*Editor).At`, `base.(*Editor).SetCursor`, `base.(*Editor).Selection`, `base.(*Editor).Spans` and `base.(*Editor).ElementAt`. Use `a.Compare(b) < 0` for logical order in place of `base.Caret.Before`.
- `base.EditorSnapshot.Cursor` now includes the old `base.EditorSnapshot.Affinity`. Use `editor.SetCursor(snapshot.Cursor)` in place of `base.(*Editor).SetCursorWithAffinity`. Hits, shared views and undo now preserve the side of a soft wrap. Resetting a document during a clipboard copy prevents the old cut from deleting the new selection.

## [ui/v0.38.3] — 2026-12-17

The editor keeps the caret on the intended row when a wide character wraps to the next line. Arrow keys, selection drags and returning from a dialog preserve the visual end of a short row. Snapshots, undo and redo now restore the same side of the wrap. Vertical movement also stays within the visible columns after narrowing the terminal.
