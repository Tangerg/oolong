---
title: Stream bounded content
description: Keep provisional Markdown revisable and compose completion with publication once.
contentType: How-to
---

# Stream bounded content

Language: English | [简体中文](../zh/guides/streaming.md)

## Follow the complete vertical slice

Run `go run ./examples/streaming` and read the tested [streaming example](https://github.com/Tangerg/oolong/tree/main/examples/streaming). Call `program.InlineConfig.Run`. In `Build`, pass the runtime publisher to the Transcript and attach its stable element. The publisher returns `publication.ErrLayoutNotReady` when a width-dependent body still needs preparation. Capture uses an immutable layout for the current width. When layout completes, the queue calls `transcript.RetryPublication()` on that transcript. Transport capacity wakes its subscribers independently.

Create a `content.StreamDocument` with its source byte budget, then call `Transcript.AddDocument` once. Owner-side ingestion calls `Append`; source completion calls `End(cause)`. Schedule `document.Snapshot().Prepare(ctx, renderer)` explicitly, and return its typed result through `Scope.Start` to `document.Accept`.

Start a byte-producing worker with `scope.StartStream(program.StreamWork{Limit: limit, Produce: produce, Consume: consume})`. Write to the supplied `io.Writer` and return the source or write error. The worker and its buffer each reserve one resource.

`Task.Cancel` interrupts a blocked write with the accepted byte count and `context.Canceled`. Further writes accept no bytes. While the scope is live, the owner receives the accepted prefix in order and one final batch with the outcome returned by `Produce`. Closing the scope revokes pending delivery and releases blocked writes with `program.ErrStopped`.

The shared `examples/internal/docprep` queue runs one worker at a time and keeps one pending request per document. It takes each snapshot when the worker becomes available, so the renderer can build on the most recently accepted body. A preview can still land while newer source accumulates. Cancelling every preview could leave the screen empty until EOF.

If presentation inputs change, call `document.Refresh()` and request preparation again. The source revision stays the same. `document.IsCurrent(snapshot)` identifies the matching document, source and presentation. `document.NeedsPreparation()` stays true until the replacement arrives, even if the previous result is final. An obsolete presentation returns `content.ErrStalePreparation` from `Accept`.

`Task.Cancel` requests cancellation. The next preparation starts only when the preceding `Run` returns and its owner receives the result. Keep the scope alive between chunks. Closing it revokes delivery.

## Prepare the target width before painting

The renderer returned by `markdown.Look.Renderer` produces a passive `markdown.Snapshot`, which is a `grid.WidthPreparer`. After `Append` or `End`, the renderer can build on the last compatible body. `Refresh` and `Finish` discard that reuse hint, so a changed external resource or corrected source can update any block. The Markdown renderer checks the original source prefix and normalizes the remaining input. It reuses settled blocks and their layout at the last prepared width. A paragraph split into text, a table or link definitions stays together until the paragraph settles.

Later blocks resolve links against the settled definitions. A definition in the new input triggers a full parse because it can resolve earlier links or change list spacing. Changing the shape of a continued list also requires a full parse.

Parsing alone does not complete width-dependent work. On the worker, call `grid.PrepareWidth(ctx, body, width)` to prepare wrapping and text rows. `grid.PreparedLayout(body, width)` reads an already prepared immutable projection without starting work, allowing permanent capture to pin that projection even when the bounded width cache is later replaced. A body that is not a `WidthPreparer` is its own projection at every width, so the same scheduler serves every renderer.

Install one `Runtime.SetFramePreparation` check with signature `func(width, height int) (bool, error)`. It reads the compositor-supplied size and checks the transcript's retained bodies. A changed width schedules background preparation and returns `(false, nil)`; task completion or `Refresh` wakes the owner to try again. Return `(true, nil)` when ready, or an error to terminate `Run` after an unrecoverable preparation failure. The check must not block. It controls readiness only: scene still owns candidate geometry and atomic frame admission, and `StreamDocument` still owns source revisions and EOF. A stale-width result can retain its parsed syntax while the queue prepares the requested width; it does not need another source revision or another parse.

An ordered repaint waits for readiness and actual writing before acknowledging success. If later input cannot enter the bounded event or byte budget, the owner settles the waiting repaint with `program.ErrRepaintBackpressure` and zero dimensions, then resumes FIFO input delivery. This explicit refusal lets a bounded source advance even when preparation never becomes ready. Once the reader actually observes input EOF, the owner settles any waiting repaint with `program.ErrStopped`, drains the already admitted input prefix and returns the source result. Shutdown does not wait for a worker whose delivery has been revoked. If preparation is pending and the view has pending permanent captures, those captures replace the old live block in FIFO order and transient live UI is discarded. This prevents a retired item in the old view from being printed a second time. Without pending captures, shutdown finishes the previously admitted live block.

## EOF is a semantic boundary

Transport chunks are arbitrary byte partitions. A chunk can split UTF-8, a fence, a list, a raw HTML block or a forward reference. Full Markdown is therefore provisional until source EOF and final preparation. The final rendered cells, links and styles must match rendering the whole source, independent of chunk sizes.

`End` advances the revision even when no new bytes arrive. A preview can still improve the displayed body after more source arrives. Only a result for the final revision settles the document. Discard `ErrStalePreparation` results. The document has already accepted that version or a newer one, or a refresh or source correction revoked the snapshot. `ErrForeignPreparation` means the snapshot belongs to a different document.

## Retention composes admission

A transcript processes settled items from the front. `KeepCompleted` leaves the newest items of that run interactive. A hard `MaxItems` must leave room for one more item. Without a publisher, a positive `KeepCompleted` retires older items locally and a zero `MaxItems` allows unlimited outstanding work. With both retention settings at zero and no publisher, the default budget applies and all items stay interactive.

With a `Publisher`, zero `KeepCompleted` offers every eligible item in order. Partial and failed documents stay live unless `PublishPartial` permits them. This option requires a publisher. A failed result with no body then gets an empty, immediately written receipt and keeps its original error.

Read `transcript.PublicationError()` when displaying completion. A direct capacity or layout wait leaves it nil. The inline runtime reports changes in capture width and writer progress. Keep frame preparation active after EOF so retained bodies can get a layout at the new width. Acceptance releases the body and its subscription. A saved item keeps its receipt.

Use the receipt to distinguish responsibility transfer from physical writing. Do not append a compensating duplicate after a writer failure or `UnknownPartial`; accepted bytes may already be present. The receipt and the transcript advance as their owners accept and write the capture.

## Bound each stage

| Stage | Owner and policy |
| --- | --- |
| Incoming ordered bytes | `ByteIngress` has its own capacity and cooperative writer backpressure |
| Retained source | `StreamConfig.MaxSourceBytes`; default 4 MiB, atomic refusal on overflow |
| Preview preparation | One worker, latest pending request per document, explicit finite admission budget |
| Width layout and text projection | One derived Markdown width cache; frame readiness and immutable capture consume it |
| Retained active references | `TranscriptConfig.MaxItems`; default 64 except for local retention with positive `KeepCompleted`, no silent eviction |
| Permanent capture | Per-item capture byte limit. Native paint requires a live frame. |
| Pending plus inflight responsibility | Publisher item and total-byte budget, released by writer completion |
| Encoded terminal frames | Exact encoded-payload admission at the runtime/writer boundary |

If final preparation cannot run, `document.Abort(cause)` settles the document in one notification. A previous source error stays in `SourceError` and the refusal is recorded in `PrepareError`. Read `document.Current().Err()` for the combined outcome.

A source-limit error does not silently switch Markdown into plain text or declare a syntactically incomplete prefix final. An application may report the limit, end with an explicit partial cause, or choose an explicitly different product representation.

## Preserve reading intent

The default transcript follows new content. Manual scrolling keeps a logical reading anchor across reflow when the projected text remains equivalent. Selection is based on content identity and logical positions, not physical row numbers. Sticky headers, selection and pointer mapping share the same candidate layout.
