---
title: Resources and publication lifetimes
description: Separate execution, delivery, admission and physical terminal completion.
contentType: Reference
---

# Resources and publication lifetimes

Language: English | [简体中文](../zh/core/lifetimes.md)

## Scoped work

The UI owner creates `Scope` with `Runtime.NewScope`. `ScopeConfig.Attachment` can tie delivery eligibility to one mount generation; `Context` adds an external lifetime. `scope.Start(Work[T]{Run, Apply})` reserves completion capacity before launching `Run`. The worker returns a typed result, and `Apply` runs on the UI owner only while the scope remains eligible.

Leave `Attachment` nil for a session-bound scope, including during `Build`. To bind work to a mounted element, obtain `lease := element.Attachment()` and pass `ScopeConfig{Attachment: &lease}`. The scope observes that mount generation's end signal. An empty, detached, or foreign lease returns `ErrScopeClosed`. Replacing the variable or remounting the element leaves the scope bound to its original lifetime.

If cancellation ends the scope between creation and admission, the error from `Start`, `StartStream`, `After` or `Every` matches both `program.ErrScopeClosed` and the cancellation cause through `errors.Is`. This includes a custom cause supplied by the parent. Explicitly closing a live scope or detaching its element reports `program.ErrScopeClosed` alone.

`TaskStatus` separates the worker outcome, `CancelRequested`, and result delivery. Calling `Cancel` requests cooperation; it cannot truthfully declare external work finished. A successful worker can have revoked UI delivery after its view is detached. `Task.Done` and `Task.Settled` expose those distinct boundaries. Ordinary dispatcher congestion does not discard an already accepted task's completion. `DeliveryDelivered` means the result entered `Apply`; it remains delivered if that callback panics or calls `runtime.Goexit`. `Settled` closes after the callback unwinds, without claiming that its effects succeeded or a frame reached the terminal.

Worker failure diagnostics do not own settlement. Even if formatting a recovered panic value exits the goroutine, the accepted task still publishes `ErrTaskAborted`, settles its delivery responsibility and releases its reserved capacity.

For a Unix command with descendants, pass an `exec.Command` to `process.RunGroup`. A context cancelled before the call prevents startup and returns its cause. Once the child starts, the group owns signaling and reaping. A child that handles the interrupt and exits successfully can therefore return success. The command task can report its context cause alongside the actual exit and any output failure.

Stopping task admission precedes final inline presentation. Final preparation and painting can still read the live canvas through `Runtime.Size`; they cannot start new work or post owner actions. Cleanup releases the canvas after presentation ends, and a retained runtime then reports zero dimensions.

## Delayed keyboard input

A reported repeat requires a matching press on the same continuous keyboard target. Use `Map.SetPressOnly` for actions that must run once per press. A configured resolver expires even a prefix without an exact action. Read `Matcher.Keys` when drawing and use `Map.KeysAfter` to exclude keys claimed by earlier maps.

`Matcher.Handle` uses every key of a sequence, including the last one when the callback declines the action. A key that is bound on its own and declined goes on to other consumers. An element around other elements reads keys twice: `Matcher.Continue` before them, which uses a key only to continue the sequence in progress, and `Matcher.Handle` after them. Without the first call, a control inside could use the second key of a sequence that began outside it.

A key sequence captures `element.KeyboardLease()` and passes `lease.Valid` to `Matcher.Handle`. The scene owns the continuous keyboard route, including modal or content fallback when nothing is focused. Moving focus between descendants preserves an ancestor's lease; leaving its route, detaching or closing the root permanently revokes it. Returning later cannot revive an old prefix or queued resolver. A deferred traversal uses `lease.FocusNext` or `lease.FocusPrev`, since the originating event's imperative methods have already expired.

If a resolver retains its callback and then panics or exits its goroutine, the matcher revokes that unfinished dispatch before unwinding. Resolver reentry can begin a newer sequence; cleanup of the abandoned dispatch cannot revoke it.

The `keymap.Map` owns bindings and sequence policy. Use `SetTimeout` and `SetResolver` to change that policy, and `Timeout()` and `Resolver()` to read it. Binding and policy changes revoke the authority of pending sequences. A control's `Bindings().SetMap` replaces its map and abandons its old sequence. Every consumer checks its scene phase before a shared mutation is admitted. After commit, all live consumers publish their scene revisions before any reentrant notification or resolver cancellation runs. A delayed notification resets only matching against an obsolete map revision, preserving a sequence already started against the new version. The map retains these subscriptions weakly, so a long-lived map does not keep abandoned controllers alive.

`Bind` refuses an invalid chord before consulting consumers or replacing any binding. It panics with the error from `Chord.Validate`; external configuration can validate first and report the error at its own boundary. Validation shares `ParseChord` and text serialization, so a binding cannot advertise a shortcut that valid input cannot trigger. Refusal preserves the existing map and pending sequences. The empty action is reserved for no action, so binding it panics the same way; an empty sequence binds nothing and remains a no-op.

## Admitted frames and pointer input

A custom compositor calls `Root.Wrote(sequence)` when its writer advances. If several admissions are waiting, the watermark selects the newest covered layout; later admissions remain pending. A single acknowledgement does not assign fictional times to skipped frames. `RootConfig.MaxPendingFrames` bounds this queue independently of timestamp history (default eight). When `Prepare` returns `scene.ErrBusy` at capacity, wait for an acknowledgement before preparing again. Resizing or invalidating geometry clears the old coordinate authority, including semantic bounds.

Pointer input names a mount, content ID, revision and coordinate frame. A callback that changes any of these cannot send the same click to replacement content. A modal layer takes keys and pastes only once a written frame has shown it as it is now composed: opening it or replacing its content waits for that frame, so a key typed at what lay beneath cannot answer it. A resize or regained focus does not reset this. Commands that must work behind a dialog, such as quitting, go in `ElementConfig.Shortcut` on an element that contains the layer, or in a `base.Shortcuts` marked `First`. The optional `DialogConfig.Dismissed` callback lets application work follow the actual close, including when an agent invokes it.

A physical release, cancellation or replacement press ends the previously captured gesture even if an eligibility or content callback unwinds before routing. A newer press begun by a reentrant callback has its own capture lifetime.

After `Prepared.Commit` or `Prepared.Abort`, the candidate handle no longer retains its root, transaction or layout. The root owns admitted frames; caller-retained immutable snapshots keep their own lifetimes. Closing the root releases its clock callback and node storage after detaching content.

## Moving a live element

`ElementConfig.Attached` and `ElementConfig.Detached` tell a control that it has come into a scene and that it has left one, once the change that did it is complete. Every `Attached` is followed by its `Detached`. End work whose result nobody can see any more in `Detached`, and catch up in `Attached`. A model that outlives its controls should refer to them weakly, as an `EditSession`, a `base.Value` and a `keymap.Map` do.

An attachment's `Done` closes at detach. The report of its arrival, its old blur, capture cancellation or detach callback may still be queued or executing. If mounting the same element returns `scene.ErrCleanupPending`, let the old callback return and flush the old root on its owner before retrying. Unrelated elements can mount immediately. An interrupted flush keeps the remaining notifications in order; reentering a flush does not overtake them. Closing a root wakes current and subsequent change subscribers.

A notification may prepare the next frame. If that callback leaves its candidate unsettled, delivery pauses before the next notification; commit or abort the candidate, then flush again. The pending candidate remains the sole authority for this phase boundary.

A routed event retains its input for inspection. Its imperative focus and capture methods expire with the callback or a newer input turn. Save the element or a generation-checked target for a later command.

## Permanent publication

`Publisher.TryPublish` captures a complete drawable into immutable owned cells before accepting responsibility. Native painters are refused because their lifetime requires live frame ownership. Capture errors, unsupported output and capacity refusal leave responsibility with the caller. Empty captured content receives a written no-op receipt with sequence zero.

A capture checks that one row at the requested width fits `grid.ValidateTerminalSize` before asking the content for a layout. An invalid width returns `grid.ErrInvalidTerminalSize`. Each drawing view expires when its callback ends, including between windows of one tall capture. Use `errors.Is` to check every refusal from that drawing. A native painter and an oversized link can report both `errors.ErrUnsupported` and `grid.ErrCaptureLimit`.

Wait for capacity or layout only when the publisher returns `publication.ErrCapacity` or `publication.ErrLayoutNotReady` directly. A closed publisher can preserve either error in its cause chain. Custom transcript publishers should return the same comparable error for an unchanged refusal to avoid repeated scene updates.

| Receipt state | Meaning |
| --- | --- |
| `Accepted` | The publisher owns immutable content; writer admission may still be pending |
| `Written` | The physical writer watermark covers its sequence, or the contribution was empty |
| `Failed` | The responsibility ended with a known failure |
| `UnknownPartial` | Writer-admitted bytes may have partially reached the destination |

A publication ID identifies accepted responsibility and is never substituted for a transport sequence. Pending and writer-admitted captures share the same item and byte budget; passing a slow queue does not release that budget prematurely.

## Read-only composition borrows

`Element.ReadOnly` runs a synchronous projection while the composition's phase owner refuses model and attachment changes. A mounted composition uses its scene root; an unmounted composition uses its outermost group or element. Mounting or moving the composition during the borrow is refused, so the callback cannot escape to another owner. Nested borrows restore the enclosing phase, including after a panic or goroutine exit.

Transcript uses this primitive around publication capture. Its scroll, selection and sticky controllers already share the same Element, so their commands consult the same phase owner without separate capture flags. `Element.Measure` uses the same boundary. This is an owner-sequence contract, not permission to invoke UI operations concurrently from workers.

A controller's drawing and staging use the frame of the root that mounts its actual Element. Custom controls call `Element.CheckProjection(frame)` before deriving candidate geometry or invoking render callbacks. Mount that Element and fill its paint slot before mounting; an unrelated wrapper cannot become a second geometry producer. Detached controllers still support model operations and measurement, but cannot stage committed geometry. Standalone primitives with no Element follow the phase of their frame.

Read-only borrows also refuse snapshot staging and refinement. A pending candidate must commit or abort before a new read-only borrow or measurement can begin. This prevents a saved candidate from changing the observed geometry inside a callback while preserving Commit's ability to settle already-admitted output without another rejection point.

`ScrollLayout` reads and refines that one staged candidate within the producing paint callback. It holds no independently advancing offset copy. A refused refinement leaves both the candidate and its observable offset unchanged; after preparation, read the current controller position through `Scroll.Offset`.

## Atomic output and shutdown

`Publisher.Prepare` reads an immutable pending prefix. `grid.Inline.Prepare` composes that prefix with the live frame without advancing the anchor. The runtime checks the complete encoded payload and writer capacity, then commits publication, output and scene candidates without running application callbacks between them. Refusal aborts the candidate and keeps the previous complete projection authoritative.

The canvas returns a `grid.Output` value. Copies share one settlement and one byte transfer. Call `payload := output.TakeBytes()` to own the buffer and pass it to the writer. A subsequent frame can start after commit or abort even while the writer still holds those bytes.

`CloseAdmission` prevents new publication while preserving accepted content for the final frame and drain. `Written` settles actual progress. Terminal failure settles remaining responsibility with its real cause. Deferred `FlushNotifications` runs after all owners settle, allowing Transcript to resume capacity-blocked publication in a later owner turn. Custom `base.TranscriptPublisher` implementations follow the same notification contract defined by `publication.Publisher.Subscribe`: the caller must finish settling the returned receipt before a subscriber reenters the model. An adapter finishing its own capture does not end the caller's read-only borrow.

Inline shutdown drains the final accepted frame before admitting cursor cleanup, then waits for cleanup itself. A one-frame writer budget therefore preserves output order and cursor restoration without relying on a background writer winning a scheduling race.

A `term.Writer` accepts frames in FIFO order. A successful `Drain` means the accepted prefix has settled. Inspect `Written` for the part that reached the terminal and `Err` for delivery failure. When `Queue` refuses a frame, only retry a capacity error while `Err()` is nil. The destination itself may return an error that wraps `term.ErrQueueFull`.

Use `writer.CloseWithFrame(modes.Leave())` to send one final control sequence and end admission together. `writer.Close()` omits that sequence. Both return delivery and shutdown errors. A zero-byte `term.ErrFrameRefused` still allows restoration. A partial write stops the stream. When draining a supplied host, use `term.JoinDelivery(result, sink.Err())` to include newly observed delivery failures. `Terminal.CloseAfter(err)` merges an earlier session result with terminal restoration and reports an observed write failure once.

`grid.Inline` receives the terminal's actual viewport dimensions; drawing fewer rows shrinks the live block without changing that viewport. Output preparation and finish refuse invalid dimensions through `ValidateTerminalSize`. Live rows form one soft-wrapped logical line, requiring automatic wrapping and a terminal that preserves the cursor's logical line during resize, as xterm.js does by default, or does not reflow at all. Repainting restores truncated cells without guessing how earlier history reflowed. A height reduction can push part of the live block into scrollback; that inaccessible prefix is preserved because removing it would require authority over terminal history. Finishing converts the remaining live rows to hard line boundaries.

## Independent resource budgets

StreamDocument bounds retained source bytes. Capture bounds retained row and atom storage and the strings it owns while drawing. Publisher bounds complete retained captures. The runtime bounds action and resource admission; the writer bounds encoded bytes and pending transport. These quantities are deliberately not added into a fictitious universal memory number, and caller allocations inside a custom renderer remain the caller's responsibility.

Capture copies a link target only when the clipped range contains an atom head. Measuring the width of a combining sequence also builds a string, so the drawing budget applies even when its head is outside the clip.

An application obtains a producer with `runtime.Publisher()`. Its `TryPublish` checks the live session and writer on every admission, including through a saved handle. A successful admission schedules a frame. A custom compositor constructs its publisher with `publication.New(publication.Config{Viewport: canvas})`. Each capture reads the canvas's current width and colours. The compositor passes `batch.Contents()...` to `canvas.Prepare` and settles the batch with the sequence accepted by its writer.

## Callback authority

A scene grants cells and staged geometry to one paint callback. A copied frame, its child views, its plain grid view and its staged handles all expire when that callback returns. Nested read-only work cannot write through them. The compositor still owns the underlying destination; rendering another sibling does not renew an old painter's access. A custom layout may reuse its rectangle slice after returning.

Opaque terminal painters receive `grid.PaintContext` in both `Paint` and `Erase`. It implements `io.Writer` and supplies immutable cell dimensions and a native layer. Copies share one callback lease; subsequent writes return `io.ErrClosedPipe`. The compositor closes hyperlinks and resets SGR before and after each callback because opaque output cannot update its cell encoder's rendition cache. Native image layers follow composition order below text cells, independently of upload IDs. A low-level Kitty placement must receive this layer explicitly rather than assign its own order.

Pointer commands check the original hit as well as the node receiving preview or bubbling. A claimed press stops propagation. A drag and a release go to the control that took the press, as long as it still shows the content that was pressed. While the pointer rests, its reports belong to the frame of the press, whatever has moved under it since. After it has moved, where the control was when a report arrived may be unknown, for example while a frame is written that moves it. A drag report like that is left out and the gesture goes on, while a release like that cancels it. Cleanup notifications cannot claim a new press. A modal with no focusable child can receive keys itself without creating a fictional focus target. `Event.Read` asks the projection that was staged for the frame the pointer was aimed at. During a write there can be two such frames, and it has an answer only if both give the same one, so ask for what decides and not for the whole projection. For other input it asks this scene's current layout. An absent producer is not a producer that staged nil.

## Handing a terminal or image to another consumer

The terminal owner pauses ordinary frame admission before draining pending output and handing off the display. A retained frame sink cannot switch to the control queue or close the writer. Its ordinary writes resume only after a successful return of the terminal. Setup queries the environment before acquiring raw mode.

`Session.Suspend` uses this handover before invoking `term.Suspend`. On Linux, Darwin and FreeBSD, the stop request reaches a synchronous operating-system boundary before the call returns. Default job control returns after continuation; ignored signals, host handlers and orphaned process groups may leave the process running. A blocked stop signal or an unsupported platform returns `errors.ErrUnsupported` without queuing a future stop. The library neither replaces the host's signal disposition nor waits for a continuation that may never occur.

Call `resource, err := images.Transmit(ctx, png)` from a worker. A successful terminal creation reply transfers a live resource to the caller. Install it on the UI owner and arrange for its release if delivery is revoked. If cancellation is observed before the frame enters the queue, the terminal sends nothing. After admission, cancellation ends the wait but keeps the request number reserved until a reply arrives. The terminal deletes a late allocation and retries deletion when writer capacity returns. A returned resource lives until release, handover or terminal close.

A local terminal checks the complete frame against its output limit before encoding the PNG. Each Kitty chunk contributes a header and a terminator. If the frame cannot fit, `images.Transmit` returns `term.ErrPayloadTooLarge`. Custom hosts can use `graphics.UploadFrame(number, png, writer.MaxFrameBytes())` for an owned byte slice or `graphics.Upload` to stream chunks directly. Both require the matching creation reply before a resource can be bound.

Handover keeps input active while pending image obligations settle. If they remain unresolved after `term.DrainGrace`, `Terminal.Hand` returns `term.ErrImageCleanupIncomplete`, retains terminal ownership and reply correlation, and does not start the child. A later acknowledgement can still settle the request. `Terminal.Close` cancels upload waiters, allows the same bounded cleanup opportunity, then attempts every terminal restoration step and reports incomplete cleanup. Neither path deletes an unconfirmed image number or uses a late reply after ownership has passed to another consumer.

Closing stops ordinary application-event delivery before draining image replies. The existing input pump continues to own protocol decoding during that drain, even when the application has stopped consuming events. A Kitty refusal may retain the request number without a physical image ID. It settles that request and never enters keyboard routing. A complete reply with a unique request number and no status ends the wait with `graphics.ErrMalformedReply`. It still takes a valid acknowledgement to identify an image for deletion. The low-level `ImagePlacement.Paint` validates cell and crop geometry before writing. Zero cell dimensions keep Kitty's automatic sizing.

A host that supports native images binds each acknowledged transmission through its own `graphics.ImageOwner` and reports that owner's `NativeTarget`. Resource handles carry the issuing destination and transmission lifetime. Stop drawing a resource before releasing it through the same host. Placing a live resource on another terminal is refused even when the two local wire IDs match. The low-level `graphics.Image` encoder still describes explicit protocol operations; its wire ID is not a resource receipt.
