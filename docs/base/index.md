---
title: Behavior components
description: Compose interaction from scene primitives while keeping each value in one controller.
contentType: Conceptual
---

# Behavior components

Language: English | [简体中文](../zh/base/index.md)

## The role of base

Base supplies behavior that remains useful with a different appearance: editing, selection, lists, forms, dialogs, tabs, scrolling, transcripts and virtual windows. It imports core contracts and never imports kit or the application runtime. A base component exposes a stable `Element()` and concrete typed operations; a skin paints that same behavior part.

## Values and parts

A control owns its answer. What a form submits, what automation reads and what is painted are all taken from it. `Select` and `Slider` keep the answer in a `base.Value[T]`: give the same one to several controls as their `Owner`, and they show and change one value, with no copy to keep in step. `EditSession` owns text and revision maps; editors own view-level interaction while composing the document.

`Value.Set` puts a value in force. It is for the code that decides what the value is. `Value.Request` asks for one, as a key press, a click or an automation request does, and `ValueConfig.Change` decides. It returns `scene.Applied` to accept the value, `scene.Started` when it will call `Set` later, or `scene.Unchanged` to decline. Until that later call the earlier value stays in force, and asking for the earlier value withdraws the request that is waiting. Every control that shows the value has followed before any observer hears of a change.

`base.NewField` puts a label above a control and, below it, a row for what is wrong with the answer. The control can be anything with an `Element()` and a `Revision()`: an editor of any height, a slider, a list, a tree or a control of your own. `Check` runs when focus leaves the control and when the form is submitted. What it found ends when the answer changes. If the check also reads something else, call `InvalidateValidation` when that changes.

A finding appears on the control's semantic node as `StateInvalid` with a `Description`. A control reports its own failures there too, such as a refused request or a failed copy, and shows them on a read-only row of its own. `Field.Error` holds only what the check found. Semantic observations keep the full text of a message that its row clips. Editor `MaxRows` caps text rows; feedback adds its own row.

`Field.Ask` and `Field.Reply` put the question in words, for a control that implements `base.Spoken`. A reply names an option by its label, whatever the case of its letters. The beginning of a label is enough when no other label starts that way, and an exact label wins over a longer one. A reply the control cannot take changes nothing. One that fails the check stays, for the reader to correct. `ErrReplyUnavailable` and `ErrValidationSuperseded` tell the asker to stop, because other words would not help. An error does not prove that nothing happened: the owner of a value can apply or start a change and report an error next to it, and the field does not take that back.

Initial settings belong in the component's `Config`. Change a live controller through its setters, such as `SetLabel`, `SetMaxRows` and `SetLook`; read the corresponding `Label()`, `MaxRows()` and `Look()` methods. These commands check the scene's mutation phase and invalidate the affected element, so labels, geometry and automation observations cannot change behind an unchanged model revision. Presentation and pending-frame borrows refuse these mutations before the setting changes. A field has no settings for the control in it; change those on the control.

Several overlays over one interface, such as dialogs opened from one another, go in a `base.Layers`: `Show` puts an overlay on top or raises it, and the top modal overlay holds the keyboard until it is dismissed.

Build every controller with its constructor, such as `NewList(ListConfig[T])`. The constructor creates the one element its scene sees, so a zero controller cannot be shown, and a nil one is a programming error. Constructors panic for a configuration they refuse; `TranscriptConfig.Validate` and `VirtualConfig.Validate` check settings read from outside the program before construction. `Do(action)` reports whether the controller consumed the action, not whether any work succeeded. `Completion.CurrentToken()` queries the configured token source under a read-only borrow and returns the token and its availability; `SetCurrentToken` replaces that source.

Every controller that answers keys has one `Bindings()`. `SetMap` replaces its key map, and `Map` returns that map, or nil while the controller reads its defaults. `Keys(action)` names the sequences that run an action, defaults included, which is what a help row shows. The scene gives keys to the control that has the focus. A composition that keeps the focus on one control gives another its keys with that control's `Bindings().Answer`, set on an element around both. As the element's `Shortcut` it is asked before the focused control, and as its `Handle` after: a viewport beside a decision scrolls by the page keys the decision has no use for. `Bindings().Handle(key)` passes a single key and reports whether the control used it. A sequence belongs to the focus that typed it and to the item it was typed on. Moving either one ends a sequence that is still waiting for its next key. A refresh that leaves the cursor on the same item does not.

`base.NewShortcuts` puts a key map and a `Do` of your own around any element. Shortcuts nest. A key goes to those marked `First` from the outside in, then to the content, then to the others from the inside out. A key in the middle of a sequence goes to the element that began the sequence before anything inside it, so an editor there does not type it. See [Compose behavior and appearance](../guides/components.md).

`Group` and `Overlay` remain scene mechanisms. Dialog focus policy, tab activation and list selection reuse those mechanisms without creating another attachment or routing tree. Replacing appearance preserves the behavior part's element identity and action binding.

`base.NewLookup` asks something whose answer may take a while and passes on only the answer to the latest question. `Ask` ends the question before it. `Source` receives a context that ends with its question, and a `deliver` function to call on the UI owner, at once or later. A late answer changes nothing, and neither does a second one, even when the same question was asked twice. To look something up in the background, start the work in a scope that follows that context, `runtime.NewScope(program.ScopeConfig{Context: ctx})`, and call `deliver` from its `Apply`. The [files example](https://github.com/Tangerg/oolong/tree/main/examples/files) reads the selected file this way.

A `Completion` looks up candidates for the token at the cursor. `CompletionConfig.CurrentToken` reads that token and `Source` finds the candidates, on the terms of a lookup. Name the `Editor` that holds the text, and a change of its text, cursor or selection that changes the token asks again. Only the editor with the keyboard is completed: the candidates close when the focus leaves it. For an input of your own, call `Refresh` after its cursor moves. `Pending` covers the time before the candidates arrive. Once a user closes the popup or accepts a candidate, the token there is not looked up again until it has changed or the cursor has left it. `Offer` opens candidates you already have. With `CurrentToken` they are on offer whenever it finds the token they were given for. Without it, the next change of the text, the cursor or the selection of the `Editor` ends the offer for good, even if the cursor comes back. `Row` and `Width` replace the default row, `base.PaintCandidate`, and the width it asks for. Set `ClickAccept` to let clicking a candidate accept it.

`base.NewPicker` joins a query with the list of what it matches. The query keeps the keyboard, and the list answers the keys bound to it before the query does: by default the vertical arrows, the page keys and Enter, so Home and End stay with the text. Without a `Source` the query narrows the items the list has, beginning with the text it has already, and `List.SetItems` replaces them. With one, each query gets `base.Matches`: the items, a pattern if the list is to rank them, and an error, which is shown below the rows. The list is emptied before `Source` runs and stays empty until they arrive, so nobody can pick a match of the query before. Only `Source` fills it, and `List.SetItems` panics there. When your data has changed, call `Refresh`, and `Source` is asked again. The first search comes with the first edit, or when you call `Reset` or `Refresh`. Until then the list shows the items from its configuration. `Reset` starts a new search that undo cannot leave. The pattern of the list follows the query, and `List.SetPattern` panics there. Taking the picker off the screen ends its lookup. An edit made while it is away empties the list. On its return it searches again if the query has changed or that lookup was still waiting.

Each `Dialog.Show` begins a new presentation. A repeated call leaves the body mounted and returns false. Check `dialog.Presentation().Valid()` on a presentation captured before delayed work. The scene waits for a confirmed frame of the new presentation before routing ordinary keys or paste. Put `base.Shortcuts` around the body for keys of the dialog's own.

For a local search bar that should take text immediately after its shortcut, use a non-modal editor in the current `base.Layers`. Save `opener := layers.Content().RememberFocus()`, call `layers.Show(field.Element())` and check the error from `field.Element().RequestFocus()`. Typing and paste now reach the field in the same input batch. Dismiss the field and call `opener.Restore()` when finished. Keep confirmations in a dialog so unseen prompts cannot take an answer.

## Lists and trees

`List` and `Tree` show one item to a row. Both keep the items in the order they were given and never reorder them. A list shows the items its pattern matches, best first, and a sort orders those by a column. A tree shows the items no closed branch hides. Clearing the pattern or the sort therefore brings back what was there before it. `Items` and `Len` answer about the items. `Shown`, `At`, `RowAt`, `Selected`, `Current` and `Hit` answer about the rows.

Both take a `RowsConfig`. Set `Key` when the items are replaced while someone reads them: after `SetItems` the cursor and a tree's open branches are on the same items as before, wherever those moved. A cursor whose item is gone keeps its row, and an item without a key is known by its place. Two items that share a key panic before anything changes. A click, a key sequence and Enter follow their item in the same way. Without a key each replacement ends them, so a list that is refreshed all the time needs one.

`Text` says what an item reads as. The default row draws it, a pattern is matched against it and automation reads it. `List.SetPattern` puts the cursor on the best match. `List.Reset` replaces the items and the pattern together, so an observer sees only the first match of the new result. `Subscribe` reports every change of the rows or the cursor, which is what a preview follows.

`ListConfig.SortColumns` compares items by each column. `SortBy` sorts by a column and reverses the current one, `SetSort` asks for an exact order and `ClearSort` ends it. Items the list receives later are narrowed and sorted the same way.

A tree takes its items as a flat list in the order a fully open tree shows them, and `TreeConfig.Depth` says how deep each one is. Only the comparison between two depths matters, so an indentation, a count of path separators or a heading level will do.

`Act` runs an action on an item: `base.Activate` for a click or the key bound to it, and every other action the key map binds that the control has no use for itself. A settings list binds `base.Increase` and `base.Decrease` this way. `Act` returns what took effect and, apart from that, an error, which is shown below the rows until the next action. Return `scene.ErrUnavailable` without an effect to decline an action and leave its key to the containing control. A key reaches `Act` only for an item the last written frame showed under the cursor. `Request(ctx, row, action)` runs `Act` for the program instead: it returns the result and the error, and leaves the cursor and the error on screen alone.

`Row` draws a row in place of the default one. It receives a `RowView`, which holds the cells, the look of this frame and the pointer, and a `Row` with the item, what it reads as, what matched, its depth and whether it is selected, open or part of an answer. `view.Band(row.Selected)` fills a selected row and returns the style to write with. `view.Target(area, action)` gives an area of the row an action of its own and says whether the pointer is on it or holding it down. Where areas overlap the first one declared takes the pointer. A press that ends on another item or area, or whose item is gone, runs nothing. Only rows that ask about the pointer are drawn again as it moves. `FollowSelection` keeps the cursor visible through a resize and moves it with the wheel.

`Select` and `MultiSelect` show their options as the same kind of rows, one below another, or side by side with `Axis: layout.Across`. An option is known by its value: `Choose(value)` and `SetTaken(values)` ask for options by value, an answer stays with its option when the options are replaced, and two options that share a value panic. `base.YesNo("Yes", "No")` offers a `Select[bool]` its two answers. A click or `base.Toggle` takes an option of a `MultiSelect` or gives it back.

## Typed collection and controller actions

List, Tree, Select, MultiSelect and Completion expose `base.ActionReadItems` on their existing element. Pass `CollectionQuery{ContentRevision: observed.Content.Revision, Start: start, Limit: limit}` to read a `CollectionPage[T]` of the rows shown, with the current selection and total count. Each row is the `Row[T]` its painter receives. A zero limit uses `DefaultCollectionPageSize`; requests beyond `MaxCollectionPageSize` are unavailable. Item values keep the same reference ownership as the controller's ordinary snapshot API. The rows of a completion hold a `Candidate`, and those of a choice an `Option[T]`.

`CollectionIndex{ContentRevision: observed.Content.Revision, Index: index}` addresses a row in that exact order. Replacing items, narrowing, sorting or expanding a branch invalidates old positional addresses. An invalid or stale address returns `scene.ErrUnavailable` instead of clamping to a different item. Read the current content revision and request a new page before retrying.

| Controller | Action | Parameter | Result |
| --- | --- | --- | --- |
| List, Tree, MultiSelect, Completion | `scene.ActionSelect` | `CollectionIndex` | `CollectionSelection[T]` with the row under the cursor |
| Select | `scene.ActionSetValue` | The value `T` of an option | Value in force |
| Slider | `scene.ActionSetValue` | `int` within the bounds | Value in force |
| Completion | `scene.ActionActivate` | `CollectionIndex` | Accepted `Candidate` |
| List, Tree | `scene.ActionActivate` and every ID in `RowsConfig.Actions` | `CollectionIndex` | `struct{}`; offered only with an `Act` callback, which runs after the cursor moves to the item |
| List | `scene.ActionFill` | Pattern `string` | Current pattern; offered only with `Text` |
| MultiSelect | `scene.ActionSetValue` | Option values `[]T` | Values taken, in option order |
| Tree | `scene.ActionExpand`, `scene.ActionCollapse` | `CollectionIndex` | Current branch openness |
| List | `base.ActionSort` | `SortOrder` | Detached current `*SortOrder`; offered only if a column of `SortColumns` compares |
| List | `base.ActionClearSort` | `struct{}` | `struct{}`; offered only if a column of `SortColumns` compares |
| Viewport, Transcript | `base.ActionScroll` | `ScrollRequest` | Current row offset |
| Form | `base.ActionReadSubmission` | `struct{}` | Current `Submission`, including its opaque ID |
| Form | `base.ActionCancel` | The `SubmissionID` returned by submit | Current `Submission` |

Actions compose the same owner operations as pointer and keyboard input. Setting the sort order already in force reports no change; `SortBy` reverses it. Setting an answer refuses a value that is not on offer, a number outside the bounds and more choices than the limit, before anything changes. A form cancellation request reports `Started` until the application settles the attempt; an old attempt ID cannot cancel a later submission.

Completion activation accepts the addressed candidate in one operation, independently of the current selection. A later offer invalidates its address, so automation does not need a selection-then-accept sequence that could cross offer versions. Physical Enter continues to accept the current candidate. Closed or expired offers are unavailable to all collection actions.

Opening or closing another branch of a tree keeps the cursor on its item, and a key sequence that is still waiting goes on. Closing a branch around the cursor moves the cursor to that branch. That ends the sequence before subscribers hear of the change.

A request keeps its accepted `Applied` or `Started` effect when its owner also returns an error. One made with a key or a click leaves the error on the control until the next request. `Button.Press`, `Value.Request`, `Slider.Request` and semantic actions return the error to their caller, and what the control shows about the last key or click stays.

UI feedback belongs to the latest UI request. If a callback synchronously starts another request, the earlier return cannot replace that newer feedback. Form cancellation follows the same rule within its existing submission identity; a successful retry clears the earlier cancellation error. Typed programmatic and semantic requests keep returning their own result and error directly.

Owner callbacks must return a valid `scene.ActionState`. Typed actions, `ValueConfig.Change`, `RowsConfig.Act` and Form share `ActionState.Validate`; an unknown outcome returns `scene.ErrInvalid` together with any owner error, before it can become an accepted controller result. Refusing an invalid report does not roll back effects the external owner has already performed.

Form preserves the callback's `Applied` or `Started` result and submission ID alongside an error. `Started` remains pending and can still be settled; its accompanying error is available through `Submission` and `Error`. An explicitly superseded attempt reports `ErrSubmissionStale` without erasing effects already accepted by its callback.

A form without fields, such as a notice asking only whether to go ahead, takes keyboard focus itself so its submit and cancel keys reach it. `Form.Set` validates the complete replacement before changing the field relation. A successful replacement revokes the form's old deferred shortcuts and partial key sequences even when its focused field remains mounted. A rejected replacement preserves the current relation and keyboard sequence. Starting a submission publishes its new idle attempt and cleared feedback before entering external validation. If validation exits abnormally, observers can still see that the previous attempt has ended; a later validation error publishes its own feedback separately. Once a pending ID has been revoked, its configured `Cancel` callback is invoked even if publication or resolver cleanup panics or calls `Goexit`. Cancellation sees the replacement and cannot settle the old ID. A cancellation callback’s own panic propagates.

Key sequences capture a `scene.KeyboardLease` through `Matcher.Handle`'s lifetime predicate. A receiver on the keyboard route keeps its lease while focus moves among its descendants. Explicitly forwarding input to another receiver, such as a completion popup, borrows the current origin's lifetime. With no focus, the active modal or root content supplies that origin. Leaving the scope, detaching or closing the root permanently revokes the old lease, including already queued resolvers; returning focus never revives it. Unmounted controls can accept fresh local input until their next attachment. Standalone matchers may pass nil when their caller owns lifetime directly.

## Editor insertion positions

`text.Position` holds a logical line, a byte offset and an affinity. `base.Point` addresses a terminal row and column. Pass the result of `editor.At(x, y, width)`, `editor.Cursor()` or `snapshot.Cursor` directly to `editor.SetCursor`. The editor keeps the position through focus changes, edits on other lines by a shared view, undo and redo. A click places the cursor in the text that was on the screen. If the text has changed since, the editor takes the focus and leaves the cursor where it is.

Undoing a replacement in the originating editor restores the selected text and the direction of the selection. Typing again replaces that range. A second view sharing the session keeps its own selection mapped through the edit.

When a wide character wraps with one cell left, the previous row’s end and the next row’s start share a byte offset. At that offset, `text.Backward` prefers the earlier row when it has room. The default `text.Forward` uses the next row. Use `a.Compare(b)` for logical order. Changing affinity alone selects no text and leaves a pending paste at the same location. An edit, a movement or a document reset revokes a pending paste, even if the text and the cursor are the same again afterwards.

Vertical movement remembers the target cell column across short rows and terminal resizes. It stops at the last available cell on a narrower row and snaps past an atomic element in the direction of motion.

Use `editor.ReplaceElement(line, start, end, base.ElementSpec{Kind: kind, Text: body, Value: value})` to turn a byte range into an atomic element in one undo step. A completion can replace its token without moving the cursor to select it first.

Save a draft with `session.Capture(start, end)`, using byte offsets in the complete document. The immutable result contains the text and the IDs of complete atomic elements. Read the value through the captured identity. Calling `editor.SetContent(draft)` on the same session restores the text and IDs in a single edit. Observers see the complete draft and one undo returns to the preceding document.

Use `draft.Project` to render a string from a captured range. The callback receives each complete element's identity, kind and text. Return the text to keep it, a replacement to transform it, or an empty string to omit it with the same spacing as `RemoveElement`. Projection leaves history untouched. Read each caller value with `id.Value()`. Treat values as immutable because captures, undo and redo share them. `editor.Snapshot()` saves content and caret. `editor.Restore(snapshot)` publishes both together and discards the previous undo history. `TokenAtCursor` excludes tokens intersecting atomic elements.

Completion checks the full grapheme before a trigger. The @ sign in `café@example.com` follows a letter, even when the accent is a separate code point. In `@dir/café@example.com`, the first @ still opens the query. A cursor inside the query limits the search text. Acceptance replaces the entire token after the trigger.

Multiline editors opt into `text.LayoutConfig.ReserveCaret`. A full logical line receives an empty continuation row for its final insertion position. Height, scrolling, vertical movement, hit testing and selection all consume the same projection, including gutter and resize handling. Each view rewraps the lines replaced by the session. Undo and redo apply the same operation to the displaced lines. Ordinary text layouts keep their existing passive row count unless they request this editing policy.

Use `ElementSpec.SpaceAfter` to request a removable trailing space. The editor also separates labels from neighboring graphemes when they would join. Removing or projecting out an element drops its owned spaces. Retyping a separator makes it ordinary text. `EditContent.Split` returns the plain text and byte-positioned elements. `Editor.ResetContent` rebuilds them with fresh identities in one publication, preserving the order of equal offsets. Internal yanks preserve values. The external clipboard carries plain text. `EditSession.Reset` and `Editor.ResetContent` drop undo and kill history and invalidate any previously captured `Editor.Target`.

`Editor.RemoveElements` deletes a family in one undo step. Every view maps its caret through the actual removals. Use `change.Position(offset)` to follow unchanged text between them. `change.Bounds()` returns the enclosing byte interval as a common start and two exclusive ends. Element admission runs for insertion and restoration, and leaves removal alone. Pasting text that becomes empty after filtering preserves the selection.

Use `Completion.Submit` for the key that submits the text around the token. Mounted keyboard acceptance requires a visible selection in the written frame. `Map.SetPressOnly` suppresses repeats reported by the terminal. `Commands.Find` prioritizes exact names and aliases.

Accepting a candidate puts its text in place of the token in `Editor`, unless `CompletionConfig.Accept` does something else, and does not look up the text that replaced the token. Taking the candidates off the screen closes them and ends a lookup in progress. A completion that is off the screen looks nothing up, and asks about the token there is when it returns. The completion belongs to its editor for good; `SetCurrentToken(nil)` turns it off.

In the composer example, type `see @arch`, add a final `z`, move left once and press Tab after the suggestion appears. The query is `arch` and the replaced range includes the final `z`. [`kit.NewCompletion`](../kit/index.md) draws the popup.

Use `PresentedCurrent` to direct a keyboard shortcut at the item under the cursor of a list or a tree. It answers only if the last written frame showed that item there. Use `commands.Find(query)` when you need the action. Each `CommandMatch[T]` captures the command and its registered value in the same search. Later registration changes leave the result intact. As with `Lookup`, copying a value that holds a pointer shares its target.

For a popup or a command palette, deliver `commands.Candidates(query, func(cmd base.Command) string { return cmd.Title })`. A nil callback searches names and aliases only. `Candidate.LabelMatches` contains byte offsets in `candidate.DisplayLabel()`, which uses `Text` when `Label` is empty. `DetailMatches` counts bytes from the start of `Detail`. `WithPrefix` shifts only the label offsets and preserves the text to insert.

A name and its aliases refer to one command. Replacing a command keeps its position and usage history, and releases any aliases omitted from the new registration. An exact alias can put a command first. A match on a hidden alias contributes no highlight offsets.

For a custom search order, create one matcher with `fuzzy.NewMatcher(pattern)` per query. Reuse `Score` for each label. Its offsets remain valid after the next call. Use `BestScore` for hidden spellings when only the score matters. Keep the matcher on one goroutine.

`EditSessionConfig.AcceptElements` can decline the complete proposed content before a structured insertion, including a yank or restore. The callback must leave the session untouched. Refusal preserves the view and edit history.

`BrowseHistory` borrows read-only entries and keeps a separately typed starting draft. Before replacing reading content, call `TranscriptSearch.Capture`. Pass the resulting `ReadingState` and the old-to-new block correspondence to `TranscriptSearch.Restore`. It restores search and reports whether the reading position survived. Decorate visible body rows with `TranscriptView.VisibleBlock`.

If another replacement arrives before the restored view has a committed frame, capture again. The pending anchor already names the replacement block. Manual scrolling supersedes that request.

## Dialogs

Attach a dialog to `DialogConfig.Layers` to mount it when shown. `CloseRequest` decides how to handle dismissal through input or semantic actions. Call `Dismiss` to close unconditionally or `Pause` to resume at the same field on the next `Show`.

## Rich content behavior

Use `StreamDocument.Finish(source)` when the final source can correct earlier chunks. It revokes obsolete preparations before closing. To retire content locally, set `KeepCompleted` without a publisher. `AddPending` protects unfinished passive content until `Complete`. `Retired` can release associated resources. Give `MaxItems` an explicit hard limit to bound unfinished references.

Look up a retained item with `transcript.Item(id)` or `transcript.ItemAt(index)`. Both return nil for a missing item. Its `Body()` is the current drawable and can be nil before preparation. `transcript.Layout().Block(id)` reads the last committed projection. Save the item to read its publication receipt after it leaves the transcript.

`TranscriptConfig.Gesture` distinguishes a click from drag, word and line selections. A change of other blocks disturbs none of them. A click on a block that has changed since is reported with `Changed` set, because `Row` can show something else by then. Text can be selected only while its block does not change: a drag whose own block changes ends, and one that has only reached such a block goes back to its start and selects again as it moves. `Visible` includes both endpoints. To restore a rebuilt view, map the old reading anchor to a retained block and call `RestoreReading` before the first frame.

`Transcript.AddDocument` connects a `StreamDocument` once. Changes, EOF preparation, partial-result policy, publication admission, retirement and subscription cleanup then follow the owning objects. A caller does not repeat a Feed/Changed/Finish/Commit protocol.

When presentation inputs change, call `document.Refresh()` and have the document prepared again. This works during streaming and after EOF. Refresh revokes earlier preparations. The accepted body stays visible until the replacement arrives. `DocumentChange.BodyRevision` identifies the displayed body, while `PreparedRevision` identifies the source it used.

A `preparation.Queue` renders documents in the background, lays out what the transcript retains and coalesces the work. [Stream bounded content](../guides/streaming.md) connects the three. `transcript.Bodies()` yields everything that has to be laid out.

`Transcript.ClearCurrent` drops the active item without moving the viewport or clearing a text selection.

Passive content changes through the transcript, not around it. `Transcript.Replace` gives an item a new body under the same identity: an opened disclosure or an arrived result keeps its place, the reader keeps theirs, and only a selection touching that item ends. `Transcript.DiscardBefore` releases settled content when the owner, not a publisher, decides what is kept, and `Transcript.RevealBlock` scrolls an item into view, wherever a resize or another change moves it before the next frame. A reader scrolled away from the end stays on the same text when anything above it changes. Rebuilding a transcript to show a change discards all of these at once.

A transcript also keeps a current item, the one commands such as a copy act on. Bind `SelectPrev`, `SelectNext`, `SelectFirst` and `SelectLast` in its key map to step through items, which reveals where the step lands; with no current item, a step lands on what the reader can see, `SelectPrev` on the last item in view and `SelectNext` on the first. A press on an item makes it current, and `Current` and `SetCurrent` read and move it directly. Retention never leaves it pointing at a retired item: when the current item retires, the oldest retained item becomes current. A paint slot marks it with the row extent `TranscriptLayout.Extent` reports, and `TranscriptLayout.BlockText` reads its text by the rule a selection over it copies.

`Transcript.Close` releases its own committed geometry and presentation along with retained entries and subscriptions, even if no later frame is painted. A layout already retained by a caller remains immutable and keeps its own content lifetime.

`Selection` stores content-relative logical endpoints. `Scroll` owns reading intent. `Sticky` owns content identities eligible for pinning. Transcript's frame candidate composes their projections; painting does not advance their state. `Scan` is a bounded synchronous search operation that callers may schedule as scoped work and accept only for the matching content revision.

`ScrollLayout.Reveal`, `Resize` and `Anchor` refine candidate geometry without changing end-following intent. Explicit `Scroll` commands own that transition; an aborted frame cannot alter it. A late publication refusal invalidates Transcript's scene element after storing the error, while preserving the retained content revision and selection.

Public controller commands publish invalidation through that same element after the entire mutation settles. A composite operation uses the atomic primitives internally and publishes once; callers do not add a second notification path. Commands that leave the value unchanged do not advance the model revision.

A transcript scrolls one full viewport. A sticky header overlays its top rows without reducing the scroll range or page size. Custom skins draw `TranscriptView.Body` from `TranscriptView.BodyFrom`; this body origin includes the rows hidden by the overlay and differs from `Scroll.Offset`. Pointer mapping and reading anchors use the same projection. Recomputing the header from the reduced body origin would create a circular layout decision at section boundaries.

## Large datasets

`VirtualWindow.Resolve` runs explicitly on the owner before painting. A `VirtualSource` supplies dataset revision, stable keys and pure height measurements. The window retains only materialized elements and bounded measurements, reusing an element while its key remains present. Leaving the window detaches its target; reappearing later receives a new mount lifetime.

Estimated total height remains marked inexact until all relevant heights are known. The metadata index and retained measurements are bounded by `MaxItems`, key storage by `MaxKeyBytes`, and new measurement work in each resolution by `MaxMeasurementsPerResolve`. Measurements survive scrolling for the current source revision and width so known prefix positions cannot revert to estimates. Only visible and overscan elements remain mounted. See [history and virtualization](../guides/history.md) for the separate ownership of archived content.

With no Build callback the virtual window can measure a range without mounting any rows. Its scene layout describes only actual children. An explicit scroll offset remains the request while estimated heights are refined; consult the resulting range for the final offset.

## Transcript search

Run `TranscriptSearch.Watch` on a worker with the dispatcher, change subscription and current transcript. Call `Find` and `Step` on the UI owner. Reflow keeps the selected occurrence when possible. Replaced queries and projections cannot deliver old matches or errors.

`Watch` searches the text returned by `TranscriptLayout.Text()`. Until the next `Find`, the search can reuse matching byte ranges when those bytes stay identical. It projects them onto the current rows. If clipping changes the text, the search runs again. A block without a text projection occupies screen rows but contributes no extra newlines. A match crossing it has zero-width spans on those rows. An explicitly projected blank line still contributes a newline. The search follows the occurrence's order within its block across reflow, even when several hits share one cell. When that block disappears, the overall result index determines the selection.

`base.Scan` returns the cancellation cause and no partial matches. Literal search checks for cancellation while it scans, including long rows with no hits. A regular expression must return from Go’s regexp engine before the scan can report cancellation. Match columns always refer to the original displayed text, even when a case fold changes byte length.

Check `search.Pending(layout)` before displaying a zero count. While a scan is pending, `Step` accepts relative movement for the current query. The next accepted result applies the combined movement once, including a zero step to reveal the current hit. A new `Find`, an empty result or a scan error clears that movement.

`RevealMatch` keeps the selected occurrence visible when the viewport shrinks, when equivalent text wraps at a new width and when other items change. Manual scrolling takes priority. Use `SelectMatch` to change the selection without moving the viewport.

Keep the layout you searched: `source := transcript.Layout()`. Read `source.Rows(...)`, compute matches, then handle the error from `transcript.SetMatches(source, matches)`. A changed width, different transcript or replaced content can make physical rows obsolete. On `base.ErrStaleMatches`, take the current layout and recompute. A custom painter ranges over `MatchesIn(source, from, to)` to receive each intersecting row’s absolute cell rectangle and original result index. Compare that index with `CurrentMatch(source)` to draw the active match. Both reads use the layout being painted.
