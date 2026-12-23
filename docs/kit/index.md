---
title: Appearance and composition
description: Apply a theme or replace a skin without rebuilding behavior or action identity.
contentType: Conceptual
---

# Appearance and composition

Language: English | [简体中文](../zh/kit/index.md)

## A polished layer over behavior

Kit provides theme, glyph choices, passive content blocks and useful compound controls. It composes base controllers and scene groups; it does not own another focus router, selection model or semantic registry. This is the intended platform → Base UI → shadcn-style separation, expressed as ordinary versioned Go packages.

## Stable behavior parts

Construct interactive components with their explicit `Config` values. `Controller()` returns the actual behavior owner. `Element()` returns its scene attachment, or the compound component's scene group when it has several real parts. It does not create a fresh element on each call.

Keep live skins by pointer after construction. Their installed controller callbacks retain that appearance owner; copying the struct would separate its editable fields from the object actually measured and painted. These types state that they must not be copied, a contract checked by `go vet`. Construct another skin from its Config when an independent component is needed; passive content and immutable theme snapshots retain their ordinary value semantics.

Change retained appearance through owner commands: for example, `panel.SetFrame(next)`, `dialog.SetWhere(next)` and `editor.SetPrompt(next)`. Their getters return observations; changing a returned `Frame` cannot change the component. Setters enforce the same scene phase as behavior changes and invalidate presentation. Passive values such as `Box`, `Label` and `Image` keep ordinary value construction; install a changed value through its retaining owner's setter.

A custom skin can fill a base element's paint and measure slots before attachment. Slot changes while mounted are refused. Theme and glyph inputs affect appearance; they cannot decide which field is focused, which value is committed or which action is available.

A theme carries its glyphs, so a component that takes a theme takes both. `kit.Suited(ground, locale)` reads the two facts a terminal reports once: its colours, and whether its locale can show box-drawing characters. `Paragraph` and `Label` take styles instead of a theme; pass `theme.Glyphs.Ellipsis` to their `Ellipsis` field where a truncation marker is wanted. An empty marker truncates silently. Measurement and drawing use the same marker; changing a paragraph's marker also changes its layout-cache identity.

Fixed-cell furniture uses `kit.CellGlyph`: every `Border` edge and corner, the corresponding `Glyphs` fields, meter marks, slider and scrollbar furniture, and sparkline levels. Construct custom marks with `kit.NewCellGlyph(text)` and handle `kit.ErrInvalidCellGlyph`: a nonempty mark must be one printable grapheme occupying exactly one terminal column. The zero value omits a mark. Width validation belongs to this value, so the components compose it without repeating admission checks during drawing. Box measurement and painting therefore agree on the cell reserved for each edge; drawing content cannot erase part of a wider border glyph.

`Glyphs.Rule` is a measured string pattern for horizontal rules in tabs and pinned transcript headers. It may contain several columns or graphemes. `Tabs.SetNoRule(true)` removes the row under the labels; another pattern belongs to the theme or a scope override. `Glyphs.Horizontal` supplies only the single-cell horizontal border mark. `Glyphs.Spinner` is a string with one frame for each character. For a custom set, construct border marks with `NewCellGlyph` and use `CellGlyph.String()` when passing a validated mark to a text-based consumer. Other measured text, including the multi-column ASCII ellipsis, remains a string.

A `kit.Frame` holds the lines, labels and padding that a `Box` or a `Panel` puts around its content. Its `Border` chooses lines from the theme's glyphs: leave it nil for round corners, or set `kit.Glyphs.Square` or `kit.NoBorder`. The lines therefore follow a theme update while the panel is on screen. `EditorConfig.Prompt` chooses its text the same way, and `kit.Glyphs.Prompt` is the theme's marker followed by a space.

`kit.Dress(control, scope)` gives a base control its appearance, whether it is a list, a tree, a choice, a field or any other `base.Themed` control, and also while it is on screen. The control then draws with the theme and is drawn again when the theme changes. It keeps its element, its keys and its row painter, which reads the look from the view it receives. A form shares its look with its fields, and a field with its control, unless they have one of their own.

`NewDataTable` shows the items of a list in columns. A `kit.DataColumn` holds everything about one column: its `Title`, its width in `Size`, what an item reads as in `Text`, and how two items compare in `Compare`. Give it a `Cell` to draw something other than text, such as a progress bar. A press on a title sorts by its column, and another press reverses the order. `Controller()` returns the `base.List`, which keeps the items, the cursor and the order. The columns are laid out once for each frame. `layout.Measured` reads every row to find the widest cell, so prefer fixed or flexible widths for a long list.

A list of settings is a table whose columns have no titles, and then no heading row is drawn. Give it a column of names, a column of values, `Keys: base.DefaultSettingsKeys()` and `Actions: base.DefaultSettingsActions()`. The [dashboard example](https://github.com/Tangerg/oolong/tree/main/examples/dashboard) has a table of each kind. `kit.Table` draws rows alone, without a cursor or an order to choose, wherever a `grid.View` is at hand.

Replacing a paint slot keeps the controller's typed collection actions and revision-qualified item addresses. The row that shows an error is excluded from the rows a pointer can select, and semantic observation reads the same error. See [typed controller actions](../base/index.md#typed-collection-and-controller-actions).

Box title and footer placement derive their minimum width, available text width and aligned origin from one border-label inset. Corners and the adjacent border remain visible under truncation and alignment.

Every kit configuration over a base controller carries that controller's configuration in `Behavior`: `ButtonConfig`, `CompletionConfig`, `DataTableConfig`, `DialogConfig`, `EditorConfig`, `FormConfig`, `SliderConfig`, `TabsConfig` and `TranscriptConfig`. For example, `kit.SliderConfig{Behavior: base.SliderConfig{Minimum: 0, Maximum: 100}, Scope: scope}` defines the value range once, in the controller configuration; the kit adds only appearance and pure formatting. A `Behavior` field naming an appearance slot the skin fills, such as `FormConfig.Behavior.Look`, must stay unset, and the constructor panics if it is supplied.

`NewPicker` lays out a `base.Picker`: a one-line search field, the list of what it finds and an optional `Footer` row. Configure the list in `PickerConfig.List`, whose `Act` takes the item a reader picks. The footer is drawn again after every search, so it can count the matches or say that they are still being looked up. Put keys of the application's own, such as one that leaves, around the picker with `base.NewShortcuts`.

`NewCompletion` shows the candidates of a `base.Completion` in a popup over your `Content`. The popup opens below the editor it completes, wherever the editor is in the content, or above it where there is more room. It covers what is there and never moves it, so pass the whole page as `Content`: the popup has only that much room. While it is open, its keys are asked before those of the editor, and `Hints` names them below the candidates.

To place a popup of your own beside an element, give its group a `Layout` and read `space.Area(element)`, which is where the frame being painted shows that element. Put the popup after what it belongs to in an overlay group, because an element is found only once it has been painted.

`DiffCode` renders `DiffRow` values with old and new line numbers and optional note rows. Copy and search use the same rendered rows.

## Command palette

A command palette is a picker over the registry of commands. Set `Text: base.Candidate.DisplayLabel` and `Row: base.PaintCandidate` on its list, and let `PickerConfig.Source` deliver `base.Matches[base.Candidate]{Items: rows}`, where `rows := commands.Candidates(query, func(cmd base.Command) string { return cmd.Title })` includes the title in the search. The rows keep the order of the registry and pick out what matched in the name and in the title, as those of a completion do. Say in the `Footer` that nothing was found. A match stays highlighted if you decorate the name with `rows[i] = rows[i].WithPrefix("/")`.

## Theme ownership

Every live skin takes its theme from one `Scope` field. A theme is the style of each role and the glyphs of the furniture, so the two always change together. Create `kit.NewThemeOwner(initial)` for a live application theme, pass `owner.Scope()` through component Config values, and call `owner.Set(next)` on the UI owner turn. The owner invalidates attached consumers without rebuilding their elements or controllers. `scope.With(kit.ThemeOverride{...})` creates an immutable branch, for a subtree or a single component; it may replace one style or the glyphs. Resolution is application → ancestor scopes → local scope. A fixed theme is `theme.Scope()`, the scope of a private owner nobody else can change; a nil `Scope` keeps terminal default colours and draws with `kit.ASCII()`, which every terminal can show.

Override fields are pointers so an explicit zero style can restore terminal defaults; constructors copy those pointed-to values. Theme updates are refused during presentation or a pending frame, preserving the same purity boundary as controller mutations.

Terminal-fitted neutral roles use named contrast policies. Selection, added-content and removed-content contrast remain separate semantic policies even when their current ratios match; context and divider derive from their corresponding muted and border roles.

## Transcript example

`kit.NewTranscript(TranscriptConfig{Behavior: base.TranscriptConfig{Publisher: publisher}})` returns a skin and panics for a configuration `base.TranscriptConfig.Validate` refuses; validate settings read from outside the program first. Add source documents through `skin.Controller().AddDocument(document)`, then attach `skin.Element()`. The controller owns reading, selection, sticky headers and retention. Kit adds visual selection, match decoration and pinned-header appearance from the same candidate layout. A paint slot that decorates the transcript calls `skin.Draw(frame)` and draws over the window it returns.

A dialog with `DialogConfig.Fit` sizes its panel to its content at the placed width, up to `Where.Height` or the available space, and follows the content as it grows or shrinks, so a form need not reserve rows for validation messages that may never appear. A panel whose content holds the keyboard draws its border in the theme's `Accent`, so the region that receives keys is the one that is marked. Place passive content in a scene with `scene.NewElement(scene.Passive(content))`, adding a `Key` to the configuration when automation must find it.

A status or header row that keeps a count, duration or state readable is a `kit.Split`: its `Start` truncates with the ellipsis and its `End` stays whole against the right edge, or disappears when the row cannot hold both.

Compose entries from passive blocks with `kit.Stack`, `kit.Indent`, `kit.Gap`, `kit.Label`, `kit.Framed` and `kit.Disclosure`. Each keeps its text projection on the rows and columns where it draws, so a composed entry copies, selects and searches as it is shown; a part that projects no text keeps blank rows. A `kit.Entry` labels any of them: its `Body` may be a paragraph, a rendered document or a diff. `kit.Framed` puts a body inside a `kit.Box` as one block, and `kit.Disclosure` is a summary whose marker says whether there are details and whether they are shown; its owner decides when it is open.

A base control with an intrinsic width reports it when measured across, so a panel around a `base.Completion` measures the widest candidate plus its own frame. Size a popup from `panel.Element().Measure(layout.Across, height)`, where height is the room it may take, rather than adding the frame to `Completion.Width` by hand.

The renderer never retires content because it scrolled away, and a theme never finalizes a stream. See the tested [streaming example](https://github.com/Tangerg/oolong/tree/main/examples/streaming) and [streaming guide](../guides/streaming.md).
