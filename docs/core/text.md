---
title: Logical text and cell projections
description: Keep text identity stable when width, wrapping and physical rows change.
contentType: Reference
---

# Logical text and cell projections

Language: English | [简体中文](../zh/core/text.md)

## Positions belong to a document revision

`text.Position` identifies a logical line, UTF-8 byte offset and affinity. It is meaningful within one document revision. `text.Layout` owns normalization, cell hit testing, carets, rectangles and rendered rows. `LayoutConfig.Lines` accepts `[]text.Line`; wrap ordinary strings with `text.Of(value, style)` and retain existing projections as lines. These byte offsets address the admitted logical text, not original Markdown or terminal escape sequences.

For a mark covering bytes `[4, 8)`, `mark.Intersects(4, 5)` reports a hit on the first byte. Equal offsets describe a caret. `mark.Intersects(4, 4)` and `mark.Intersects(8, 8)` are false, while `mark.Intersects(5, 5)` is true. An insertion at an edge preserves an atomic mark. Inserting inside removes it.

Use `Line.VisibleText()` when a decision depends on the text a reader sees. It expands tabs from column zero and omits standalone zero-width clusters. Marks within a visible grapheme stay attached. Use `Line.String()` to copy the source spans, including content without cells.

A cell is a display atom projection. Its span is owned by the grid and can exceed two columns. Clipping, overwrite, selection decoration and encoding preserve atom boundaries. A renderer must not infer width from byte length or treat a trailing atom cell as an independent character.

`grid.ClusterWidth` is the one width authority. Ambiguous-width characters take one column. An emoji presentation sequence, a symbol followed by VARIATION SELECTOR-16 such as `⚠️`, takes two, as current terminals and multiplexers draw it. Controls never reach cells. A zero-width modifier stranded by removing a control is also discarded when it would otherwise attach to the preceding visible cluster.

Older terminals may show a narrow symbol or several glyphs in place of one emoji. `grid.Screen` fills the allocated columns with the cell style and positions the next cell independently. It repairs neighboring cells that a split sequence could cover. At the right margin it briefly disables automatic wrapping and then enables it again. A terminal that splits the sequence may show only the part that fits. The original text remains available for editing and copying.

`text.Line` filters controls and malformed UTF-8 before segmenting the display. Drawing, width, wrapping, truncation and highlighting share those resulting atoms. Removing a separator can join visible bytes, including regional indicator pairs and emoji joiner sequences. The first retained source byte owns the complete atom's style and hyperlink. `Wrapped.From`/`To`, `Line.ColumnOf`, `Line.OffsetAt` and highlight matches still address original source bytes. The package-level `text.Clusters(string)` partitions an unmodified string; it cannot recover a line's explicit boundaries. An offset inside a joined display atom has no independent cell position.

`Wrapped.Column` gives a row’s starting column on the unwrapped line. A tab can span several rows that share the same `From` byte. For example, wrapping `"\t/a.c"` at six columns puts the slash on the second row at column two. The slash is at column eight in the original line and the second row starts at column six. For several positions, `line.MapColumns(offsets)` converts sorted byte offsets to display columns in place, with the same clamping and grapheme boundaries as `line.ColumnOf`.

For matches that do not overlap, pass consecutive start and end offsets to `line.MapColumnRanges(offsets)`. It replaces each half-open byte range with the columns covering every touched grapheme. Two hits inside a single emoji can therefore cover the same cells. An empty range remains empty at the column returned by `ColumnOf`. The offsets must be sorted and paired. The method panics before modifying invalid input.

Each `Line.Draw` placement owns its geometry. Standalone zero-width clusters occupy no cells and cannot modify a preceding canvas atom or an unpainted tab gap. To give an isolated modifier a visible space base, prepare an independent field with `Line.Field`. Low-level `View.Text` retains the explicit combining behavior described below.

`Span.BreakBefore` preserves an intentional grapheme boundary that plain text cannot express. It does not create a row, reset tab stops or replace style and link ownership. Ordinary source spans leave it false so changing appearance inside a grapheme does not split that grapheme. Materialized display atoms retain the boundaries needed to keep a tab's spaces separate from a following modifier, including a modifier with positive width. There is no second width table to synchronize.

Use `Line.Display` to obtain the filtered display text while retaining tabs and explicit boundaries. `Line.String` serializes text for copying or matching; it does not serialize geometry. Keep the line for `Width`, `Draw`, `Clusters`, byte-to-column conversion and layout. Rebuilding a line from its serialized string can join previously independent atoms. `Line.Clusters` reports both source endpoints because removing bytes can leave a displayed cluster shorter than its original byte interval.

Use `line.ExpandTabs()` for one display row with tabs expanded from column zero. The returned spans have independent storage. A tab contributes spaces in its original style without extending a hyperlink across those spaces.

`line.Fill(width)` repeats the pattern's display atoms and pads unused columns with spaces. A pattern with no drawable width produces only spaces; a width of zero or less produces an empty line. Markdown and LaTeX compose this operation instead of defining separate width rules. The old package-level string `Fill` and `Truncate` functions are removed; construct a line with `Of` and keep its projection through formatting and drawing.

`line.Pad(width, alignment)` prepares a separately aligned field with `layout.Start`, `Center` or `End`. It expands tabs at the field origin and supplies a space base for any edge grapheme that would absorb neighbouring padding. That base retains the content's style and link; additional padding has default appearance and no link. `line.Field()` is that preparation without padding; measure or wrap the field rather than the source line, since completing an edge can increase its natural width. Padding never truncates an oversized field. Keep an explicit space separator when joining independent fields; concatenating arbitrary field bytes does not preserve every grapheme boundary.

## Bounded suffix composition

Use `rows, hidden := line.WrapLimit(width, maxRows)` when only a prefix is visible. Each row keeps the same source byte range, starting column, styles and gap as `line.Wrap(width)`. A row limit of zero or less requests the complete line. Use `hidden` to decide whether to add a marker, or call `line.Preview(width, height, suffix)` for the marked display lines.

`line.Truncate(width, suffix)` adds a suffix only when the source exceeds the budget. `line.WithSuffix(width, suffix)` always includes the drawable suffix, shortening it and the source at complete grapheme boundaries as needed. A capped Paragraph uses the latter because hidden later rows require a marker even when its last visible row fits.

The suffix and retained source must remain separate graphemes. A suffix containing only a joining modifier, such as VARIATION SELECTOR-16, therefore survives alone rather than changing the preceding symbol's width or hyperlink. Source tabs expand from their original columns; suffix tabs advance from the retained prefix. The suffix inherits the last retained grapheme's style, or the default style when no prefix remains, and never inherits a hyperlink.

## Encoding cell atoms

Independent `View.Text` placements retain their cell coordinates even when concatenating their Unicode bytes would join an emoji modifier, zero-width joiner sequence, regional indicator pair, or spacing mark. The common terminal encoder inserts relative, position-preserving cursor barriers where segmentation would otherwise cross an atom boundary. Full frames, diffs, inline rows and frozen publications use the same rule; rendition and hyperlink changes are not grapheme boundaries.

A zero-width extension joins the preceding atom through the same geometry writer as ordinary text. That writer preserves its style and link, recomputes the complete width and continuation cells, and applies clipping to the complete result. `View.Text` returns the column advance including any change to that preceding atom's width.

The caller positions the cursor before writing `EncodeRow` output, ending any preceding grapheme, and ensures the row fits between that column and the terminal margin. The encoding may contain those relative cursor barriers, but never depends on an absolute screen row. Plain `Surface.Rows` strings contain text rather than terminal geometry; concatenating their bytes does not retain independent atom boundaries.

`EncodeRow` establishes default SGR rendition and closes any inherited OSC 8 hyperlink before emitting cells. It leaves those defaults in place after the row, including an empty row, so unrelated preceding output cannot change the row's appearance or leak a link into subsequent text.

Every encoder opens a hyperlink with an `id` derived from its target. VTE and tmux otherwise give each OSC 8 an identity of its own, so a link wrapped onto the next row or repainted in part would hover as separate pieces. Cells with the same target form one link. The OSC 8 specification allows only printable ASCII in a URI, so the encoder percent-encodes every other byte, as RFC 3987 maps an IRI to a URI. A cell keeps the target as it was given.

## Editors and transcripts compose the mapping

`base.EditSession` owns editable text changes and revision maps. Multiple editors can view that document without becoming additional text owners. Selection and caret positions are mapped through edits by the document contract; width changes only rebuild the visual projection.

`text.IsClusterBoundary(source, byteOffset)` checks a position in one string. For two pieces, `text.Joins(left, right)` reports whether a grapheme spans their join. It accounts for regional indicators pairing with different neighbours and for a split inside a UTF-8 encoding. The editor uses it before inserting atomic elements or repeating a mask.

Use `layout.ReplaceLines(first, count, lines, revision)` to update an exclusively owned layout in place. It rewraps the replacement at the existing width. Finish all reads, including `TextRects` iteration, before editing. The rows returned by `Row` and `Rows` remain valid across edits.

`LayoutConfig.ReserveCaret` reserves an insertion row after a wrapped logical line whose final row fills the width. Carets, hit testing, selection and row measurement then share that projection; backward affinity cannot place an insertion caret outside its allocated columns. The default stays false, and unwrapped layouts ignore the option, so passive text gains no trailing rows.

Use `Layout.TextRects(selection, first, limit)` to paint only the selected text in the visible rows. It yields absolute rectangles up to the exclusive row limit, leaving horizontal clipping to the view. `Layout.Rects` includes hard newline markers and clips to the layout width.

`text.Row.Content` carries the line that was drawn; `SourceLine` is its optional one-based logical source number. `Offset` excludes decoration from copyable content while retaining its position. The caller of `Projector.Rows` owns the returned rows and spans, so a producer copies any spans that it reads again. Strings are immutable and can stay shared.

A renderer of growing content can keep its rows in a `persistent.Sequence` and implement `text.SequenceProjector`. Start the rows of a revision with `Keep` and append the changed ones. The sequence is shared storage, so nobody edits its rows. `text.SharedRows` counts the leading rows that two revisions hold in the same storage, even when a reader skipped the revisions between them. Transcript maps only the rows after that prefix. Equal rows that were built separately do not count as shared. Markdown snapshots and their prepared layouts use this contract.

Transcript endpoints additionally carry `BlockID`, prepared-content revision and a logical-projection fingerprint. Soft-wrap metadata from `text.Row.Joined` and `Gap` reconstructs copyable logical text while retaining its effective atom boundaries. The fingerprint ignores appearance but distinguishes equal text with different atom geometry. A width-dependent renderer that changes this logical projection invalidates old selection coordinates with `ErrStaleSelection`; the library does not invent a source map it does not possess.

## Reading and copying

Use `text.NormalizeOffset(s, at, affinity)` for a source string and `line.NormalizeOffset(at, affinity)` for styled display clusters. A backward offset inside a grapheme moves to its start. A forward offset moves to its end. `Selection.Set` and `Extend` align the endpoints before ordering them, so copying and highlighting agree even when the drag runs backward.

Use `Layout.Text` to copy a user selection. If you already have an ordered byte range over logical lines, `span.AppendText(&builder, lines)` appends those bytes verbatim, adding a newline between lines. It panics before writing for reversed or out-of-bounds ranges.

`Transcript.Layout().Hit` creates logical endpoints from displayed cells. Bind a range to its layout with `Selection.Set(layout, span)`, or drag with `Begin(point)` and `Extend(layout, point)`. Copy with `Selection.Text(layout)` and paint with `Selection.RectsIn(layout, from, to)` using absolute rows and an exclusive end. Both operations check every selected block's revision and logical projection, including blocks outside the viewport. Unselected changes leave the range usable. Non-text blocks keep their physical rows and contribute no copy text.

A reading anchor is a projection of content identity, logical position, viewport offset and the scroll owner's follow-end intent. Reflow derives a new offset from it; the anchor does not independently advance scroll state. A sticky header and its body use the same candidate content map.

An editor reports the actual changed byte interval to the session. Identical neighboring text cannot move the edit to a different location. Undo and redo use the corresponding inverse and forward intervals. A shared password mask constrains every writer, including Reset, and redacts every view’s semantic value. Each view still owns its own caret, selection and scrolling.

## Decoding bounded command output

`text.Decoder` retains the open logical line, rendition and partial escape syntax. Its zero value and `text.Decode` leave line admission unbounded. Applications consuming untrusted or long-running output can use `text.NewDecoder(text.DecoderConfig{MaxLineBytes: ..., MaxLineSpans: ...})`. Negative limits are rejected; zero disables that particular limit. `Base` remains the default for subsequent text and can change without rewriting previously accepted spans.

The decoder alone accounts for its retained line. The byte budget covers normalized printable UTF-8, each span's link target, and an active target not already represented by the last span. A target repeated in different spans is charged for each span. The span budget counts resolved style/link runs; equal consecutive runs merge across read boundaries. An OSC 8 target is checked before it is retained, even without visible text. Escape framing retains its own fixed scanner bound. A carriage return starts the open line over: the text after it replaces the line and its budget, as output that redraws a progress line expects. Erasing escapes are discarded, so replacing the whole line keeps a shorter redraw from showing the tail of a longer one. The return takes effect when that text arrives, so CRLF ends a line wherever a read splits it and a return at the end of the stream leaves its line. Other discarded controls neither create spans nor reset the line budget; only a completed newline transfers a line.

`Feed` and `Flush` both return `([]text.Line, error)`. Process every completed line returned by `Feed` before handling its error: an accepted completed prefix can precede an over-limit line in the same read. Admission checks happen before retaining excess data. The first refusal returns an error matching `text.ErrLineLimit`, preserves the accepted UTF-8 prefix in `Open`, discards the unread remainder, and makes later `Feed` calls return that failure until `Reset`.

At EOF, `Flush` converts incomplete UTF-8 with the same replacement and admission policy; incomplete escapes are discarded. Successful flushing transfers the final line once. A refusal leaves its prefix available through `Open` and returns the failure without transferring it as a completed line. Repeated flushing cannot erase that error or its visible prefix. `Reset` discards stream state and the failure while preserving the configured limits and current `Base`.

A decoder budget and a publisher budget protect different owners. The decoder bounds output still being revised; publication bounds completed content accepted for permanent output. An application must keep source cancellation separate from draining already accepted completed lines when an admission failure stops the producer.
