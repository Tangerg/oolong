# Changelog

## [Unreleased]

The [standalone examples](examples/go.mod) depend on the UI fixes for completion, pixel resize events and image cleanup. The PNG viewer waits for usable cell dimensions, and both image viewers resize an existing placement without a second upload. The examples also use `StreamDocument.NeedsPreparation` and `StreamDocument.IsCurrent` so a display refresh reaches the renderer even after completion.

The agent and composer examples follow cursor movement inside a word and replace its suffix on acceptance. Indented slash text in the agent example is an ordinary prompt.

The reader, agent and streaming examples report refused output and keep preparing a retained body after the source ends. Resizing the terminal can let the pending output through.

Markdown streams share completed blocks with earlier snapshots. Appending text copies the unfinished block once and leaves earlier snapshots unchanged. The parser uses Goldmark v1.8.8.

The [SSH extension](extensions/ssh/go.mod) uses the UI frame delivery and terminal restoration contracts. The final frame and shutdown share a single result, so a failed channel write reaches the caller once. The module uses `golang.org/x/crypto` v0.62.0.

Markdown and SSH now require UI v0.40.0.

## [extensions/latex/v0.31.2] — 2026-12-20

LaTeX now spaces custom radical signs using their displayed text. A completely filtered sign or delimiter no longer adds empty rows to a formula. A fraction keeps space for its numerator and denominator. This release requires UI v0.40.0.

## [extensions/highlight/v0.28.1] — 2026-12-20

Highlight uses the same normalized line endings for language detection and tokenization. It builds styled rows from the source bytes and keeps custom text lexers active. The regular expression engine now uses `regexp2` v2.15.0. This release requires UI v0.40.0.
