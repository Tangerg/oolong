# Changelog

## [Unreleased]

The [standalone examples](examples/go.mod) depend on the UI fixes for completion, pixel resize events and image cleanup. The PNG viewer waits for usable cell dimensions, and both image viewers resize an existing placement without a second upload. The examples also use `StreamDocument.NeedsPreparation` and `StreamDocument.IsCurrent` so a display refresh reaches the renderer even after completion.

The agent and composer examples follow cursor movement inside a word and replace its suffix on acceptance. Indented slash text in the agent example is an ordinary prompt.

The reader, agent and streaming examples report refused output and keep preparing a retained body after the source ends. Resizing the terminal can let the pending output through.

Highlight uses the same normalized line endings for language detection and tokenization. It builds styled rows from the source bytes and keeps custom text lexers active. The regular expression engine now uses `regexp2` v2.15.0.

LaTeX now spaces custom radical signs using their displayed text. A completely filtered sign or delimiter no longer adds empty rows to a formula. A fraction keeps space for its numerator and denominator.

Markdown streams share completed blocks with earlier snapshots. Appending text copies the unfinished block once and leaves earlier snapshots unchanged. The parser uses Goldmark v1.8.8.

The [SSH extension](extensions/ssh/go.mod) uses the UI frame delivery and terminal restoration contracts. The final frame and shutdown share a single result, so a failed channel write reaches the caller once. The module uses `golang.org/x/crypto` v0.62.0.

Highlight, LaTeX and Markdown require UI v0.38.0.

## [extensions/mermaid/v0.30.1] — 2026-12-20

Mermaid applies the same 64 KiB source limit to all UTF-8 diagrams. `Diagram.WritePNG` reports `io.ErrShortWrite` when a destination silently accepts only part of the image.

Sketch and Plot now use the same upstream revision as their cell rendering dependencies. Terminal rendering uses `github.com/charmbracelet/x/ansi` v0.12.1.

## [ui/v0.40.0] — 2026-12-20

Inline transcripts retry retained content after a width change. Read `Transcript.PublicationError()` for the current refusal and keep frame preparation active while a retained body can still need a new layout.

Transcript selections now align byte offsets to grapheme boundaries before ordering the endpoints. Copied text and highlighted cells agree when the two ends fall inside one character. `core/text.Layout.Caret` and `Hit` now treat a nil layout as empty. Invalid affinities still panic.

Use `text.NormalizeOffset` for a string or `line.NormalizeOffset` for displayed spans. `text.Range.AppendText` appends an ordered range of exact bytes from logical lines.

Plain text search reuses matching prefixes on repetitive input. A cancelled `base.Scan` reports the context cause even on a miss. Case-insensitive matches keep their original byte offsets.

### Breaking changes

#### ui

- Replace `base.(*Transcript).Block` with `transcript.Item(id).Body()`. Replace `base.(*Transcript).BlockAt` with `transcript.ItemAt(index)` and check for nil before calling `ID()`. A saved item retains its receipt after retirement. Use the committed layout’s `Block(id)` for the last displayed projection.
