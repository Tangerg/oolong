# Changelog

## [Unreleased]

Markdown checks the text occupying cells, including labels containing standalone zero-width clusters.

Updated the Go dependencies of the extensions, examples and tooling along with the pinned checkers, documentation tools, CI actions and xterm emulator.

## [ui/v0.35.0] — 2026-12-14

Updated `go-runewidth` to v0.0.33, `x/sys` to v0.51.0 and `x/term` to v0.49.0. Widths now account for spacing marks outside joined glyphs and omit invisible bidirectional controls. Use `Line.VisibleText` to read the text occupying cells.

Replace a range with one atomic element using `Editor.ReplaceElement`. Project captured editor content with `EditContent.Project`. Automatic completion tracks pending requests, rejects superseded results and lets a click accept a row. Filters publish changes to their matches and selection. `Filter.Reset` replaces the source and pattern in one notification.

`StreamDocument.Refresh` supports a new rendering of unchanged source, including after EOF. Use `DocumentChange.BodyRevision` for display caches and `PreparedRevision` for source progress. `Transcript.ClearCurrent` lets the next navigation step start in the visible window.

Calling `Dialog.Show` again starts a fresh presentation. Call it only when the input should address a new showing. Check the captured presentation before applying delayed results.

## [extensions/markdown/v0.32.1] — 2026-12-13

Markdown checks link labels using the same display text as the renderer. Updating `golang.org/x/net` to v0.64.0 fixes [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) in host name conversion. The Markdown API is unchanged. This release requires [UI v0.34.0](https://github.com/Tangerg/oolong/blob/ui/v0.34.0/CHANGELOG.md), which moves content identity to `scene.ElementConfig.Content`.
