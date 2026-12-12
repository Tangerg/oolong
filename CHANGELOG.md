# Changelog

## [Unreleased]

### Breaking API migration

#### ui

- Move `core/scene.Semantic.ContentID` and `core/scene.Semantic.ContentRevision` to `ElementConfig.Content`, returning `scene.ContentVersion{ID: id, Revision: revision}`. Frame preparation and pointer routing read only this version. Replace `core/scene.SemanticNode.ContentID` and `core/scene.SemanticNode.ContentRevision` in observers with `node.Content.ID` and `node.Content.Revision`.

## [extensions/markdown/v0.32.0] — 2026-12-08

Streaming Markdown reuses settled blocks, ended fence lines and settled list or quotation children. Quotation bars, tight-list spacing and ordered-list marker widths retain their displayed geometry. Requires ui v0.33.0.

### Breaking API migration

#### extensions/markdown

- `Look.RenderMath` is a `content.Renderer` and takes the earlier parameter too; Markdown always passes nil to it.
- The renderer from `Look.Renderer` keeps the blocks its earlier `Snapshot` had settled and renders only the rest, carrying that snapshot's layout forward. Streaming a 64 KiB reply in 64-byte chunks costs about 150 times less time and 100 times fewer allocated bytes. A fenced code block still open keeps its lines that have ended as well, so a 64 KiB code block streams about 120 times faster with 170 times fewer allocated bytes; once its closing line ends, the block is kept whole. A top-level list or quotation keeps its items or blocks before the one still being written, so a 64 KiB list or quotation streams about 60 to 110 times faster with about 90 to 110 times fewer allocated bytes, and an extension no longer renders the code in an item or block again once the next one has opened; an item that changes how all of them are drawn, by making the list loose or widening its numbers, draws them again. A document with a link reference definition is still rendered whole.

## [extensions/latex/v0.31.0] — 2026-12-08

Formula atoms use TeX spacing classes, including operators, relations, scripts and explicit spaces. Fractions and radicals align as one block, tall radicals keep their sign connected to the rule, and ASCII symbols retain readable glyphs. `latex.Glyphs.Vertical` customizes the tall radical stem; its empty value uses the selected glyph set.
