---
title: "Decision: one advancing owner"
description: Record the ownership decisions behind the breaking redesign.
contentType: Conceptual
---

# Decision: one advancing owner

Language: English | [简体中文](../zh/decisions/ownership.md)

## Decision and premises

Accepted for the 2026-10-30 redesign. `AGENTS.md` requires one fact, one owner and composition over inheritance. Earlier API shapes are not compatibility constraints. A structural or lifecycle defect is repaired at the owner rather than arbitrated by synchronization rules.

## Consequences

Scene is the actual attachment, focus, event and semantic mechanism. Base controllers own value and interaction facts. Kit fills appearance slots and composes real parts. Typed actions unify availability and execution. Scoped resources separate cancellation, worker outcome and delivery. StreamDocument owns source revisions; Publisher owns accepted permanent output.

The old component adapters, independently writable accessor-backed field values, incremental Markdown publication-prefix protocol and inline open-row queue are removed. Their useful guarantees survive as new owner contracts and regression tests; their old public shapes do not survive as compatibility wrappers.

## Documentation and package direction

Actual Go imports define the architectural dependency graph. Comments can mention upper-layer consumers, and documentation can navigate to compositions. A comment mentioning `kit` is not a dependency from core to kit. Gates continue to enforce real import direction, pure rendering, owner lifetimes and API migration evidence.

The English and Chinese documentation both describe the current contracts under `core`, `base`, `kit`, `guides` and `decisions`.

## Verification and limits

Observe a fact through its public projection and attempt to violate its boundary: mutate during paint, reuse a detached target, apply stale preparation, admit oversized output, abort a frame, or observe before physical writing. Tests must preserve those failures across refactoring. Performance remains a measured property of a stated workload.

## Ownership boundaries

An empty Markdown document has valid geometry with zero rows. Its snapshot owns preparation and readiness, so measurement, painting and copy use the same empty projection before any blocks arrive.

An external drawable can supply a logical height in one call. Transcript and Markdown composers refuse an unrepresentable exact row range before replacing accepted geometry. Clipping and approximate viewport calculations continue to use saturating layout arithmetic. Terminal graphics allocate nonzero 32-bit request numbers for probes and uploads through one process-wide sequence. Exhausting the wire range fails at allocation, where reuse can be prevented.

Screen and inline canvas operations share drawing leases, the requested cursor and publication admission in the frame buffer. The screen encoder owns its absolute output position. The inline encoder owns its relative anchor and the transition that leaves the live block in terminal history.

The document checks source identity and revision before accepting a prepared result. The scheduler discards a result when the document rejects it as stale. The document retains the complete result, so the displayed body and any preparation error belong to the same revision while newer work is pending. The initial empty source has revision 1. A prepared revision of zero means the first result is still pending. Ending the source creates a new source revision, even with the same bytes.

Transcript advances its displayed content revision when it accepts a body or its retained collection changes. Pending bytes preserve the reader's search results. At a given width, each retained item keeps the measured drawable and text mapping from its last committed frame while its accepted body revision holds.

A scope validates its attachment against the session once and observes that mount generation's end signal. The scene retains sole control of the generation. Runtime shutdown cancels scopes before stopping the delivery queue. A task records `Delivered` when it claims `Apply` and uses a settlement signal for callback unwind and disposition.

The compositor observes both drain completion and the writer's error before changing display ownership. A failed frame can count toward completion. Receipt settlement first accounts for the written prefix, then closes the remaining publications with the transport failure.

A collection never reorders its items. A pattern, a sort and closed branches each prepare another order of the rows through pure callbacks. The shared collection owner publishes that order together with the cursor, so undoing one of them has nothing to restore. The workspace command likewise derives the public module set from Go package facts in one scan for each release target.

Transcript uses committed rows for physical cell queries and a logical layout for copy text across wraps. A prepared drawable supplies both its cells and its selectable rows. Repainting the committed frame clips at its original width. The editor keeps one current layout cache. A composition copies the rows it places.

Scroll keeps the reader's last command: where they were, whether they follow the end and what they asked to see. The request names content rather than rows, because a resize or a revision before the next frame moves rows. The frame that shows it finds the rows in its own layout. A command that follows sooner starts from where the first one leads.

The Markdown width memo publishes geometry before text rows so measuring and clipped drawing can stay cheap. Concurrent work for the cached width reuses its geometry and row memo. Embedded children measure before the memo publication step, so their callbacks can run independently of that step.

The input parser owns whether pending bytes are ambiguous. The stream adds the deadline and shares it with the terminal and SSH event loops.

A scene candidate keeps the list of staged projections and publishes them with its layout revision. The issuing paint callback owns the borrow for refinement. Initial focus has one search within the active modal subtree or root content. It remembers the first eligible target and gives priority to one at or within an autofocus element.

Screen frames, inline frames and inline finish reserve and settle output through the same canvas path. Each encoder supplies its terminal bytes and the baseline to install on commit.

Form owns supersession of accepted work, including when an older callback reports acceptance after a replacement. Cancellation carries the older attempt ID. Multi-select owns which options are taken, and paint and automation read that from the same row.

The runtime admits capability calls through one immutable host binding and revokes it before settling work. The binding captured by an admitted call stays valid for accessing its services. The dispatcher reads its owned queue prefix under lock and hands the owner the callbacks for one turn.

The SSH source shares one lifetime for stopping reads and event delivery. The session channel owns any read already in flight. The clipboard channel consumes a matching reply to discharge the wire query, and decodes payload only for a live delivery.

The latest example viewport owns queued layout demand, including a request that is already satisfied. Transcript pointer selection derives a logical point from the offset of the selected band of the committed frame.

A display atom’s head owns its style and link. Inspecting a continuation column reads that appearance from the head. Frozen rows reflow runs of atoms into public cell snapshots or directly into the inline encoder. The writer reports its confirmed prefix independently of a wait result, so a timeout still advances scene progress and receipts for earlier writes.

A virtual window seeks by interval row totals. It reports an exact extent once its row index contains a measurement for every item. LaTeX derives clipping and alignment from one row projection shared by paint and selection.

A virtual window takes a row offset and does not scroll by itself. Its elements have to be mounted before a frame is painted, while a `base.Scroll` settles its position during painting. A window that scrolled would also need a position that names an item, because rows move when an estimated height is measured. A `base.List` needs neither: it only draws its rows.

A publication batch keeps its frozen content readable. Once the writer accepts the frame, the publisher needs only the receipt and byte charge until the writer reports completion. This lets a slow writer exert backpressure while releasing captured cells. During scene frame admission, input still sees the previous frames, with the candidate beside them. Commit adds the candidate to that bounded history and abort drops it. Input that arrives in the gap keeps both until then, because the writer may have shown the candidate before its commit.

Command registration owns compact, immutable strings. Readers can share those strings and receive their own alias slices. A collection reads its items' keys, text and depths under its control's read-only borrow, including source refreshes before mounting.

Diffs detach line text and paragraphs detach span text and links from the caller's source buffer when accepting input. A reader of complete hunks or logical lines gets independent slices and can edit the snapshot. Sharing the already owned strings keeps reading a snapshot independent of the number of text bytes. A code block uses its paragraph for the same guarantee. A clipped row may still reference part of a larger line and detaches its text when transferring ownership.

A grid view intersects its assigned clip with current surface storage before accessing cells. The boundary moves when a retained surface shrinks. Appearance operations then visit each display atom whose head falls inside the clipped region, including the rest of a wide atom.

A key map owns the order of its bindings. Adding one binding inserts its sequence into the prefix index. Bulk changes rebuild that index from the installed order. The map advances the matcher revision before publishing the committed state to consumers. A control's `Bindings` selects its effective map and captures keyboard ownership when dispatching an action. It also remembers the item a waiting sequence was typed at, so an action cannot reach another one. An application's own actions have a `Bindings` in the `base.Shortcuts` around their content, so no control's map carries them. A help row reads the same maps when painting.

A value and an editor know the controls that show them through one kind of registration. The control holds it and the model refers to it weakly, so a control ends with its last reference however long a shared document lives. What controls derive from a value is in line with it before anyone hears of the change.

An editor counts every change of its text, cursor or selection as a new location, so no location ever returns. A paste that waits for its text and an offer without a rule for its token compare that one number. Comparing the positions instead would take a cursor that left and came back for one that never moved.

A completion keeps its candidates together with what they are for: the token, and the location of the editor. Whether that is still so is asked in one place, and the popup, the keys, the pointer, automation and a late answer all depend on it. Leaving the editor therefore needs no clean-up that an entry point could miss.

A picker remembers which revision of the query it last searched for. An edit, an arrival on the screen and a search that was given up differ only in that number, so none of them needs a rule of its own. It empties its list before it asks, as one change with an answer given at once. A search that waits, panics or is overtaken by another one then leaves nothing to clean up, and nobody has to compare the list to learn whether it was answered. An edit off the screen empties the list as well and only puts off the question. With a `Source` nobody but the picker fills the list. An item from elsewhere would belong to no question, and every key, click and action would have to check for it, so the list refuses it before anything changes.

A value staged for a frame carries the transaction it was staged in, and the frames that publish it know its snapshot by an identity rather than by the control it is part of. Another root cannot read what may still be aborted, and a frame on the terminal keeps no control alive.

Collection controls copy borrowed items at admission and hand the order of the rows they prepared to the shared collection owner. The items themselves are copied once, however they are narrowed, sorted or folded. A retained table layout owns its column definitions. Direct painting borrows those definitions for the duration of its projection.

The text wrapper records the gap consumed before each continuation. Code and paragraph projections carry that record even when the preceding row is outside the view. The code gutter consumes up to the available width, which fixes the source origin for both painting and selection.

An edit publishes a new line table. History shares that version with the session's caret mapping. A changed line owns its surviving bytes, allowing the original allocation to be released when history drops the old version. Element marks shift in place, so recording an edit copies them once. Undo and redo transfer the saved marks and use one inverse change for history and peer views.

A text layout owns the ordered byte intervals and hit affinity of its visual rows. A hit is a grapheme boundary. Logical caret and selection queries search these intervals. At a soft break the earlier and later row share a byte, so caret placement also reads affinity and the reserved insertion cell. The editor owns selection across hard newlines and masked text.

The edit session admits a caret against its current lines and disjoint whole-grapheme elements. Navigation and deletion share the same step across a grapheme, word, element or hard newline. The last committed change supplies the revision seen by every attached editor.

A viewport and a panel each hold at most one scene child. Both replace that relation through the same operation and request focus in the new child when the old subtree held it. Reading an uninitialized slot returns an empty element. The scene group is the sole record of an installed child. The replacement operation stays internal to these containers. A dialog owns a parked child while closed, and layers retain their overlay order.

ANSI parameter syntax has one parsed field sequence with group boundaries. Missing numeric fields have the protocol default of zero. Validity is derived directly from the stored values. Malformed fields remain visible to readers so keyboard reports can reject the whole sequence and independent rendition or capability claims can be interpreted individually.

An observation that needs another page creates a bookmark for the first omitted node. It captures the path and semantic parents while returning through the tree. The bookmark also owns the model revision, origin, requested depth and modal target. Independent readers can replay it with a different page budget.

A projector's first row starts a new block, even when it came from the middle of a wrapped paragraph. Within the block, each row owns its wrap gap. Transcript keeps only these displayed rows for a block. Copying, searching and selection identity read the logical text from them. A revision shares the rows and block placements before its first change with the committed frame. A caller reading a row window gets detached rows, including any wrap from just above the window. Blocks without text still occupy their physical row slots.

Selection identity includes the displayed bytes and the positions where a forced break splits a grapheme. A change of style or an ordinary soft wrap keeps the same identity. An independent modifier that would otherwise join its neighbor changes it.

A stream document reports completion through `DocumentState.Settled`. The transcript owns the retained prefix. With a publisher it offers final bodies in order, including partial or failed work only under `PublishPartial`. Without a publisher a positive `KeepCompleted` retires surplus settled items locally. The head item holds the current admission refusal. Once accepted, its receipt owns the write result.

One transcript owns the items it retains and the reader's place among them. Retiring an item moves the scroll position, the selection, the pinned headers and the current item in the same step. A separate log would have to announce that step to every reader, and refuse changes while any of them is being painted. That becomes worthwhile when two views show the same items at once, as two editors share a `base.EditSession`.

A field checks its answer when focus leaves what it holds, and keeps no copy of the focus state. A check counts while it is the field's latest and the control still has the answer it was about. A callback that starts another check or changes the answer therefore ends the check it runs in, and what it found cannot be published.

A rendered body that can complete its layout at a width off the UI owner implements `grid.WidthPreparer`. The grid package owns that contract and the rule that any other body is its own projection at every width, so a scheduler and a renderer cannot disagree about it without a compile error.

The local terminal and the SSH host each own their input loop. Decoding, escape deadlines and clipboard replies belong to `input.Stream` and `clipboard.Channel`; what remains is transport lifetime, and the terminal's handover, probe continuation and console records have no SSH counterpart. A shared loop would need a hook for each of them.

[DESIGN.md](https://github.com/Tangerg/oolong/blob/main/DESIGN.md#ownership-map) keeps the one ownership map. The architecture page and the architecture work record link to it rather than copying its rows.
