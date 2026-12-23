---
title: Render rich content
description: Keep format implementations optional and prepare passive results before painting.
contentType: How-to
---

# Render rich content

Language: English | [简体中文](../zh/guides/content.md)

## Choose syntax explicitly

Run `go run ./examples/content`; the [content example](https://github.com/Tangerg/oolong/tree/main/examples/content) composes independent Markdown, highlighting and mathematics renderers. `core/content.Registry` dispatches an explicit format to a registered renderer. It never guesses syntax from incoming text.

A renderer consumes context, a complete source string and the caller's earlier result for the same content, returning a passive `grid.Drawable` and an error. A one-shot render, such as `Registry.Render`, passes nil; a renderer that keeps nothing ignores it. Useful content may accompany an error. The application decides whether a failed preparation is displayed as partial content; ignoring the error would erase a real failure fact.

## Prepare complete snapshots

`look.Renderer()` captures its appearance and returns a neutral `content.Renderer`. Set `Look.Glyphs` from `markdown.GlyphsFor(locale)` with the locale the host reports, as `latex.GlyphsFor` does for formulas: an explicit non-UTF locale receives ASCII marks. A preparation keeps the blocks its earlier result had settled and renders the rest, as [Stream bounded content](streaming.md) describes. The returned document view can be drawn and reflowed, but it does not expose semantic setters that could revise an accepted result.

`preparation.Queue` runs `SourceSnapshot.Prepare` on a worker, and an application can do the same with `program.Work[content.Prepared]`. `StreamDocument.Accept` validates the originating identity, revision and EOF state. A late worker cannot replace newer content. Custom renderers must transfer read-only semantic results; layout caches do not authorize source mutation.

## Compose optional renderers

Markdown parsing accepts at most 256 simultaneously open blocks, including paragraphs and list items. Goldmark owns that structure; exceeding the bound returns `ErrBlockNestingLimit` before further nesting or recursive block traversal. Fenced code containing quote markers is still literal content. This is a block nesting budget, not a general bound on inline syntax or all parsing cost. A rejected parse returns no drawable, and a finalized `StreamDocument` reports `Failed` with the preparation error.

Markdown links admit only `http`, `https` and `mailto` destinations. Address-like labels must identify the same canonical web host or complete mailbox recipient set as the target. Validation consumes the text renderer's visible projection, so discarded controls cannot disguise the address being judged. A differing or ambiguous label loses its hidden click destination and exposes the actual target even when `Look.Target` has its zero style.

Markdown tables prepare cells and configured rule patterns as independent text fields before measuring them. Edge combining and prepend characters receive a space base that retains their style and link, so padding and separators keep their own columns. Column allocation reserves the widest indivisible grapheme as well as the readable floor; when those minimums cannot fit together, the table uses its record layout without discarding cell content.

Assign `look.RenderCode` to render a fence from its language and source. Assign `look.RenderMath` to render display math from its source. Both callbacks receive the document's context. A nil callback or an explicit `markdown.ErrUnhandled` displays the source. A peer error carries the block location and any readable result. Cancellation between blocks stops further callbacks and returns the cause. The [content example](https://github.com/Tangerg/oolong/tree/main/examples/content) passes that context to its configured peer registry.

`latex.Render` accepts a bounded expression body, without math delimiters or document commands. Its parser owns the supported command arguments, scripts and grouping, and returns every unsupported-input diagnostic through `Formula.Err`. Rendering writes neither stdout nor stderr. Ordinary mathematical text such as `08`, `1e`, `0x` and quote characters follows the expression grammar, without Go literal interpretation. Literal atoms retain display graphemes, so joined emoji and combining marks have the same geometry during layout and drawing. Math whitespace is ignored; text-style arguments preserve ordinary whitespace. Space between atoms follows TeX's atom classes, with each of its thin, medium and thick spaces taking one column: `\sin x` keeps the operator apart from its operand, a minus sign without a left operand stays against its operand, and scripts drop the spaces TeX reserves for unscripted lists. An ASCII spelling such as `alpha` keeps a column from an adjacent letter. A percent comment consumes its line ending in every mode. This is a terminal expression subset, not a TeX document engine.

Text arguments, including `\texttt`, preserve literal punctuation: `\texttt{file-name.txt}` renders `file-name.txt`. They still parse groups, escaped characters, comments and nested supported commands; `\texttt` is not verbatim input. Raw `^` or `_` inside a text argument returns an error and preserves the source; use `\_` for a literal underscore or an explicit mathematical argument for a script. A mathematical font command selects mathematics for its argument; returning from it restores the surrounding text context. `\operatorname` retains mathematical spacing and scripts while `* - / : ' .` have their text meaning. Ordinary spaces in operator names follow mathematical rules; write `\operatorname{lim\ sup}` for an explicit space. A mathematical font nested inside an operator retains that operator's punctuation context.

These modes intentionally replace the earlier whitespace-only distinction. Existing callers must escape text underscores, put scripts in mathematical arguments, and make spaces in operator names explicit. Text comments no longer introduce a space at their discarded line ending. [LaTeX text and mathematical fonts](https://www.latex-project.org/help/documentation/usrguide-historic.pdf) · [AMS operator names](https://www.latex-project.org/help/documentation/amsldoc.pdf) · [TeX comment scanning, sections 347 and 350](https://ctan.math.illinois.edu/info/knuth-pdf/tex/tex.pdf)

Mathematical syntax atoms keep their independent cell placement through explicit `text.Line` boundaries. In `👩{‍💻}^2`, the woman and laptop occupy separate two-column atoms and the superscript follows the grouped laptop; a complete `👩‍💻` within one atom remains one joined grapheme. `Formula.Source` retains the original expression, while `Rows` preserves the rendered atom geometry. Serializing those rows with `Line.String()` supplies copyable text without promising to retain that geometry. Named operators such as `\exp` share the same grammar; they do not require a braced argument or consume a following script as an argument.

For custom `latex.Glyphs`, spacing follows the displayed sign. If a radical reads `sqrt` after control characters are removed, it keeps its space after a preceding letter. A sign or delimiter that disappears during filtering cannot add a blank row to an empty script. A fraction still reserves space for both arguments, even when one is empty.

Native terminal images remain live resources. Capturing their cell rectangle is not a permanent image publication protocol: `grid.Capture` refuses native painters with `errors.ErrUnsupported`. Applications may select a textual final representation explicitly.

For synchronous rendering, `doc, err := markdown.Render(ctx, source, look)` returns the same immutable snapshot type as the registered renderer. Call `doc.Draw(view)` to paint it.

Capture `prepare := look.Incremental()` once. Call `prepare(ctx, source, nil)` initially and pass the previous `*markdown.Snapshot` on later calls. An extension failure can return both a readable snapshot and an error. Return that error alongside any decorated body so a stream document records the partial result.

Each returned list-item `Block` retains its children and marker together. A zero-height extension does not consume the marker; it appears beside the first visible child at the current width. An entirely invisible item still occupies one marker row. A nested `ExtensionError.Block` indexes the containing block in `doc.Blocks()`. `Rows` preserves the marker's column offset without adding list furniture to searchable or copied text.

For delayed extension content, take `children := snapshot.Embedded()` and replace the completed occurrences in source order, including those in nested lists. `snapshot.WithEmbedded(children)` creates a new presentation without parsing the source again. Keep the original snapshot for incremental rendering. Earlier frames retain their own layout.

## Preview and export a Mermaid diagram

Parse the complete source with `mermaid.Parse(source, mermaid.Config{})`. Call `diagram.Text(columns)` for Unicode lines, `diagram.SVG()` for a standalone vector, or `diagram.WritePNG(w)` for a transparent image. Calls share the parsed model. SVG export and PNG encoding share its vector layout. Set `Config.Theme` to a named Sketch palette when drawing for a light or dark terminal. Source links and external images are disabled in exports.

The source limit is 64 KiB of UTF-8, including comments. Flowcharts may have up to 500 edges. Both limits return a `*sketch.Error` with `CodeLimit`. If the drawing exceeds 16 million pixels, `WritePNG` returns `raster.ErrTooLarge` and the SVG remains available. A short write without an error from the destination returns `io.ErrShortWrite`.

Run `go run ./examples/mermaid`. A terminal with live Kitty graphics and known cell dimensions receives a PNG. Other terminals receive a character drawing fitted to their width. An explicit non-UTF locale shows source and keeps both exports available. Press **t** to read the labels as text on a graphics terminal, **c** to copy source, **o** to open the SVG, **p** to copy its path, or **n** to export a PNG and copy its path. Exported files survive exit.

Prepare output on a scoped worker. Closing the scope revokes delivery. A Sketch parse, layout or raster operation already running returns synchronously. The example bounds concurrent previews and waits for workers and accepted image uploads at shutdown.

Sketch follows Pele 1.13.0. Its vector layout measures wide characters and its text output retains Chinese labels. SVG viewers use their own fonts. The embedded PNG fonts lack CJK glyphs and draw boxes for them. Use text or SVG for those labels. Sketch supplies the diagram syntax, layout and named themes. [Sketch source and compatibility notes](https://github.com/Gaurav-Gosain/tuios/tree/c593cfbd7425a0e67ea47f8bd4ef570a6e889103/sketch)

## Keep copying honest

Rendered rows supply their `text.Line` projection through `text.Row.Content`, alongside soft-wrap metadata and an optional one-based `SourceLine`. Explicit grapheme boundaries survive wrapping, copying a row snapshot, selection and search geometry. `Line.String()` supplies copy or match bytes without claiming to serialize those boundaries. This supports logical copying and reflow without claiming a general Markdown source map. Format diagnostics belong to preparation, and no parser, network operation or external renderer runs from `Paint` or `HeightForWidth`.

Each snapshot owns its width cache. Assigning a newly rendered snapshot lets readers finish with the one they already hold. A layout whose combined child heights and separator rows cannot fit in an int is refused before it can replace a valid cached layout. Embedded content retains its own concurrency contract.
