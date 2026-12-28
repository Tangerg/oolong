# Changelog

## [Unreleased]

The [standalone examples](examples/go.mod) depend on the UI fixes for completion, pixel resize events and image cleanup. The PNG viewer waits for usable cell dimensions, and both image viewers resize an existing placement without a second upload. The examples also use `StreamDocument.NeedsPreparation` and `StreamDocument.IsCurrent` so a display refresh reaches the renderer even after completion.

The agent and composer examples follow cursor movement inside a word and replace its suffix on acceptance. Indented slash text in the agent example is an ordinary prompt.

In the standalone examples, a streamed Markdown table keeps the number in a header such as `2. item` when the separator arrives in chunks. Growing tables can reuse unchanged display rows.

The reader, agent and streaming examples report refused output and keep preparing a retained body after the source ends. Resizing the terminal can let the pending output through.

## [extensions/markdown/v0.36.3] — 2026-12-28

Markdown now requires UI v0.48.0. If your application is still on UI v0.47.0, read the breaking changes of v0.48.0 before you upgrade.

The API and behavior of Markdown have not changed.

## [extensions/highlight/v0.28.6] — 2026-12-28

Highlight now requires UI v0.48.0. If your application is still on UI v0.47.0, read the breaking changes of v0.48.0 before you upgrade.

The API and behavior of Highlight have not changed.

## [extensions/latex/v0.31.8] — 2026-12-28

LaTeX now requires UI v0.48.0. If your application is still on UI v0.47.0, read the breaking changes of v0.48.0 before you upgrade.

The API and behavior of LaTeX have not changed.

## [extensions/ssh/v0.30.7] — 2026-12-28

SSH now requires UI v0.48.0. If your application is still on UI v0.47.0, read the breaking changes of v0.48.0 before you upgrade.

The API and behavior of SSH have not changed.

## [ui/v0.48.0] — 2026-12-28

All names use American spelling, as the standard library does.

`core/term.Open` and `core/term.OpenOn` return an error if they cannot clear the deadline of their first write. They used to go on, and later writes could fail because of it.

### Breaking changes

#### ui

- `core/program.TaskCancelled` is now `core/program.TaskCanceled`, and its `String` is `canceled`.
- `base.SubmissionCancelled` is now `base.SubmissionCanceled`, and its `String` is `canceled`. `base.SubmissionOutcome.Cancelled` is now `base.SubmissionOutcome.Canceled`, and `base.ErrNotCancellable` is `base.ErrNotCancelable`.

## [extensions/markdown/v0.36.2] — 2026-12-25

Markdown now requires UI v0.47.0. If your application is still on UI v0.44.0, read the breaking changes of v0.45.0, v0.46.0 and v0.47.0 before you upgrade.

The API and behavior of Markdown have not changed.

## [extensions/highlight/v0.28.5] — 2026-12-25

Highlight now requires UI v0.47.0. If your application is still on UI v0.44.0, read the breaking changes of v0.45.0, v0.46.0 and v0.47.0 before you upgrade.

The API and behavior of Highlight have not changed. Its library for regular expressions is updated.

## [extensions/latex/v0.31.7] — 2026-12-25

LaTeX now requires UI v0.47.0. If your application is still on UI v0.44.0, read the breaking changes of v0.45.0, v0.46.0 and v0.47.0 before you upgrade.

The API and behavior of LaTeX have not changed.

## [extensions/mermaid/v0.30.4] — 2026-12-25

Mermaid now uses the current revision of Sketch. Its API and the diagrams it draws have not changed.

## [extensions/ssh/v0.30.6] — 2026-12-25

SSH now requires UI v0.47.0. If your application is still on UI v0.44.0, read the breaking changes of v0.45.0, v0.46.0 and v0.47.0 before you upgrade.

The API and behavior of SSH have not changed.

## [ui/v0.47.0] — 2026-12-25

A click, a drag or a turn of the wheel is no longer lost because your application was preparing or writing a frame when it arrived. It goes to what the terminal showed at that moment. With a part of the screen changing all the time, one click in twenty used to be lost, and two drags in five broke off.

While a frame is written, the terminal may show it or the one before. A click then reaches a control if both frames have it at the same place with the same content.

A change somewhere else in the same control no longer costs you a click, a drag or a turn of the wheel either. What counts is the row, the option or the text under the pointer. With a refresh every 50 ms, a list or a transcript used to lose one click in four, and a transcript nearly every selection by dragging. A click also reaches what you pressed if that moves away before you let go, as long as the pointer rests.

A list or a tree whose items are replaced while someone uses it needs a `Key`. Nothing else tells which of the new items is the old one, so without it each `SetItems` still ends a click, a drag and a waiting key sequence. The options of a `Select` or a `MultiSelect` are known by their value.

In a transcript you can click, double click and select text while other blocks change. A click on a block that is changing is reported as well, but its text can be selected only once it stays the same. An editor whose text has just changed takes the focus with a click, and leaves the cursor where it is.

An element of your own that shows several parts and sets `ElementConfig.Content` still loses its clicks to any change. Leave `Content` out there, and ask `Event.Read` for the part under the pointer.

The library that measures characters is updated. Every character is as wide as before.

### Breaking changes

#### ui

- `core/scene.Event.Read` takes a question about the staged value and returns the answer: `event.Read(&layout, func(l Layout) int { return l.RowAt(y) })`. It used to return the value itself. A pointer that arrives during a write has an answer only if the old and the new frame give the same one, so ask for what decides and not for the whole value.
- `core/term.FrameSink.WrittenAt` and `core/term.(*Writer).WrittenAt` return `written`, `begun` and `known`: every frame up to `written` was complete at that time, and nothing after `begun` had been started. During a write they differ, where the method used to report false. The function you pass to `core/scene.(*Root).CaptureInput` returns the same.
- `core/scene.(*Root).CapturePresentedInput` accepts a pointer while a frame is being prepared.
- `core/scene.Event` and `core/scene.CapturedInput` can no longer be compared with `==`.
- A drag goes on if nobody can tell where its control was when a report arrived. That report used to cancel it. A release like that still does.
- As long as a captured pointer rests on the cell it pressed, its handler gets the position and the frame of the press. Both used to follow what had moved under the pointer since.
- `core/scene.SemanticNode.Content` is now `core/scene.Semantic.Content`, and an element reports it from `ElementConfig.Semantics`. `ElementConfig.Content` only decides which hits are still good, and observers no longer see it. If you set it for actions that name a version, return the same value from `Semantics`.
- `base.TranscriptGesture` has a new field `Changed`. A click on a block that has changed since it was pressed used to be dropped and is now reported with it. Check it before you use `Row` to look something up in the block.
- A `base.Editor` consumes a press on its text even if the text has changed since it was drawn. The press used to go on to the elements around it.
- A selection started with `base.Selection.Begin` that nothing has extended ends when the button is released. It used to stay as an empty range.
- A waiting key sequence in a `base.List`, `base.Tree`, `base.Select` or `base.MultiSelect` goes on if new rows leave the cursor on the same item. Every such change used to end it.
- `PresentedCurrent` and `Hit` of the same controls find the item that was on the screen, wherever its row is now. They used to report false once the rows had changed.
- `base.RowsConfig.Key` also runs for every visible row while a frame is drawn. It has to be pure, as before.

## [ui/v0.46.0] — 2026-12-24

The list of a picker with a `Source` shows only what was found for its present query. Your application could write other items into it with `SetItems`, for example after its data had changed. Enter, a click or an assistive client could then pick an item that the query had not found.

A picker drops its matches as soon as its query changes, even while it is off the screen. It used to keep them until it came back, and to accept an answer for the old text.

### Breaking changes

#### ui

- `base.List.SetItems` panics for the list of a `base.Picker` with a `Source`, before anything changes. Let `Source` deliver the new items and call `base.Picker.Refresh`. The list is then empty until they arrive, and the cursor starts at the first row. Items to show before the first search belong in the `base.ListConfig`. Without a `Source`, and for a list outside a picker, `SetItems` works as before.
- An edit made while a `base.Picker` with a `Source` is off the screen empties its list. Read the matches you still need before you change the query.
- `base.NewPicker` panics for a list that is in another picker already. Create one for each picker.

## [ui/v0.45.0] — 2026-12-24

A picker never offers the matches of the query before while it looks up the next one. If its `Source` changed the sort order of the list, the old rows used to stay, and Enter could pick one of them.

Candidates offered without a `CurrentToken` stay closed once the text, the cursor or the selection of the editor has changed. They used to open again when the cursor came back to where it was, and Tab then accepted one.

### Breaking changes

#### ui

- A `base.EditTarget` stays ended after a movement, even if the cursor and the selection are back where they were. A `base.Editor.Paste` whose text arrives after such a movement inserts nothing and reports `base.ErrPasteStale`. It used to insert the text.
- The list of a `base.Picker` is already empty when its `Source` runs. A `Source` that reads the rows found for the query before has to keep them itself.

## [extensions/markdown/v0.36.1] — 2026-12-24

Markdown now requires UI v0.44.0. If your application is still on UI v0.42.0, read the breaking changes of v0.43.0 and v0.44.0 before you upgrade.

The API and behavior of Markdown have not changed. Its Go documentation is shorter and says only what names and signatures do not.

## [extensions/highlight/v0.28.4] — 2026-12-24

Highlight now requires UI v0.44.0. If your application is still on UI v0.41, read the breaking changes of v0.42.0, v0.43.0 and v0.44.0 before you upgrade.

The API and behavior of Highlight have not changed. Its Go documentation is shorter and says only what names and signatures do not.

## [extensions/latex/v0.31.6] — 2026-12-24

LaTeX now requires UI v0.44.0. If your application is still on UI v0.42.0, read the breaking changes of v0.43.0 and v0.44.0 before you upgrade.

The API and behavior of LaTeX have not changed. Its Go documentation is shorter and says only what names and signatures do not.

## [extensions/mermaid/v0.30.3] — 2026-12-24

The Go documentation of Mermaid is shorter and says only what names and signatures do not. Its API and behavior have not changed.

## [extensions/ssh/v0.30.5] — 2026-12-24

SSH now requires UI v0.44.0. If your application is still on UI v0.41, read the breaking changes of v0.42.0, v0.43.0 and v0.44.0 before you upgrade.

The API and behavior of SSH have not changed. Its Go documentation is shorter and says only what names and signatures do not.

## [ui/v0.44.0] — 2026-12-24

Candidates handed to a completion with `Offer` close when the focus leaves the editor. Without a `CurrentToken` they used to stay, take the keys typed in another editor and change the text of the first one. They also close now when you type on or move the cursor.

A picker shows the matches of the text its query starts with. It used to show every item until the first edit, so Enter could pick one that did not match.

A completion or a picker that has left the screen no longer looks anything up by itself. A change of the document it shared with other editors used to start a search, and the document kept it in memory. When it comes back it looks up what it has missed.

A picker whose search panics no longer shows the matches of the query before.

Going back to a width at which a layout failed tries again. `preparation.Queue` used to repeat the old error, and kept the content that had failed in memory.

`Snapshot.Candidate` refuses a value that another root has staged. That root could still abort its frame, and the value would then have been in force only where it had been read.

A control that has left the screen is no longer kept in memory by the last frames that showed it.

`Ground` of a zero `grid.View` returns unknown colors. It used to crash.

`Attached` in `scene.ElementConfig` reports that an element has come into a scene, as `Detached` reports that it has left.

Reversing the sort of a list no longer sorts it again. For 10,000 rows this takes about 40 µs. It used to take 1.3 ms if the items came in random order.

### Breaking changes

#### ui

- `base.List.SetPattern` and `base.List.Reset` panic for the list of a `base.Picker`, whose pattern follows the query. Change the query, or call `SetItems`.
- Without a `CurrentToken`, what `base.Completion.Offer` opens closes when the text, the cursor or the selection of the `Editor` changes. Offer again after the change, or set `CurrentToken` to keep an offer for as long as its token stays the same.
- `base.Completion.Refresh` leaves a token alone that came from accepting a candidate, as it does one the user has dismissed.

## [ui/v0.43.0] — 2026-12-23

`preparation.Queue` keeps rendering and wrapping off the UI goroutine. Call `Prepare` after each change of a streamed document, and ask `Ready` before each frame. It renders what arrived in between once, lays a transcript out again after a resize, and publishes what was only waiting for its layout. The document reports a rendering that failed or could not start. The examples used to carry this queue themselves, where your application could not import it.

`transcript.Bodies()` lists what a transcript retains.

`Transcript.RevealBlock` shows the item it was asked for even if the window narrows or an item above it grows before the next frame. It used to scroll to the rows the item had before. It works before the first frame too, and no longer measures the transcript: on 1,000 items a request takes 77 ns instead of 16 µs.

A match shown by `Transcript.RevealMatch` stays in view while other items change. `Transcript.SelectMatch` no longer cancels a scroll that is still waiting for its frame.

A key that is bound alone and also starts a longer sequence, such as `j` and `j k`, answers every press. In a settings list, pressing it again used to settle the first press and lose the second. A sequence that is still waiting now ends when the cursor leaves the row it was typed on, in every list and even if the cursor comes back.

Right after a resize, a page key moves by the rows on screen and an arrow key moves through wrapped text by its rows. Until the next frame they used to move by one item and by one whole line.

`base.FocusNext` and `base.FocusPrev` work in the key map of every control. Most controls ignored them.

Bind the actions of your application with `base.NewShortcuts`, around the part of the screen they apply to. They can be sequences of several keys, and quitting keeps working behind an open dialog. A help row names the keys of several parts when you give it `kit.KeySources`.

The keys of a sequence stay together. When a form, a dialog, tabs or a viewport had a binding such as `ctrl+x s`, an editor inside it used to type the `s`.

A shortcut inside a dialog waits until the dialog is on the screen. A key typed at what was there before could reach it.

`base.NewLookup` passes on only the answer to the latest question. Completions and pickers look things up with it, and so can a preview or a search of your own. The context of a question ends with it, so work that nobody waits for any more can stop.

`kit.NewCompletion` shows the candidates of a completion in a popup beside the editor, wherever that is on the page. The popup follows a theme change. Before, you had to build one from the code of the examples.

Name the `Editor` in `base.CompletionConfig`, and accepting a candidate replaces the token there. The candidates close when the focus leaves the editor. They used to keep taking its keys.

A `Layout` can place a popup of yours beside any element: `space.Area(element)` is where the frame being painted shows it.

A picker shows below its matches why a search failed. It used to stay silent unless your application asked. Home and End move through the text you typed, and a button beside it keeps the Enter pressed on it.

A theme now carries the glyphs of borders, markers and bars along with its colours. A theme change reaches both in every live component, and a component can no longer be drawn with colours from one place and glyphs from another. `kit.Dress` gives any list, tree or field its theme.

`base.List` narrows its rows by a pattern, sorts them by a column and puts actions in them, all at once if you like. `ClearSort` brings back the order the items came in, where it used to leave the rows sorted.

`kit.NewDataTable` shows a list in columns. Say what each column is called, how wide it is, what it shows and how it compares two items. A press on a title sorts by it, the titles stay while the rows scroll, and the cursor and the selection are those of the list.

Give the items of a list or a tree a `Key`, and a refresh keeps the cursor and the open branches on the same items. When an item was inserted before an open branch, a tree used to open the item that took its place and move the cursor there.

A click on an option of a multi-select takes it or gives it back, as the space bar does. A click or Enter on an item of a tree reaches your `Act` callback, and a click on the mark of a branch opens or closes it.

Any control can be a field of a form now, including a slider, a list, a tree and an editor of several lines. `base.NewField` puts a label above it and a row for a problem below it, and checks the answer. A form with a theme shares it with everything inside.

Several controls can show and change one value. Give them the same `base.Value` as their `Owner`, and a change made through one of them, or by your own code, has reached all of them before anyone hears of it. The value can refuse a request or take its time over it.

Options can stand side by side: set `Axis: layout.Across` on a `base.Select` or a `base.MultiSelect`. They take another line when they no longer fit.

A control in a form shows its own trouble, such as a failed paste, on a row of its own. It used to share one with the reason the answer was refused.

A click on a tab opens it when the button is released, so a press can still be taken back by moving away.

Reversing the sort of a list allocates 80% less. For 10,000 rows it takes half the time if the items come in the order of the column, and more than three times as long if they do not. Opening a branch of a small tree takes a quarter of the time. A settings page allocates 60% less per frame, and a tree 40% less.

### Breaking changes

#### ui

- Build every controller with its constructor. The zero value of `base.Editor`, `base.List`, `base.Completion` and the other controls is no longer ready to use.
- Each control has one `Bindings()` for its keys. Write `Bindings().Map()` for `Keys()`, `Bindings().SetMap(keys)` for `SetKeys(keys)`, and `Bindings().Keys(action)` for `KeysFor(action)`. Pass `control.Bindings()` to `kit.Help` in place of `kit.KeysFunc`, which is removed. These methods are gone, along with those of `base.Select` and `base.MultiSelect`: `base.(*Completion).Keys`, `base.(*Completion).KeysFor`, `base.(*Completion).SetKeys`, `base.(*Editor).Keys`, `base.(*Editor).KeysFor`, `base.(*Editor).SetKeys`, `base.(*Form).Keys`, `base.(*Form).KeysFor`, `base.(*Form).SetKeys`, `base.(*Slider).Keys`, `base.(*Slider).KeysFor`, `base.(*Slider).SetKeys`, `base.(*Tabs).Keys`, `base.(*Tabs).KeysFor`, `base.(*Tabs).SetKeys`, `base.(*Transcript).KeysFor`, `base.(*Tree[T]).Keys`, `base.(*Tree[T]).KeysFor`, `base.(*Tree[T]).SetKeys`, `base.(*Viewport).Keys`, `base.(*Viewport).KeysFor`, `base.(*Viewport).SetKeys`, `base.(*rows[T]).Keys, method set of *List`, `base.(*rows[T]).KeysFor, method set of *List` and `base.(*rows[T]).SetKeys, method set of *List`.
- A control receives input from its scene alone. To pass a key to a control that does not have the focus, call `Bindings().Handle(key)`, or set its `Bindings().Answer` on an element around both. Deliver pointer reports and pastes to the root, or call `Insert` on an editor. These methods are gone, along with those of `base.Select` and `base.MultiSelect`: `base.(*Completion).Handle`, `base.(*Editor).Handle`, `base.(*Slider).Handle`, `base.(*Transcript).Handle`, `base.(*Tree[T]).Handle`, `base.(*Viewport).Handle` and `base.(*rows[T]).Handle, method set of *List`.
- `core/keymap.(*Map).ActionFor` is gone. It looked at one key and never found the action of a longer sequence. Put your actions in `base.NewShortcuts`, or match keys with a `keymap.Matcher`. `Matcher.Handle` now reports the last key of a sequence as handled even if the callback declines the action.
- `base.DialogConfig.Preview` is gone. Put `base.NewShortcuts` around the content of the dialog.
- The keys worth naming under an editor belong to the application, so `kit.EditorConfig.Hints`, `kit.(*Editor).Hints` and `kit.(*Editor).SetHints` are gone. Put a `kit.Help` in the row below.
- `base.(*Pointer).Handle` takes the `scene.Event` that its element received, so a press is checked against the frame the user saw. A control that accepts a button other than the left one captures that press itself.
- `Element().Focused()` replaces `base.(*Slider).Focused`, `base.(*Tree[T]).Focused` and `base.(*rows[T]).Focused, method set of *List`.
- `base.List` does the work of three controls that are gone: `base.Filter`, `base.Table` and `base.Settings`, with `base.FilterConfig`, `base.SettingsConfig`, `base.NewFilter`, `base.NewTable` and `base.NewSettings`. For a filter, set `Text` in the `ListConfig` and call `SetPattern`. For a table, set `SortColumns`. For a settings list, set `Keys` to `base.DefaultSettingsKeys()` and change the value in `Act`.
- `base.ListConfig` and `base.TreeConfig` embed a `base.RowsConfig`. `base.ListConfig.Items`, `base.ListConfig.Keys`, `base.ListConfig.Wrap`, `base.ListConfig.FollowSelection` and `base.TreeConfig.Keys` are written and read as before.
- `Key` names an item, where `base.ListConfig.Same` compared two of them. Two items with the same key panic.
- `Act` receives every action on an item, in place of `base.ListConfig.Activate` and `base.ListConfig.Action`. It returns a `scene.ActionState` and an error, which is shown below the rows.
- One `base.RowPainter` draws the rows of every collection from a `base.RowView` and a `base.Row`. It is the type of `base.ListConfig.Row`, `base.TreeConfig.Row`, `base.(*rows[T]).Row`, `base.(*rows[T]).SetRow`, `base.(*Tree[T]).Row` and `base.(*Tree[T]).SetRow`, and what `base.(*rows[T]).DrawRows` and `base.(*Tree[T]).DrawRows` take. The options of a choice are rows too, so `base.ChoiceRow` and `base.RowState` are gone.
- A row painter calls `RowView.Target` to give part of a row an action of its own, in place of `base.ListConfig.InteractiveRow`, `base.RowTarget.Area` and `base.RowTarget.Action`. Where areas overlap, the first one takes the pointer instead of the last.
- A tree takes a flat list of items and a `Depth` for each. `Items`, `SetItems` and `RowAt` replace `base.TreeConfig.Nodes`, `base.Node`, `base.Shown`, `base.(*Tree[T]).Nodes`, `base.(*Tree[T]).SetNodes`, `base.(*Tree[T]).Rows` and `base.(*Tree[T]).CurrentRow`.
- A page read by `base.ActionReadItems` lists rows. `base.CollectionPage.Items` is now `Rows`, and `base.CollectionSelection.Item` is `Row`. `Row.Taken` replaces `base.ChoiceState`.
- A form holds `*base.Field` values. A `base.Field` is a label and a check around a control, built with `base.NewField`, where it used to be an interface that each control implemented for itself. `base.FormConfig.Fields`, `base.(*Form).Set`, `base.(*Form).Add`, `base.(*Form).Fields`, `base.(*Form).Focused` and `base.(*Form).SubmitWith` change with it. `Label`, `Check` and the methods around validation have moved from the controls to the field, and `Check` reads the answer from its control. Controls implement `base.Spoken` and `base.Themed` in place of `base.SpokenField` and `base.ThemedField`. A reply in words that a control cannot read goes back to the caller and no longer becomes the `Error` of the field.
- A text field is a `base.NewEditor` with `SingleLine` inside a `base.NewField`, in place of `base.Text`, `base.TextConfig`, `base.NewText`, `kit.Input`, `kit.InputConfig` and `kit.NewInput`. Outside a form, `kit.Dress(field, scope)` gives it a theme.
- A yes or no is a `base.NewSelect` with `Items: base.YesNo("yes", "no")` and `Axis: layout.Across`, in place of `base.Confirm`, `base.ConfirmConfig` and `base.NewConfirm`. `base.DefaultAcrossKeys` replaces `base.DefaultConfirmKeys`. Automation finds a list whose value is the label of the answer, where it found a check box.
- A `base.Value` owns an answer of any type that the application decides on, in place of `base.ConfirmControl`, `base.ConfirmSnapshot`, `base.ConfirmRequest`, `base.ErrConfirmPending` and `base.ErrConfirmStale`. Pass it as `Owner` and decide on requests in `ValueConfig.Change`. `base.ErrValuePending` reports a reply that is still waiting. `base.ErrInvalidValue`, which nothing returned, is gone.
- An option is known by its value. `base.Option`, `base.Options`, `base.Select`, `base.SelectConfig`, `base.NewSelect`, `base.MultiSelect`, `base.MultiSelectConfig` and `base.NewMultiSelect` take a comparable type in place of `Same`, and two options that share a value panic. As in a list, `Items`, `SetItems`, `MaxRows` and `SetMaxRows` replace `Options`, `SetOptions`, `Rows` and `SetRows`. Automation answers a `Select` with `scene.ActionSetValue` instead of `scene.ActionSelect`. `Revision` stays when new options keep the answer.
- The number of a `base.Slider` belongs to its `Owner`. Call `Owner().Set` in place of `base.(*Slider).Set`, which kept the number within the bounds. Draw the track with `DrawTrack` in place of `base.(*Slider).Stage`. Automation can no longer ask for a number outside the bounds.
- A control takes its look from a `base.LookSource`, and a `base.Look` is one: this is the type of `base.EditorConfig.Look`, `base.(*Editor).SetLook`, `base.CompletionConfig.Look` and `base.(*Completion).SetLook`. Set the look in place of calling `base.(*Editor).DrawWith`. `base.FormConfig.Look` replaces `base.FormConfig.FieldLook` and also draws the text of the form. A field or control that has a look keeps it.
- The triggers of `base.Tabs` are buttons, and `base.TabPart` is gone. Automation opens a tab with `scene.ActionActivate` instead of `scene.ActionSelect`.
- The function in `core/scene.GroupConfig.Layout` receives a `scene.Space` in place of an `image.Point`. Its `X` and `Y` are the room there is, and `space.Point` is the point.
- `scene.ElementConfig.FocusChanged` hears that focus came to an element or to one inside it, and that it left them all. It used to hear only about the element itself.
- `Do(base.Activate)` on a `base.Button` returns false while the button is unavailable, and `MaxRows` of a `base.Completion` reports its default of 8 rows instead of zero.
- `kit.Dress(tree, scope)` replaces `kit.Tree`, `kit.TreeConfig` and `kit.NewTree`.
- `kit.NewDataTable` replaces `kit.Settings`, `kit.SettingsConfig` and `kit.NewSettings`. Give it two columns without titles, `Keys: base.DefaultSettingsKeys()` and `Actions: base.DefaultSettingsActions()`. `Controller` returns the list as before.
- `kit.Table.Header` is gone. A `kit.Table` draws a heading row if one of its columns has a title.
- Set `Editor` and `Source` in `base.CompletionConfig` in place of calling `base.(*Completion).Bind`, which is gone. Nothing has to be detached: the candidates close and a lookup ends when they leave the screen. The source gets a context where it used to return a function that cancels, and a function to deliver with. `base.(*Completion).Begin`, `base.(*Completion).Resolve` and `base.CompletionRequest` are gone. Without a `base.Editor`, call `Refresh` after the cursor has moved.
- A `base.RowPainter` draws a candidate like every other row. Set `Row` and `Width` in place of `base.CompletionConfig.Renderer`, `base.CompletionRenderer`, `base.(*Completion).Renderer` and `base.(*Completion).SetRenderer`. `base.PaintCandidate` replaces `base.DefaultCompletionRenderer`. To put a marker before a row, draw it in a painter of your own and give `PaintCandidate` the rest of the row.
- `kit.NewPicker` returns a `base.Picker`, and `kit.Picker` is gone. The choices are configured in `kit.PickerConfig.List` in place of `kit.PickerConfig.Filter` and `kit.PickerConfig.Text`, and changed through the `List()` of the picker. `kit.PickerConfig.Source` gets a context and delivers a `base.Matches`. `Pending` and the error of the list replace `kit.PickerConfig.Status`. Put `base.NewShortcuts` around the picker in place of `kit.PickerConfig.Cancel`.
- `kit.Palette` is gone. Fill a picker with the candidates of a `base.Commands` and draw them with `base.PaintCandidate`.
- `kit.Theme` has a `Glyphs` role, and `kit.ThemeRoles` has a third type parameter for it. `kit.Dark` and `kit.Light` take the glyphs. `kit.Suited` takes the locale after the ground and picks the glyphs with `kit.GlyphsFor`. `kit.Theme.Look` takes no argument, and `kit.ThemeSnapshot.Palette` is now `Theme`.
- Pass a theme or a scope alone. The `Glyphs` field is gone from every value and configuration: `kit.BarChart.Glyphs`, `kit.Box.Glyphs`, `kit.Disclosure.Glyphs`, `kit.Image.Glyphs`, `kit.Progress.Glyphs`, `kit.Scrollbar.Glyphs`, `kit.Sparkline.Glyphs`, `kit.Spinner.Glyphs`, `kit.Status.Glyphs`, `kit.Table.Glyphs`, `kit.DialogConfig.Glyphs`, `kit.DiffConfig.Glyphs`, `kit.EditorConfig.Glyphs`, `kit.FormConfig.Glyphs`, `kit.PickerConfig.Glyphs`, `kit.SliderConfig.Glyphs`, `kit.TabsConfig.Glyphs` and `kit.TranscriptConfig.Glyphs`. `kit.ButtonConfig.Ellipsis` is gone too.
- Change glyphs through `kit.ThemeOwner.Set` or a scope override. These methods are gone: `kit.(*Diff).SetGlyphs`, `kit.(*Editor).Glyphs`, `kit.(*Editor).SetGlyphs`, `kit.(*Form).Glyphs`, `kit.(*Form).SetGlyphs`, `kit.(*Slider).Glyphs`, `kit.(*Slider).SetGlyphs`, `kit.(*Transcript).Glyphs` and `kit.(*Transcript).SetGlyphs`.
- The border, padding, title and footer of a box are a `kit.Frame`, which `kit.Box` embeds: `kit.Box.Padding`, `kit.Box.Title`, `kit.Box.TitleAlign`, `kit.Box.Footer` and `kit.Box.FooterAlign` read as before. A panel takes the frame alone: `kit.PanelConfig.Box` is `Frame`, and `kit.(*Panel).Box` and `kit.(*Panel).SetBox` are `Frame` and `SetFrame`.
- `kit.Box.Border` and `kit.DialogConfig.Border` choose the lines from the theme's glyphs. Write `kit.Glyphs.Square` for `glyphs.Square()`, and `kit.NoBorder` for a box without lines. Nil means round corners.
- `kit.EditorConfig.Prompt`, `kit.(*Editor).Prompt` and `kit.(*Editor).SetPrompt` choose the prompt from the theme's glyphs. `kit.Glyphs.Prompt` is the marker and a space.
- `kit.(*Tabs).Rule` and `kit.(*Tabs).SetRule` are replaced by `NoRule` and `SetNoRule`. The pattern of the rule comes from the theme.
- `kit.Glyphs` is an immutable, comparable value. `kit.Glyphs.BarSteps` and `kit.Glyphs.Sparkline` are arrays of seven and eight marks, and `kit.Glyphs.Spinner` is a string with one frame for each character.
- `base.Scroll`, `base.ScrollLayout` and `base.Viewport` can no longer be compared with `==`. Compare pointers to them.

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
