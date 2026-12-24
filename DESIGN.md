# Oolong design

This document describes the implementation in this checkout. [README.md](README.md) is the entry point; [core architecture](docs/core/architecture.md) explains the runtime and scene, and [prior art](docs/decisions/prior-art.md) records the primary sources behind the design decisions.

## Goals

Oolong supports terminal interfaces whose content, interaction and external work have different lifetimes. It aims for predictable reading and input for users, composable contracts for developers, and explicit identities and outcomes for agents.

The design has one rule that applies at every level: every fact has one owner that can advance it. Another object may encode, cache or project that fact, but may not create a competing transition. The public API and the physical directories follow the same hierarchy: core primitives, base behavior, kit appearance and optional extensions.

## Ownership map

| Fact | Advancing owner | Read-only or bounded projections |
| --- | --- | --- |
| Control sequences, OSC command numbers and session requests | `core/ansi` | Terminal encoders, input decoders and the PTY screen model |
| Escape ambiguity and its deadline | `input.Parser` owns ambiguity, and `input.Stream` times it. | Local terminal input and the SSH adapter |
| Terminal event admission and queue charge | `input.Validate` admits each concrete report and computes its charge in the same decision. | The test host, the immutable scene capture and the runtime input queue |
| Text a keystroke enters | `input.Key.Typed` | Editor insertion and application routing of typed text |
| Terminal identity read from a session environment or a reported name | `termenv.Lookup.Terminal` and `termenv.Recognize` | Wheel batching, image protocol and keyboard compatibility policies |
| Whether a reported terminal background is light | `grid.Ground.Light` | Default themes and application syntax or diagram themes |
| Clipboard wire slot and reply delivery | `clipboard.Channel` owns the outstanding wire query and its independently revocable delivery. | Input decoders and the caller awaiting the result |
| In-flight image requests and allocated images | `term.Terminal` correlates request numbers with the image IDs assigned by the terminal emulator. | Worker calls awaiting confirmation, acknowledged resource handles and ordered deletion |
| Logical row coordinates | Each layout composer uses `core/layout` arithmetic. | Drawing, clipping, hit testing and text projection |
| Drawing lease, requested cursor and accepted cells | The grid frame buffer reserves the candidate. `grid.Output` transfers admission or abort back to that canvas. | Screen and inline encoders, committed cell differences and the borrowed view |
| Frozen terminal cells | The capture viewport owns width and ground. The publisher reads both at admission. `grid.Frozen` owns the accepted cells and their reflow. | Detached public cell slices and inline encoding of atom runs |
| Attachment, mount generation, focus, modal eligibility, pointer capture and semantic targets | `scene.Root` owns attachment and revision. A pagination cursor identifies an omitted node in that revision. | `Element`, `Attachment` and `Target` handles, automation, semantic observations and written frame history |
| Single-child content and focus transfer | The scene group owns the installed child. Panel and viewport use the same internal operation to replace it and to transfer focus from the old subtree. | Panel and viewport content, layout and focus requests |
| Which content an attachment represents | The controller. If the whole element shows one thing at a time, it supplies a `scene.ContentVersion` through `ElementConfig.Content`. Otherwise it names the parts, such as the rows of a list or the blocks of a transcript. | Frame geometry, pointer capture, the names in staged projections and `Semantic.Content` in observations |
| Staged geometry and its revision | The scene frame candidate enlists projections and holds the previous input history during admission. It restores that history on abort and publishes the new revision on commit. | Controller snapshots, hit geometry, routed input and the popup laid out beside an element |
| Shortcuts and their registration order | `keymap.Map` owns ordered bindings and advances one revision after an admitted change. A control, or the `base.Shortcuts` around an application's content, reads its map through one `base.Bindings`, which owns the sequence in progress and the item it was typed at. | The prefix index, help and subscribers |
| Editor geometry | `text.Layout` resolves wrapping and coordinates. | Caret placement, selection painting, hit testing and the rows a reveal scrolls to |
| Reading position and what the reader asked to see | `base.Scroll` keeps the last command: where the reader was, whether they follow the end, and the content they asked for. A target names an item, a caret or a match, so the frame that shows it decides its rows. | Frame offset, editor caret, list cursor, revealed transcript item or match, and restored reading position |
| Paragraph link positions | `core/link` detects logical byte ranges. `kit.Paragraph` maps the overlapping ranges to columns using the paragraph's wrapped rows. | Painted hyperlinks and pointer lookup |
| Width-dependent layout of a rendered body | A `grid.WidthPreparer` owns its prepared projection for each width. `grid.PrepareWidth` and `grid.PreparedLayout` own the rule that any other body is its own projection. | Preparation workers, frame readiness checks and permanent capture |
| Streamed source, EOF and accepted preparation | `content.StreamDocument` advances the source version on EOF and keeps the complete last accepted preparation with its own source identity. | Immutable source snapshots, renderer results, the transcript and status display |
| Publication admission and pending responsibilities | `publication.Publisher` assigns each ID to its receipt and reserves capacity until settlement. A batch supplies ordered frozen captures to the inline canvas. After writer admission the ledger holds the receipt and byte charge. | Program pacing, receipt snapshots and terminal history |
| Encoded output admission and writer completion | `term.Writer` owns the accepted and written sequence watermarks. | Publication and scene written-watermark projections |
| Live host capabilities | `program.Runtime` publishes an immutable host binding and revokes it at shutdown. | Owner actions, worker image calls and the detached startup environment |
| Scoped work eligibility | `scene.Root` owns each mount lifetime. The runtime checks session ownership when creating a scope. | Scope cancellation, timer admission and owner result delivery |
| Worker result, delivery and cleanup | `program.Task` claims or revokes `Apply`. On revocation the runtime joins the worker's `Discard` before returning the host. | Installed results, release errors and settlement observations |
| Byte ingress | The dispatcher owns delivery admission. `program.ByteIngress` owns the byte budget and final batch. | Background producers and the owner-side consumer |
| Answers | The control that asks, or the `base.Value` it shows. A `Value` can be shown by several controls, decides each request and knows whether one is waiting. | Form output, semantic values and kit paint |
| What is wrong with an answer | `base.Field` owns its latest check, which counts while the control has the answer it was about. | The row below the control, semantic descriptions and form admission |
| Editable text, revision and undo history | `base.EditSession` owns the line table and element marks. An edit supplies the changed lines to each view and the displaced lines to history. The last change supplies the committed revision. | Form, plain or skinned editors, text layouts, selections, change maps and automation |
| Where an editor edits | `base.Editor` owns its cursor and selection. It counts every change of them or of the text as a new location, which never returns. | Paste targets, and what a completion without a rule for its token was offered for |
| Form admission, settlement and supersession | `base.Form` owns the attempt. The application reports whether it accepted work and receives cancellation by attempt ID. | Submission snapshots and semantic actions |
| A collection's items, their rows and the cursor | One rows implementation inside `base.List`, `base.Tree`, `base.Select`, `base.MultiSelect` and `base.Completion` keeps the items in the caller's order, which of them have a row, and the cursor. A key names an item for good, and a place names it until the items are replaced. | A pattern, a sort and closed branches prepare the order of the rows. Frames, presses and key sequences hold names, and look up the present row. Painted rows, semantic pages and public views are detached. |
| Pattern and sort order of a list | `base.List` | The order of the rows, matched offsets and heading marks |
| Title, width, text and comparison of a table's column | Its `kit.DataColumn` | The heading row, the cells and the orders the list offers |
| Where the columns of a table stand in one frame | The layout that `kit.DataTable` stages before its titles and rows are painted | Titles, cells and the column a press lands on |
| Open branches of a tree | `base.Tree` keeps them with the items. `RowsConfig.Key` carries them to a replacement. | The order of the rows, branch marks and semantic actions |
| Chosen options | A `base.Select` answers with a `base.Value`. `base.MultiSelect` owns the places of the options taken. The value of an option carries either to a replacement. | The cursor of a `Select`, painted marks, validation and semantic values |
| Command identity and ranking | `base.Commands` owns registered text, spellings and recent use. Its stable query ranks matching registrations. | Candidates, lookup results and caller-owned alias slices |
| The latest question and whether it still waits for its answer | `base.Lookup` owns the request, which is its identity, its context and its right to one answer. | Whether a completion or a picker is pending, and the busy state of the list a picker fills |
| What the candidates of a completion are for | `base.Completion` keeps the token and the location of the editor together with the candidates. | Whether the popup is open, what keys, clicks and actions reach, and whether an answer still counts |
| What a picker searches for | The text of its query, which its edit session owns. | The pattern of its list, and the revision last searched for |
| The items in the list of a picker | Without a `Source` the caller, through `List.SetItems`. With one only `base.Picker`, which passes on the answer its lookup accepted. | The rows of the list, and what keys, clicks and actions reach |
| Virtual item heights and row prefixes | `base.VirtualWindow` owns measured heights for a source revision and width. Its row index sums heights over fixed intervals of source indices. | Estimated extent, visible items, materialized scene children and exactness |
| Retained content references, their passive revisions, retention and reading intent | `base.Transcript` and its scroll and selection state. Its committed text rows supply cell coordinates. | Transcript layout, logical copy text, search matches, selection rectangles and the transcript skin |
| Application theme: the style of each role and the glyphs of the furniture | `kit.ThemeRoles` defines the roles. `kit.ThemeOwner` advances the theme. | Immutable scopes, instance overrides and the theme each live skin resolved |
| Code gutter and text coordinates | `kit.Code` splits the available columns once per operation. The text wrapper owns continuation and gap metadata. | Height, gutter painting and selectable rows |
| Markdown content and layout | `markdown.Render` and the registered whole-document renderer produce the same immutable `markdown.Snapshot`. It memoizes one width. Its measured layout owns the row projection for that geometry. | Individual blocks, clipped drawing, width preparation and selectable rows |
| SSH input lifetime | The SSH source derives intake and delivery cancellation from its session and explicit close. The caller owns the channel and any read already in flight. | Decoder, reader, events and terminal teardown |
| What a frame still waits for | `preparation.Queue` keeps the latest frame that asked: its content, the revision of that content and the width. | The layout its worker makes next, and the failure it repeats until something else is asked for |
| Configuration and source files | Constructors validate explicit `Config` values. Adapters own environment lookups. Example commands own local files and subprocesses. | Terminal capability snapshots, adapters and demo output |

An owner boundary is justified by its guarantee, not by how many implementations currently exist. No compatibility layer copies an old model alongside the new owner.

## Core, base and kit

Core provides terminal-neutral values, cell drawing, Unicode geometry, scene attachment, typed actions and runtime composition. It cannot import base or kit. Base composes these primitives into editing, forms, choices, overlays, reading and virtualization. Kit fills appearance slots on those existing behavioral elements and combines components through scene groups.

A skin shares the same element identity and controller as its base behavior. It cannot create a second route by wrapping Draw and Handle methods. Focusability and semantic availability belong to the scene and behavior; a color token cannot decide whether an action is allowed. Application, subtree and instance theme values resolve through immutable scopes from one mutable theme owner.

Configuration errors are wiring errors. Base and kit constructors panic for a configuration they refuse, and a `Validate` method on the configuration answers the same question for settings read from outside the program. A nil or zero controller is likewise a programming error rather than an empty value, so no method reads one as empty or ignores a change made through it. The constructor builds the one element of a control together with it, and input reaches the control only as that element's `scene.Event`. List-shaped controllers embed one set of rows that has no element of its own; the controller that embeds them supplies the single identity its scene sees.

Extensions consume small core content or host contracts. Markdown, code highlighting, mathematics and diagrams are not implemented as branches inside core. Each dependency-heavy extension is independently versioned.

## Frame and input transactions

Scene preparation produces an immutable candidate. Geometry, semantic observations and per-component snapshots become current only after compositor admission. Aborting a candidate keeps the prior complete projection. Source and controller changes already made on the owner turn remain facts; a frame abort does not undo them.

A controller stages its geometry only through the root that mounts its actual Element. Read-only composition borrows exclude model changes, attachment changes and snapshot staging or refinement. An unsettled candidate excludes a new read-only borrow, so a previously admitted Commit never needs to invoke callbacks or acquire another permission. The same scene phase owns these rules before and during publication capture; components do not keep separate capture locks.

Pointer events use the frame that the terminal showed when they arrived, or the one that their source has seen. The scene keeps the last frames with the sequences they were written under, and the writer tells how far the output had come at a given time. Nothing else decides, so a report gets the same frame whether it is read before the next one is prepared, during its admission or after its commit. A candidate that the writer finished early counts once it is committed, and an aborted one never does. During a write the terminal may show the new frame or the one before. A report then has both, and what they do not agree on is not known: a control receives it only at one place with one content, and a question about a projection needs one answer. A captured pointer that has not moved since the press keeps the frames of the press, because its user has not aimed again. A resize invalidates incompatible geometry, and written history is bounded. Newer geometry must not reinterpret an old cell coordinate. Capture, focus and modal routing are owned centrally by the root rather than by independent component containers.

Each paint callback borrows its cells and geometry together. The scene candidate enlists one producer per projection and supplies its layout revision at commit. The paint lease expires at callback return and suspends writes during a read-only borrow. The original hit and each receiver authorize a pointer route; a press cannot be carried into replacement content by a different participant.

The runtime composes scene candidates, publication candidates and exact terminal payloads before committing their corresponding owners. The canvas reserves the output for screen frames, inline frames and inline finish through one path, and `grid.Output` settles that reservation. A refused writer admission leaves candidates retryable. Every writer drain projects the confirmed prefix, including when waiting for its suffix times out. Callbacks are not invoked halfway through the commits.

## Text and editing

`core/text.Layout` owns the mapping between logical text positions and cell geometry. Grapheme clusters, soft wraps and wide cells are resolved once through shared layout atoms. Editors share an `EditSession`; views retain their own reading and composition policy without owning another editable string or undo stack.

A transcript frame retains its width and any prepared drawable selected there. A smaller destination clips those rows. Transcript selection uses content identity, source revision and logical positions. A renderer's meaningful rows provide its copy-text interpretation. A width change preserves selection only while that logical text projection remains equivalent. Arbitrary rich-format source maps are not inferred from painted cells; a renderer must provide any stronger semantic mapping it promises.

## Source and publication lifetimes

The application selects the renderer when it asks for a preparation. StreamDocument stores bounded source and accepts preparation for the matching document identity and revision. A preview can be replaced by later preparation. A preparation that failed or never started is accepted like any other, so the document alone reports how it ended. The scope of a `preparation.Queue` is its lifetime. End-of-source starts a final revision even if no extra bytes arrived.

Markdown preparation uses the entire immutable source snapshot. Later reference definitions and syntax completion can revise earlier preview rows. Final rendering is tested against whole-source rendering across arbitrary chunk partitions. This deliberately removes the old prefix publication protocol and its chunk-dependent language semantics.

Transcript adds a source subscription once. Its retention policy decides when a complete leading reference can leave the interactive surface. `KeepCompleted` retains a bounded recent run; `MaxItems` limits active references. Publication capacity refusal keeps the content and subscriptions available; deferred publisher progress resumes admission. Retirement releases source, body and subscription references while preserving the item identity and receipt.

Publisher bounds pending items and bytes. Capture draws through a window of scratch rows and charges storage for retained atom runs, row boundaries, text and link targets. Frozen reflows the runs for public cell snapshots and for the inline compositor, which encodes the runs directly. Native terminal paint is refused for permanent history because a stable native region cannot be promised there. The compositor, which knows the actual encoding and viewport, checks encoded-payload limits. Accepted, Written, Failed and UnknownPartial remain different receipt outcomes.

## Work, actions and automation

Background work is scoped to an application or attached element and returns through typed owner delivery. Worker cancellation does not imply that owner delivery happened; completed work can still become obsolete before application. Shutdown closes admission before draining accepted responsibilities and settling resources.

Runtime operations acquire an immutable host binding. Shutdown revokes that binding before settling work, and a worker that already acquired it uses the same services for its call. The startup environment remains a detached value.

A typed scene action describes availability and invokes the same controller command used by input. Automation observes bounded snapshots and resolves locators on the owner turn. Duplicate matches, stale targets, truncated observations and unsupported actions are explicit results. Observing the interface does not mount hidden content or mutate focus.

## History and resource limits

Retained interactive content, permanent terminal history and application archives are separate lifetimes. The terminal owns already written history. An application may retain a searchable archive and supply a virtual source; core does not silently duplicate all published source into a second archive.

VirtualWindow retains a bounded key index and height cache and materializes only its active range. Unknown heights use explicit estimates. Exactness is observable, and source revision changes invalidate stale measurements. Each new source revision validates all keys once. At a given width, a sparse tree stores row totals for measured intervals. A seek skips offscreen intervals by their totals, and a refused resolution discards its candidate root.

Budgets exist at each actual stage: ingress bytes, source bytes, retained references, materialized nodes, capture storage, pending publication, encoded frames and writer queues. A limit produces refusal or backpressure at its owner. It does not silently discard content or switch a format's semantics.

## Verification and remaining limits

Tests cover scene atomicity, stale input, logical text mapping, model reentry, source partition equivalence, retained-heap bounds, publication retries, partial writes, resize behavior and native-resource lifetime. Architecture checks derive imports from Go package facts. Documentation tests compile the tutorial, check translations and resolve repository links. [CONTRIBUTING.md](CONTRIBUTING.md) lists the gates.

This version supplies composition primitives rather than a persistent history database, a universal rich-format source map or automatic materialization of every offscreen automation target. Those features require a concrete data owner, storage and loading policy, and useful workload evidence. [ROADMAP.md](ROADMAP.md) describes their acceptance criteria.
