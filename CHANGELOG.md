# Changelog

## [Unreleased]

## [ui/v0.34.0] — 2026-12-13

The editor paints only visible selection rows. Frame preparation and pointer routing read the content version without building the full semantic value. In `BenchmarkEditorSelectedFrame/100000`, redrawing an 80×24 view of 100,000 selected lines took 13.4 µs per frame, down from 14.2 ms in v0.33.0. Allocations fell from 100,121 to 73 per frame. These are medians of seven runs on an Apple M4 with Go 1.27.3 and one logical CPU, excluding initial layout and terminal output.

`text.Layout.TextRects` yields the selected text cells in a range of visual rows. `text.Line.ExpandTabs` produces a single display row. Cursor movement and replacement on long lines reuse grapheme boundaries.

### Breaking API migration

#### ui

- Move `core/scene.Semantic.ContentID` and `core/scene.Semantic.ContentRevision` to `ElementConfig.Content`, returning `scene.ContentVersion{ID: id, Revision: revision}`. Frame preparation and pointer routing read only this version. Replace `core/scene.SemanticNode.ContentID` and `core/scene.SemanticNode.ContentRevision` in observers with `node.Content.ID` and `node.Content.Revision`.

## [extensions/ssh/v0.30.1] — 2026-12-13

The standalone SSH module now requires `golang.org/x/crypto` v0.60.0, matching the workspace. The SSH API and its minimum UI version are unchanged.
