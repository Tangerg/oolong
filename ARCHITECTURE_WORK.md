# Architecture work

This is the working record for the audit started at `9f2887e`. The second through eighth passes started from `c97fbdc`, `c79e795`, `eaee18f`, `584c3fe`, `b2302b1`, `35fca35` and `5c92d06` respectively. The ninth through thirteenth passes started at `8764755`, `7e0b04d`, `0f3e870`, `11e670b` and `d84aad8`. The [design](DESIGN.md) gives the ownership model. The [ownership decision](docs/decisions/ownership.md) records the reasons for those boundaries.

## Architecture and dependency map

Oolong is a Go library for terminal interfaces. Screen and inline programs compose the same input, scene, editing, content and output contracts. In the inline case, published content moves from the live transcript to terminal history after admission and writing. The examples own their application models, such as a conversation or a command run.

| Boundary | Implementation and direction |
| --- | --- |
| Protocol and geometry | `core/ansi`, `input`, `layout`, `grid` and `text` provide escape encodings, decoded events, coordinates, cells and Unicode projection. The grid consumes layout arithmetic. |
| Runtime and I/O | `core/program` coordinates scene candidates, publication, presentation pacing, the writer and scoped work. `core/term` adapts local terminal I/O and owns terminal modes. `core/process` owns OS process lifetimes on Unix and Windows. |
| Interaction and appearance | `base` combines scene, content, publication, key maps and text into controllers. `kit` provides themes, glyphs, paint and composition. Human input and `automation` use the same scene and controller operations. |
| Optional modules | Markdown, Highlight and LaTeX consume core text or content. Mermaid consumes process support and an external renderer. SSH adapts an application-supplied channel to the runtime host contract. These modules have independent dependencies and releases. |
| Composition and tests | `examples` composes public contracts and optional modules. `uitest` drives the program in-process. `uitest/ptytest` checks terminal behavior from outside the program. |
| Tooling | `scripts/modules.sh` asks the workspace command for membership from `go.work` and the public module set from Go package facts. The Go architecture tests enforce package directions and API patterns. CI checks both the local workspace and published dependency graphs. |

The [architecture diagram source](docs/diagrams/oolong.architecture.json) describes the main runtime paths. The exact import graph is reproducible from Go package facts. Run this from the repository root with the same target environment as the build. Each output line starts with a package and lists its direct imports. Add `-test` to include test imports.

```sh
set -eu
modules=$(scripts/modules.sh)
set --
for module in $modules; do set -- "$@" "./$module/..."; done
go list -mod=readonly -f '{{.ImportPath}}{{range .Imports}}{{printf "\t%s" .}}{{end}}' "$@"
```

The [architecture tests](ui/internal/arch/arch_internals_test.go) check the permitted dependency graph for cycles and traverse Go source across build tags to check real imports.

## State and data ownership

[DESIGN.md](DESIGN.md#ownership-map) keeps the one ownership map. This record does not copy it; a change that moves an owner updates that table in the same commit.

## Technology inventory

| Area | Technology and owner |
| --- | --- |
| Runtime and tests | Go modules, the standard library, `x/sys` and `x/term` for terminal and OS access, the Go race detector and fuzzing, and PTY fixtures |
| Text and content | Unicode grapheme and width libraries in core, Goldmark and IDNA in Markdown, Chroma in Highlight, Go LaTeX in LaTeX, and Node with Mermaid CLI and a browser in Mermaid |
| Storage and cache | In-memory document snapshots, bounded publication and retained content, and width-specific layout caches. Examples use local files and temporary exports. |
| Identity and authorization | Scene attachment identities scope UI actions. The SSH adapter attaches to channels authenticated by its embedding application. |
| Errors and observability | Public errors, task results, receipts and runtime watermarks expose lifecycle outcomes. Applications choose how to display or log them. |
| Build, releases and documentation | Bash/POSIX scripts and GitHub Actions, published Go versions and the migration ledger, pinned Go checkers, and Node and VitePress for docs and diagram checks |

## Progress and task pool

| Status | Finding | Owner and verification |
| --- | --- | --- |
| Done | A direct table paint copied the column definitions and every title as if a caller retained the layout. | Public layouts own their column definitions. Synchronous paint borrows them for the duration of its pure callbacks. The ownership test covers caller mutation, and a twelve-column paint dropped from 90 allocations to 77. |
| Done | Thirteen controller and skin setters copied strings before deciding whether their setting changed. | Owned text uses the shared setting transition. Only admitted changes detach bytes and wake the owner. Tests cover substring retention and zero allocations on reapplication. |
| Done | Row painters clamped the visible rectangle back to the view's bounds and sometimes measured content even when the whole view was hidden. | Painters use the grid's visible coordinates and stop at the end of their own content. Table configuration is still checked before painting. A differential run matched cells, styles, links and heights across 1,440 clipped draws on nine content types. |
| Done | Resizing an unwrapped text block rebuilt its clipped spans just to count rows. | At positive widths its immutable source owns height. Wrap mode still measures the physical layout. The 64-line resize benchmark fell from 583 allocations to zero, and tests compare measurement with projected rows at changing widths. |
| Done | Weak registrations had separate read and cleanup walks. Editor commits collected their views a second time to wake them. | The registry drops retired references when it captures live members. The editor maps and wakes the same views. Key maps capture open subscription callbacks in registration order. A baseline snapshot still held 128 slots for one live member, and repeated race tests cover cleanup and reentrant notification. |
| Done | On a one-column view, code painted a one-column gutter but reported that source text began at column three. Paragraph also inferred wrap gaps again from adjacent source line numbers. | Code uses one column split for measurement, paint and selection. Paragraph projects the gap recorded by the wrapper, including the first continuation in a clipped gutter. A baseline reproduction and clipped-row mutation test cover both contracts. |
| Done | Lists copied every collection at publication, even private matches, sorted results and visible tree rows. Unsorted tables also repeated list replacement. | Public inputs are copied on admission. Prepared row storage transfers directly to the list. Tree rebuilds reuse their rows and clear retired nodes. Tests exercise replacement aliases, stable identity, projection failures and high-water release. |
| Done | Registering each shortcut rebuilt the index for all earlier bindings. Policy setters and binding changes advanced the matcher version in different places. | The ordered registry owns bindings. A single insertion updates its prefix index and all changes advance the version at publication. A contract test checks ordered replacement and surviving continuations. Constructing the default editor map fell from 883 to 265 allocations. |
| Done | Grid cell reads went through an extra pointer-returning layer. Appearance writes rechecked a surface bound their views had already enforced. | Views project local rectangles against the current surface once. Atom mutations consume the clipped range. Zero-view, retained-view resize and partition tests cover reading, painting and whole-atom ownership. |
| Done | List, table and filter identity callbacks could change their own selection during the first detached refresh. | Identity lookup acquires the control's read-only scene borrow when comparison starts. All three public-entry tests reproduced the mutation on the baseline and now preserve the previous rows and cursor. |
| Done | Paragraph painting and pointer lookup each filtered and projected link ranges. Drawing rows outside every link still sliced the source text. | One row projection selects overlapping detected links and yields their display columns. Tests compare painted and clickable cells across wrapping, indentation, tabs and Unicode. |
| Done | A capped paragraph wrapped every logical line, then truncated and compacted the row buffer. | Wrapping stops at the visible cap. Tests cover overflow within a line, exact fit, a hidden empty line, copying across breaks and changing the cap. |
| Done | Each command query rebuilt the whole registry in recency order and copied the bytes of immutable registered strings into every result. | Registration takes ownership of strings. Lookup and search detach only alias slots. One stable ranking uses name or alias, score, recency and registration order. Registry, palette and example tests cover ordering, replacement and caller mutation. |
| Done | Scene input history represented pending frame admission a second time with a flag in the reader snapshot. | Prepare withdraws the immutable history. Abort restores the same history and Commit publishes its bounded successor. Physical and presented input tests cover the admission gap, rollback, eviction and previously captured events. |
| Done | Keeping a publication batch kept the publisher alive. An admitted receipt also held the entire frozen capture until writer completion. | A batch identifies its immutable queue prefix. The publisher transfers only the receipt and its byte charge to the in-flight ledger. Lifetime tests exercise both reference paths and verify capacity settlement. |
| Done | Empty Markdown documents and snapshots lost their documented projection behavior. | Markdown now uses one preparation path for synchronous projections and keeps empty snapshots ready. Public projection tests failed on the baseline and pass with the fix. |
| Done | Seven example packages built in the workspace and failed against the UI version in their manifest. | The example manifest names the published commit that supplies its API. The workspace mapping is derived again. Standalone example tests and the manifest consistency check pass. |
| Done | Transcript and Markdown could commit wrapped row coordinates supplied by a drawable. | Their layout composers keep exact row coordinates and refuse overflow before publishing geometry. Tests cover the last representable row, retired origins and the previous projection. |
| Done | Graphics probes and uploads could reuse a shared 32-bit wire identity after wrapping. | One terminal allocator refuses on exhaustion. A baseline test reproduced reuse through the upload path. Race coverage checks concurrent callers at the boundary. |
| Done | The example preparation queue independently checked the current revision and supplied a missing-renderer error. | The queue uses `SourceSnapshot.Prepare` and `StreamDocument.Accept` for both rules. Tests cover obsolete results, renderer failures and task rejection. |
| Done | Live skins still described removed options and consulted a fallback palette during paint. | Every live scope is resolved during construction. Tests cover terminal defaults, live owner updates, overrides and an invalid scope. |
| Done | Screen and inline canvases each wired the drawing lease and requested cursor to publication. | The frame buffer owns those operations. Canvas contract tests cover both modes and the terminal reflow suite checks the distinct encoders. |
| Done | The command output integration test used production-sized lines to exercise small admission transitions and timed out under the race detector on the baseline. | The command entry point supplies its decoder budget. The same runner drives the test's smaller byte and span budgets. The test still covers child cancellation, natural exit, styled output, EOF and preservation of the accepted prefix. |
| Done | A scope with an unattached lease panicked during `Build`. Timers and tasks repeatedly resolved the scene target after scope admission. | The runtime validates the lease once and observes the mount's own end signal thereafter. Scope and timer tests cover refusal without consuming capacity and detachment while delivery is pending. |
| Done | Task delivery was claimed internally while its snapshot still reported `Pending`. | The task claims or revokes delivery in one state under its lock. The receipt test reads `Delivered` inside `Apply` and verifies settlement after return, panic and goroutine exit. |
| Done | Scoped timers had two shutdown signals and a separate wait after posting a one-shot callback. | The runtime cancels scopes before stopping the queue. One loop handles explicit stop, scope cancellation and timer events. Clock tests cover one-shot delivery, repetition, explicit stop and program shutdown. |
| Done | Byte ingress polled dispatcher shutdown before making the same admission decision under the queue lock and cleared a byte buffer it immediately dropped. | Reservation owns the live-queue check. Shutdown drops its pending buffer and wakes producers. Existing ingress tests cover refusal, backpressure, ordering and final delivery. |
| Done | Public module discovery requested package facts separately for every member on every target. | One query per target covers every member, reducing 21 calls to 3. An independent package enumeration compares the publication set, and a fixture distinguishes a Windows-only library from internal, command and test packages. |
| Done | Display handover could return a known writer failure while publication receipts still read `Accepted`. | The shared display drain settles known writer failures before returning. A regression test induces an actual writer error during an inline session and observes the receipt in the same owner turn. |
| Done | Table sorted and unsorted refreshes copied rows before preparing changes and copied them again at publication. | Preparation borrows rows for comparison and publication keeps its ownership copy. Tests cover caller input reuse and failed comparisons. A local 4,096-row benchmark showed about 32 KiB less allocated per refresh or sort. |
| Done | Transcript built a full layout for every committed visual row and kept a separate layout for logical copy. | Visual queries use the committed rows' text geometry. The logical layout still joins consumed whitespace. A local wrapped mixed-width workload reduced map allocations from 2,258 to 1,151. Tests cover wide atoms, tabs and reflow. |
| Done | An edit rebuilt cursor geometry before and during document commit, and rechecked mutation eligibility without an intervening callback. | Committing the document clears the old cached rows and updates the initiating view's reveal once. The existing insertion and backspace benchmark dropped from 68 to 42 allocations. Shared-session and undo tests verify the transaction. |
| Done | The input stream kept its own flag for parser ambiguity. | The stream asks its parser whether a deadline is needed. Escape timing, fragmented protocol input and SSH input tests cover this authority. |
| Done | A composed text projection cloned all the rows returned by a child, including rows discarded by placement. | Rows are copied directly into their placed slots with the same ownership copy used by `CloneRows`. A 512-row fixture placed at height 40 dropped from 1,027 to 82 allocations. The existing height test also checks that rows remain detached. |
| Done | A same-width Markdown measurement could evict a layout that had already prepared its rows. | Publishing a width keeps any concurrently admitted layout for that width. The layout owns placement and its exact row bounds. The regression test finishes both operations in the failing order. |
| Done | Prepared results carried source strings and rechecked EOF even though EOF already advanced the version. | Preparation carries just the identity and revision used for acceptance. Tests verify foreign, stale, repeated and pre-EOF results. |
| Done | A staged snapshot kept the transaction pointer and checked it again during refinement, commit and abort. | The candidate owns its enlisted projections. The paint lease owns refinement, and the layout supplies the committed revision. Scene tests reject duplicate producers in one frame and across roots and exercise read-only and expired leases. |
| Done | A form replaced during its submit callback could lose the ability to settle work without informing the worker. | The form revokes accepted work by attempt ID even when that acceptance is reported after replacement. The regression test observes one cancellation and checks that the replacement keeps its own settlement state. |
| Done | Screen, inline and inline finish each managed reservation, refusal and settlement of the same kind of output. | The frame buffer prepares the output, and `grid.Output` settles it. Tests cover encoder interruption, writer failure, reentry, abort and anchor settlement. The terminal emulator verifies both encoders. |
| Done | Default focus searched once for autofocus and again for the first eligible target. | A single search records the tree-order default and gives priority to autofocus. Focus cycling uses the same bounded traversal. Scene tests cover initial focus, modal priority and opener restoration. |
| Done | Painted choice rows and automation determined alias membership separately, and toggling copied the privately owned indices. | Multi-select uses one membership query for both projections and edits its owned indices. Existing tests cover rendering, automation, alias toggles, limits and validation. A local 128-option workload with 64 chosen values went from 1,056 bytes and one allocation per toggle to zero. |
| Done | An image worker could read the host services while shutdown zeroed the same struct. | The runtime atomically replaces the immutable binding with a stopped value. A public worker query reproduced the race on the baseline. The regression and retained-handle tests cover revocation and cleanup. Display handover also uses the capability obtained at admission. |
| Done | A late reply for a revoked clipboard request still decoded its data. | Wire ownership ends when the matching reply arrives. Payload decoding belongs to a live delivery. A maximum-size late reply went from about 213 KB and two allocations to zero in a local benchmark. |
| Done | Returning to an already prepared width left a queued resize able to replace that layout. | The latest viewport replaces queued demand, including when the new demand is empty. A regression drives a 40-to-20-to-40 resize during source work and checks that the unused width never starts. The queue drops pending requests directly. |
| Done | Exact and clamped transcript pointer paths repeated the conversion to logical rows. | Selection chooses the presented band once and uses its offset for both press and drag. A differential check covered 924,800 point and mode combinations, including clipped and empty bands. |
| Done | SSH input selected between parent cancellation and an independent stop channel at every delivery boundary. | A child context gives intake and delivery one stop signal. Synchronized tests cover both closing the source and cancelling the parent while a channel read is in flight. |
| Done | The dispatcher copied queued records into a batch before constructing the callbacks for its owner turn. | The dispatcher projects the callbacks under the existing queue lock, releases the prefix once and removes the unused batch API. A local 64-callback fixture went from 3,824 to 2,672 bytes per turn. |
| Done | Inline output copied frozen cells for its own encoder and made a temporary encoded string for each row. | Capture owns reflow. Public row queries detach their results and the inline encoder borrows cells while writing into the frame buffer. A local 40-row same-width fixture went from about 146 KB to 9 KB allocated per preparation. |
| Done | Each virtual-window refinement allocated row prefixes and searched every source item for the visible range. | Resolution reuses one prefix slice and locates the first intersecting row by binary search. Exactness follows the height cache. The 100,000-item width-change fixture went from about 2.01 MB to 0.81 MB allocated per resolution. |
| Done | A timed-out writer wait left already written scene and publication progress unreported. | The compositor observes the confirmed prefix after every wait result. The regression checks scene and publication progress before retrying the unwritten suffix. Producer refusal also settles confirmed publication receipts while the scene is borrowed read-only. |
| Done | LaTeX drawing and selection each calculated the horizontal row placement. | The formula uses a single row projection for clipping and alignment. Alignment, selection and purity tests exercise the public entry points. |
| Done | A session revalidated its construction settings when it claimed the stored configuration. | The constructors validate the configuration before storing it for the one-shot launch. Existing tests cover invalid configuration, cancelled startup and a second run. |
| Done | Editing and history replay repeatedly copied the same document line table. | The session publishes immutable line tables and transfers mutable marks on replay. Typing extends the entry admitted for that run. Replay uses the same inverse for the next stack and the published change. A shared-session branch test covers multiline text and element identities after undo, a new edit and redo. |
| Done | The editor cloned styled rows to cache a second table of wrap boundaries and recalculated pointer affinity. | Measurement, cursor motion, painting and pointer input use the same text layout. Selection reads its logical row intervals. External tests exercise both sides of a soft wrap and the empty final line. |
| Done | Each terminal parameter group allocated separate numeric storage and readers reinterpreted missing fields. | ANSI owns one field sequence and the group ends. Keyboard, mouse and rendition consumers use its defaults. Mixed valid and malformed subfields have external contract coverage. |
| Done | Semantic observation maintained a path at every visited child, including complete traversals. | A cursor owns its revision and subtree with the path to the first omitted node. Only pagination records the ancestor steps. Tests resume and replay across transparent groups with different budgets. |
| Done | Edits before the first frame shaped the complete document at a provisional width of zero to reveal a logical row. | The view already has the logical caret and line count. The first frame resolves the pending reveal at its actual wrap width, including after measurement at another width. |
| Done | Transcript admission repeated the text row ownership rule, and reading a window allocated a temporary slice per block. | `text.Row.Clone` owns content and gap detachment. Snapshots and physical windows clone rows directly into their destination. Tests mutate a returned window across slots without text and read the committed rows again. |
| Done | Stream acceptance unpacked the result into a separate revision indicator, body and error. | The document keeps the accepted `Prepared` value. Its source identity distinguishes the initial revision from a missing result. A contract test follows a partial preview through a source change and its replacement. |
| Done | Hit testing and caret placement repeated grapheme segmentation of the wrapped line, and selection walked unrelated rows. | The layout searches its existing ordered row intervals and resolves offsets within that row. The editor accepts the hit boundary and applies its own atomic-element policy. External comparisons cover 64,640 geometry queries and 7,680 shared editor transitions. |
| Done | Word selection built a span table for the whole line and then searched it backwards and forwards. | Selection follows the current script run during grapheme iteration and stops at its end. A contract test covers gaps in the original bytes. All 37,330 compared selections matched the baseline. |
| Done | Edit commits stored the latest revision beside the same revision in the published change. | The last committed change supplies the revision to the session, all attached views and clipboard admission. The shared-session replay test checks that every observer sees the same revision. |
| Done | Movement and deletion each walked graphemes, elements and line separators. Snapping then checked committed element boundaries again. | A session step resolves the next legal caret for both operations. Element admission and edit settlement guarantee disjoint whole-grapheme marks. Forward delete no longer copies an element body. The extended comparison covers 19,200 public transitions. |
| Done | Format validation copied even the transient key used for a registry lookup. | The registry and stream constructors own their retained names. A lookup borrows the normalized string for dispatch. The existing retention tests exercise both owners. |
| Done | Cursor assignment, edit completion and every subsequent view operation clamped the same coordinates. | The session admits a complete caret at input and edit boundaries. Movement consumes the admitted caret. Tests exercise out-of-range coordinates on zero, shared and edited documents. |
| Done | Panel and viewport implemented the same child relation and focus transfer. Querying an empty viewport before its first frame panicked. | Both use one internal single-child operation. The group owns the relation and an uninitialized slot reads as empty. Viewport keyboard binding attaches when the group is created. Tests cover pre-mount queries, reinstallation, replacement and reentrant focus. |
| Done | The editor and form skins both queried help bindings for height again before painting the same footer. | A help row draws its available bindings at the bottom of the view. Measurement still reserves space only for bound hints. A comparison of 2,304 editor and form frames matched the baseline. |
| Done | Controls repeated key-event admission, default-map selection and acquisition of a keyboard receipt. | Nine controls dispatch their bound actions through the binding. Containers still implement focus traversal, the editor handles unbound text, and settings qualify delayed edits by row revision. Existing tests cover focus loss, map replacement and delivery after reentry. |
| Done | Reading a diff or a paragraph copied every byte of text again. Diffs also kept the entire glyph set. | Admission detaches the source text. Readers own the mutable slices. A diff stores only its ellipsis and continuation glyph. Code reads through its paragraph. |
| Done | Lists, command registries, key maps and weak registrations each dealt with excess capacity after removal. | The retention package releases an empty slice or detaches a small remainder. Each caller clears the removed references it owns. |
| Done | A method inventory required passive rendering fixtures. Several unit tests asserted helper results or cache addresses. | The [testing guide](docs/guides/testing.md) selects tests by the consequence for a caller or a release. Live widget, dependency and release tests cover their respective guarantees. |
| Done | A transcript under `Retain` stored and subscribed to a publisher it never used, accepted `PublishPartial` and `KeepCompleted` that had no effect, and silently dropped a typed-nil publisher. | Validation refuses every publication setting without `PublishCompleted`, and the policy holds a publisher exactly when it publishes. The agent example configures publication only with a publisher. A regression test refuses each setting through `Validate` and the constructor. |
| Done | A separate internal package kept a field's focus notification state for its only owner. | The field records the scene's last notification and its turn itself, and the package is deleted. The blur validation test covers arrival, loss, a repeated loss notification and a second visit. |
| Done | `content.DocumentChange.Publishable` called a partial result publishable and a failed one not, while the transcript publishes both only under `PublishPartial`. | The content package reports its own fact, `DocumentState.Settled`, and the transcript derives retention and publication from it. Content tests assert that partial and failed documents settle; Markdown tests compare states and compile against both the published and local UI module. |
| Done | Preparing a snapshot with a nil renderer settled as `ErrUnknownFormat`, and the example preparation queue kept a branch only to pass a nil renderer through. | The snapshot calls the renderer it is given; only a registry without a binding reports an unknown format. The queue always wraps its renderer, and its failure test still proves one completion owner for returned errors, panics, `Goexit` and cancellation. |
| Done | `DESIGN.md`, the core architecture page and this record each maintained a table of owners, and the copies had drifted. | `DESIGN.md` holds the complete ownership map. The other pages link to it, and the link test checks the anchor. |
| Done | Framework documentation and a PTY test described owners and failures with application vocabulary. | They use the framework's own terms. Examples keep their application vocabulary. |
| Done | Audit reports about earlier revisions, including the text of a patch applied long ago, were published beside the current guides, and two READMEs warned that their API statements were stale. | Git history owns that evidence. The changelog links to the reports by commit and the tree documents current contracts only. The link check covers the changed references. |
| Done | A quarter of the spelling dictionary named words that no checked file contained, and cspell never reports such entries. | The spell script fails on a dictionary word that no file selected by `cspell.json` uses. The 27 stale words are gone. |
| Done | `base.Retention` restated whether a transcript had a publisher. | A configured publisher selects publication. `PublishPartial` and `KeepCompleted` still require one and a typed-nil publisher is refused. The examples dropped the setting and now require that UI revision. |
| Done | Markdown snapshots and the example preparation queue agreed on width preparation only through a private interface, so a renamed method would have moved first-time layout back onto the UI owner without a compile error. | `content.WidthPreparer` names the contract, and `content.PrepareWidth` and `content.PreparedLayout` apply it with the default that any other body is its own projection. Markdown asserts conformance. A contract test covers preparation, a second width, cancellation and plain bodies. |
| Done | A consumer could require an unreleased lower-module API only after that commit was pushed, so every cross-module change was blocked on an intermediate push. | `scripts/local-revisions.sh` resolves this repository from the local object store. The hash it computed for an already pushed commit matched the public proxy's. Markdown and the examples were bumped to UI commits not yet pushed and passed their published-dependency tests. |
| Await renderer stack selection | Windows process launchers in the run example and Mermaid repeat job termination and pipe settlement. | Reassess the shared requirement once the replacement renderer is chosen. A shared implementation needs native Windows coverage of child and pipe teardown. |
| Decided | The SSH host and the local terminal each run an input loop and wire clipboard sequences to their writer. | Decoding, escape deadlines and clipboard replies already have one owner in `input.Stream` and `clipboard.Channel`. The loops differ in transport lifetime: the terminal adds handover, probe continuation and console records. A shared pump would need a hook for each, making its interface wider than either loop. |
| Retain in examples | The agent and streaming apps share the `examples/internal/docprep` queue. The reader prepares its input synchronously. | The queue coordinates one worker, per-document coalescing and transcript frame readiness. Revisit extraction when an application needs those guarantees. `content.WidthPreparer` already owns the reusable width contract. |
| Done | Core widgets, Markdown and LaTeX each maintained the checks for measurement, drawing and stable semantic state. | All three use `ui/uitest/drawtest`. Its external-package test exercises a generic receiver through the public coverage check. |
| Requires product decision | A renderer may describe a representable extent larger than applications can afford to project eagerly. | A new allocation limit changes which documents a caller can prepare. Revisit with a concrete workload and a defined refusal contract. |
| Defer until a storage workload exists | Persistent archives and indexed large-history navigation. | Keep the current owners for source, live references and terminal history. The storage and migration criteria are in the [roadmap](ROADMAP.md). |

## Regression gates

Go builds and the architecture tests check dependency direction, layer membership, kit controller boundaries, render purity and non-copyable owners. Behavior tests check observable publication, cancellation, parsing and layout contracts. The migration ledger compares public package APIs against released modules. Standalone tests with `GOWORK=off` expose undeclared or stale module dependencies. See [contributing](CONTRIBUTING.md) for the complete local verification commands.

The second pass checked all seven modules with the race detector and against their declared published dependencies. Tests, tidy and workspace sync also passed with local replacements in a disposable checkout. The six CI cross targets built and passed vet. The export comparison against `c97fbdc` found no API changes in the six public modules. The terminal emulator passed all 24 reflow cases. An import graph derived from the six target source sets contained 71 repository packages and 333 direct internal imports, with no cycles.

The third pass passed vet, race, lint and dependency advisory checks for all seven modules. The published dependency and disposable local graphs passed, including tidy and workspace sync. All six CI targets built and passed vet. All six public module APIs matched `c79e795`. The terminal emulator passed all 24 reflow cases. Input partitioning, shared editor state and Markdown partitioning each passed a local fuzz run. A temporary differential test agreed with the old transcript behavior across 180 mixed-text cases. The dependency graph again derived 71 packages and 333 direct internal imports and passed cycle checks for each target and the union.

The fourth pass passed vet, race, lint, dependency and reachability checks for all seven modules on macOS. The standalone published dependency and disposable local module checks passed, including tidy and workspace sync. Dependency advisory scans found no reachable vulnerabilities. All six CI targets passed cross build and vet. All six public module APIs matched `eaee18f`. The dependency graph contains 71 packages and 333 direct internal imports across those targets, and each target and their union are acyclic. The terminal emulator passed all 24 cases, and its 13,846,399-byte fixture matched the baseline byte for byte. Grid atom integrity, appearance partitioning and shared editor state passed local fuzz runs. Markdown lint, spellcheck and the documentation build passed.

The canvas fixture recorded the same allocation count for screen output and approximately the same count for inline output. Keeping the reservation owner directly in an output candidate added about 16 bytes per frame in the 80-column, 25-row fixture.

The fifth pass reviewed 384 production Go files with the Go parser and followed matched code bodies through their callers. The seven modules passed macOS vet, race, lint and independent published dependency tests. Disposable local dependencies also passed tests, tidy and workspace sync. Reachability and the published API ledger passed, and the six public module APIs matched `584c3fe`. The six CI targets passed cross build and vet. The derived graph has 71 packages and 333 internal direct imports, with acyclic target graphs and union. All 24 terminal emulator cases passed, and the 13,846,399-byte fixture matched the baseline byte for byte. Parser partitioning and shared editor state passed local fuzz runs. Dependency advisory scans reported zero reachable vulnerabilities. The documentation passed link, translation, spelling and build checks.

The sixth pass passed macOS vet and race tests in all seven modules. The standalone published and disposable local dependency graphs passed tests. Tidy and workspace sync reported no drift. All six cross targets passed build and vet. The published API ledger passed, and all six public module APIs matched `b2302b1`. Lint passed on Linux, macOS and Windows. Callable reachability passed.

The terminal emulator passed all 24 cases, and its 13,846,399-byte fixture matched the baseline byte for byte. A differential run matched 2,100 virtual window resolutions, including measured indices and committed ranges. The six target import graphs and their union are acyclic, with 71 packages and 333 direct internal imports in the union. Grid atom integrity, appearance partitioning and LaTeX glyph parsing passed local fuzz runs. Dependency advisory scans found zero reachable vulnerabilities. The documentation passed link, translation, spelling and build checks.

### Seventh pass

The repeated-code scan covered 384 production Go files outside fixtures. The common grid rectangle operation now belongs to the view. The similar composer settings and quit bindings in examples belong to the individual applications. The six target import graphs and their union remain acyclic. The union contains 71 packages and 333 direct internal imports and matches the previous graph byte for byte.

Public-entry comparisons against `35fca35` matched 900 command queries across registration, replacement, use and removal. Another 1,728 paragraph configurations matched in height, copied rows, painted text, links and hit tests across 39,730 cells. The terminal emulator passed all 24 cases and its 13,846,399-byte fixture matched the baseline. The two publication lifetime tests failed on the baseline and passed 30 consecutive race-enabled runs after the fix.

| Local workload | Baseline allocations per operation | Seventh-pass allocations per operation |
| --- | ---: | ---: |
| Query all 512 commands without aliases, with 16 recent entries | 1,027 | 2 |
| Query with no matching command | 2, using 81,920 bytes | 0 |
| Reflow 500 lines of preview text to a three-row cap at alternating widths of 40 and 41 | 2,526, using 2,883,986 bytes | 31, using 26,788 bytes |
| Draw 40 visible wrapped rows preceding the hyperlink | 40 | 0 |
| Commit a frame with a full eight-frame input history | 13 | 12 |
| Abort a frame with the same history | 9 | 7 |

These figures are medians of three runs on Apple M4 with Go 1.27.3. `BenchmarkCommandFind`, `BenchmarkCappedParagraphReflow` and `BenchmarkParagraphWrappedLinksDraw` reproduce the query and paragraph workloads. The row cap stops subsequent logical lines from being wrapped. Each logical line reached by layout still uses the complete `text.Line.Wrap` operation.

In a separate comparison with four samples of 500,000 iterations and alternating binaries, median frame times were about 0.51 microseconds for commit and 0.36 microseconds for abort on both revisions.

All seven modules passed macOS vet and race tests, standalone tests against published dependencies, and tests and tidy against disposable local replacements. Workspace sync produced no changes. All six cross targets passed vet and build. Lint and callable reachability passed for Linux, macOS and Windows. The release ledger passed and all six public module APIs matched `35fca35`. All 32 fuzz targets passed 30-second runs each. The pinned Mermaid CLI passed its browser integration tests. Dependency scanning found zero reachable advisories. It reported GO-2026-6859 at module level for the local Go 1.27.3 standard library. The documentation passed its dependency audit, spelling, Markdown, diagram and site build checks.

### Eighth pass

The pass began at `5c92d06`. The final Go syntax scan covered 384 production files and 3,608 function bodies. Seven repeated three-statement windows remained at the scan's minimum of 95 normalized characters. Composer defaults and quit bindings express each example's application policy. The agent example handles session shortcuts behind a modal and prompt completion during preview. Windows process settlement remains in the task pool pending a coordinated release and native verification.

The import graph across six targets still contains 71 packages and 333 distinct internal edges. Each target and the union are acyclic. Baseline comparisons matched 2,000 key map transitions and 3,000 transitions across sorting, filtering, tree expansion and source replacement. Observations included binding order, continuations, visible rows, selected identities and caller reuse of input buffers. A rendering comparison matched all cells, styles, links and heights in 1,440 paints at varying positions and sizes. The new regression for a gutter wider than the view reproduced an offset of three on a one-column paint before the fix.

| Workload on Apple M4 with Go 1.27.3 | Baseline allocations per operation | Eighth-pass allocations per operation |
| --- | ---: | ---: |
| Construct default editor bindings | 883 | 265 |
| Open and close a 32-child branch among 128 roots | 10 | 9 |
| Measure 64 clipped source lines at alternating widths of 60 and 61 | 583 | 0 |
| Reapply the current button label | 1 | 0 |
| Paint four rows under twelve column headings | 90 | 77 |

Each figure is the median of three runs. The tree retained its public snapshot and selection semantics while allocation volume fell from 19,332 to 16,644 bytes per toggle pair. The clipped-height result measures the height query alone. Drawing and projecting text still pay the cost of producing its visible contents.

The seven modules passed macOS vet and race tests, standalone tests with their published dependencies, and tests and tidy with disposable local replacements. Workspace sync produced no drift. All six cross targets passed build and vet. The six public Go APIs matched the baseline and the release ledger passed. Each of the 32 native fuzz targets passed a 30-second run. The emulator passed 24 cases and its 13,846,399-byte fixture matched the baseline byte for byte. The official Mermaid CLI rendered with a local Chrome browser.

The vulnerability scan reported zero reachable findings. It reported the standard library advisory `GO-2026-6859` at the module level for the Go 1.27.3 test toolchain. Its reported fix is Go 1.27.4.

All seven modules passed lint and callable reachability on Linux, macOS and Windows source sets. Go 1.27.0 passed native tests and compiled the Windows and macOS tests with the workspace disabled. The public panic documentation check caught a missing failure description on `Table.Layout`. Its restored contract passed the full architecture suite. The documentation gate passed its dependency audit, spelling, Markdown, diagram and site build checks.

### Ninth pass

The baseline is `8764755`. The working map and task pool above cover the library, its optional modules and the example applications. This pass followed editor transactions into history, row projection and scroll requests. It also followed terminal parameters into input and rendering, semantic observation into pagination, and transcript projections into caller-owned row windows.

Extending the editor's row cache would still require copying wrap boundaries on each layout change. The editor now reads row intervals from the text layout. A transcript uses the same row copy operation at admission and export. The two added public operations are `text.Layout.RowRange` and `text.Row.Clone`. All consuming changes are in the UI module.

| Workload on Apple M4 with Go 1.27.3 | Baseline allocations per operation | Ninth-pass allocations per operation |
| --- | ---: | ---: |
| Undo and redo in 1,025 logical lines before the first frame | 12,344 | 12 |
| Undo and redo in the same editor after an 80-column frame | 12,348 | 8,242 |
| Parse and validate a mouse report | 8 | 2 |
| Parse and validate a keyboard report with colon-separated fields | 8 | 2 |
| Parse and validate a sequence of color attributes | 12 | 2 |
| Read 32 transcript rows from 32 separate blocks | 97 | 65 |

Each figure is the median of three or four runs. The pre-frame result measures edit and reveal requests before a wrap width exists. A presented editor prepares a new layout at its known width when its document changes. An incremental layout cache would add state for edits, widths and multiple views. An application latency profile and a memory budget would justify reopening that choice.

Independent runs against the baseline matched 7,680 shared-editor transitions, 2,268 pointer scenarios across clicks and resizes, 20,000 terminal reports, 6,868 scene observations with varied page budgets and 1,280 transcript windows across different widths and block types. The editor comparison covered both views' cursors and selections, text, element identities, undo branches, revisions and change maps. The terminal comparison included decoded events and rendition. The observation comparison included semantic parents, pagination and errors.

The Go syntax scan found 3,596 function bodies in 384 production files. Its seven repeated three-statement windows are the previously classified example setup, input handling and Windows process operations. The import graphs and their union match the existing graph of 71 packages and 333 internal edges. Each target and the union are acyclic. The six public module comparisons found the two compatible additions above.

The terminal emulator passed all 24 cases. The 13,846,399-byte frame fixture matched the baseline byte for byte. The installed official Mermaid CLI 11.17.1 passed its native rendering, cancellation and process tests with Chrome on macOS.

The dependency scan found zero reachable vulnerable symbols. It reported the Go 1.27.3 standard library advisory `GO-2026-6859` at module level and the unused OpenPGP package advisory `GO-2026-5932` through the SSH module's crypto dependency.

All seven modules on macOS passed builds, vet and race tests on Go 1.27.3. The six cross targets passed vet and builds. The Go 1.27.0 floor passed native tests with the workspace disabled and compiled the Windows and macOS tests. Windows runtime process behavior still needs a native Windows run.

All seven modules passed tests against published dependencies and against disposable local replacements. The local replacements passed tidy and workspace sync produced an identical tree. All 32 native fuzz targets passed with 30 seconds per target on the final source snapshot.

All seven modules passed lint and callable reachability on the Linux, macOS and Windows source sets. The pinned tool checks, formatting, shell formatting, workspace consistency and published API migration ledger passed. Documentation passed its dependency audit, spelling, lint for 58 Markdown files, diagram consistency and the bilingual site build. The task pool records the conditions for the remaining work.

### Tenth pass

The baseline is `7e0b04d`. The last implementation commit is `c95b06f`. A zero-value viewport panicked on its first content query. The pre-mount regression failed on the baseline and passed through the public viewport API after the repair. Existing panel and viewport tests also cover same-child replacement, focus transfer, callback reentry and refused relations.

| Workload | Baseline | Tenth pass |
| --- | ---: | ---: |
| Hit near the end of an 8 KiB mixed-script line wrapped at 32 columns | 270.3 µs | 1.86 µs |
| Place the caret at that hit | 1.34 ms | 2.55 µs |
| Select the word near the start of that line | About 420 KiB and 15 allocations | 0 bytes and 0 allocations |
| Dispatch a renderer for a lowercase format already in the registry | 1 allocation | 0 allocations |

Each revision ran the same benchmarks three times in alternating order on an Apple M4 with Go 1.27.3, with 250 ms per sample. The table reports medians. Other jobs shared the machine and absolute times varied. Layout preparation is outside the timed lookup. Run the retained workloads from the repository root with `go -C ui test -run '^$' -bench 'BenchmarkWrappedLineQueries|BenchmarkFormatDispatch' ./core/text ./core/content`. The row table already orders intervals by line and byte. Searching it avoids a second index and lets hits, carets and selections reuse the same wrapping decisions.

The baseline and final snapshots agreed on 64,640 geometry queries, 37,330 word selections and 19,200 shared editor transitions. The editor comparison includes graphemes, atomic elements, selection, history replay, masking and cross-line motion. All 2,304 compared form and editor frames agreed on cell content, width, style and links across sizes and hint sets.

The source scan covered 385 production Go files and 3,593 function bodies. After normalizing local variable names, the scan found 21 repeated three-statement windows on the baseline and 15 on the final snapshot. Overlapping windows count separately. The seven exact windows cover example setup, event handling and Windows child-process operations. The remaining normalized matches in production use shared owners for edit transactions, choice initialization, request feedback and grid paint units. Request invocation and invalidation still belong to the individual control.

Across the six target environments, the union has 72 packages and 336 internal import edges. Every target and the union are acyclic. The four added edges connect the two single-child containers with their private helper and its scene and layout dependencies. Stream acceptance removed one dependency on optional-value storage. The public module comparison and release ledger verify the external API.

All seven modules passed native macOS builds, vet and race tests on Go 1.27.3. Vet and builds also passed for six cross targets. All 32 native fuzz targets passed 30 seconds each. The terminal reflow suite passed its 24 cases, and the official Mermaid CLI passed its native browser integration tests. The Go vulnerability scan found no reachable advisories in the seven modules.

With the workspace disabled, all seven modules passed their tests against their published dependencies and against local replacements in an isolated copy. Module tidy and workspace sync agreed with the checked-in manifests. The six public modules had no API differences from the ninth-pass baseline.

Go 1.27.0 passed native tests and compiled the test suites for Windows and macOS. The Linux, macOS and Windows source sets passed lint and callable reachability. The tool versions, source formatting, shell formatting, workspace consistency and public API migration ledger passed their checks. Documentation passed its dependency audit, spelling, lint across 58 Markdown files, architecture diagram check and bilingual site build.

The Windows launcher still needs a coordinated release and native process verification. A refusal limit for large render extents still needs a product policy. Persistent archive work still needs a storage workload. These three items retain their triggers in the task pool.

### Eleventh pass

The baseline is `0f3e870`. The last implementation commit is `d24f8a3`. The English and Chinese testing guides adapt the test selection rules from the local Flame revision `45baad9cb` to Oolong's public Go APIs, PTYs and output contracts.

The two widget repaint suites went from 53 cases to 29. Passive drawing fixtures duplicated output tests for those widgets. The editor case now exercises undo, repaint, redo and yank. Across all packages, 18 top-level test functions were retired and three public behavior tests added. The repository-wide AST check for method aliases could flag a direct delegation and accept the same delegation written with a local variable. API design review owns that judgment. The package graph, kit controller boundary, render effects and public API ledger still have dedicated checks.

Three temporary changes exercised the retained tests independently. Clearing redo during paint broke the editor sequence. Publishing the first hunk before rejecting the second changed the visible diff. Rebuilding an already measured diff allocated on every read. Each change failed the test for its public consequence.

| Public operation | Allocations before | Allocations after |
| --- | ---: | ---: |
| Read four diff hunks of 64 lines each | 261 | 5 |
| Create a diff with the Unicode glyph set and no hunks | 4 | 1 |
| Read 128 styled lines of two spans each from a paragraph or a code block | 513 | 129 |

The same callers ran against both implementations on Go 1.27.3. Diff height and visible text matched for six widths and three glyph sets. The paragraph and code block also matched after edits to input and returned slices, including their text, links and measured heights. The compaction threshold agreed for all nonempty slice sizes through capacity 1,024 and for sampled integer limits.

All seven modules passed native macOS build, vet and race tests. The six cross targets passed vet and build. The six public modules matched the baseline export data. Standalone tests passed with published dependencies and with local module replacements. The Go 1.27.0 floor passed native tests and compiled the Linux and Windows test suites. Lint and callable reachability passed on the three desktop source sets.

The terminal reflow suite passed all 24 cases, and the official Mermaid CLI passed rendering, cancellation and browser loss with a local Chrome process. Shared editor state and text span boundaries each passed 30 seconds of fuzzing. Module tidy, workspace sync, the release API ledger and the bilingual documentation checks passed.

### Twelfth pass

The baseline is `11e670b`. The last implementation commit is `0a17a75`. This pass looked for a fact with a second representation that could disagree with its owner, and for checks that only protected against caller bugs.

Three second representations were removed. A transcript that keeps every item could still store and subscribe to a publisher; its configuration now refuses publication settings without `PublishCompleted`. The content package's `Publishable` predicate disagreed with the transcript's publication rule for partial and failed results; the content package now reports only whether a document has settled. Three hand-maintained ownership tables had drifted apart; `DESIGN.md` now holds the only one.

A nil renderer travelled through the example preparation queue only so that the snapshot could call it an unknown format. Both the snapshot check and the queue branch are gone. The full gate caught the queue's dependency on the old behavior. The examples now pass against both the published and the local UI module, because their tests compare document states instead of calling the removed predicate.

Kept after review: each package's `noCopy` marker follows the vet idiom and carries no shared rule. A reflection test guards the theme role lists. `SpokenField.Reply` is the answer half of the field's `Ask` protocol rather than an application concept.

The cross-module items in the task pool remain blocked on publishing a UI revision that the examples and the SSH module can depend on.

All seven modules passed native macOS vet and race tests, and lint on macOS, Linux and Windows source sets. The six cross targets passed vet and build. Standalone tests passed against the published dependencies. Callable reachability, the release API ledger, workspace sync, formatting, spelling, Markdown lint and the documentation build passed. The dependency scan found no reachable vulnerabilities, but the installed scanner was v1.9.0 rather than the pinned v1.8.0, so the tool identity check failed on this machine. The Go 1.27.0 floor job and the terminal reflow suite were not run; this pass did not change grid output or language requirements.

### Thirteenth pass

The baseline is `d84aad8`. This pass looked for duplicated fragments with a type-2 clone scan over production and test code, for documentation that the tree no longer owned, and for the cross-module items earlier passes had left blocked on publishing.

The production clone scan found only small repeated shapes, such as view clipping preludes and the activation feedback protocol in three controls, and these stay as written. Two published pages of historical reports and their patch left the tree, and the spelling dictionary now has a check that keeps it to words in use.

A local resolution of this repository unblocked the cross-module work. The transcript retention enum is gone, and the width preparation contract between Markdown and preparation schedulers has an owner in `core/content`. The consumers require the new UI commits by the pseudo-versions those commits will have once pushed. These commits must be pushed together and without rewriting, because the consumers name them by hash. The SSH input loop stays separate; the decision is recorded in the task pool and the ownership decision. Windows launchers still need a Windows host, and the preparation queue and the purity harness need public API design.

A scan of documented identifiers resolved 168 qualified Go references in the current Markdown pages and all 326 doc links in Go comments. No page or comment named a removed API. The components guide in both languages named `Terminal` as a field of the screen and inline configurations, but it is promoted from the embedded `program.Config` and cannot be set in their literals. The guide now names the owning field. With one imprecise sentence among about five hundred references, the scan stays a one-off check rather than a gate.

All seven modules passed native macOS vet and race tests, and lint on macOS, Linux and Windows source sets. The six cross targets passed vet and build. Standalone tests passed through `scripts/local-revisions.sh`, with the consumers resolving UI commits that are not yet pushed. In a disposable copy with local replacements, every module passed `go mod tidy -diff` and its tests. The Go 1.27.0 floor passed native tests there and compiled the Windows and Linux test suites. Callable reachability, the release API ledger, workspace sync, formatting, spelling with the new dictionary check, Markdown lint and the documentation build passed. The dependency scan found no reachable vulnerabilities; the remaining advisories are in the local Go 1.27.3 toolchain and in an `x/crypto` release that has a fix only at an untagged revision. The installed scanner is v1.9.0 rather than the pinned v1.8.0, so the tool identity check failed on this machine. The terminal reflow suite was not run because this pass did not change grid output.

### Fourteenth pass

The original checkout was at `11e670b7`. The isolated branch `codex/architecture-entropy` in `../oolong-entropy` fast-forwarded to the existing thirteenth pass at `e30e1a95` before editing. The integrated code and dependency revisions are at `b7c57f30`.

| Change | Commits | Reproduce from the repository root |
| --- | --- | --- |
| Markdown publishes one immutable render result. Standalone and registered rendering retain readable outer blocks when a nested extension reports an error. Embedded formats use the content example's configured peer registry. | `72550d08`, `d302ae5b`, `794be8c2` | `go -C extensions/markdown test -race ./...` and `go -C examples test -race ./markdown ./mermaid ./content ./read` |
| A live confirmation passes every answer and expected revision to its control. An owner can withdraw a pending answer even when the published value already equals the request. | `0a38e455` | `go -C ui test -race ./base` and `go -C examples test -race ./state ./agent ./streaming` |
| Palette membership and overrides derive from `kit.ThemeRoles`. Adding a role previously required separate declarations on the palette and override plus their pairing in the copier. Declare it once on the schema and choose its colours in each palette. | `003b9d0b` | `go -C ui test -race ./kit` |
| The core widgets and both rendering extensions use one drawing contract and frame capture. The public package inventory groups pointer and value methods under the declared generic type. Standalone consumers require the checked UI revision. | `019929ce`, `a0cbb431`, `994c4c05`, `b7c57f30` | `go -C ui test -race ./uitest/drawtest ./base ./kit` and `scripts/local-revisions.sh go -C extensions/latex test -mod=readonly ./...` |

The Markdown executable rendered at 82 columns, kept its heading and list text after a resize to 44 columns and exited on `q`. In a second PTY, the state example turned notifications on by keyboard, reset them through the external button, repainted in the light palette and exited on Escape. A disposable consumer demonstrated that omitting a drawable case and changing state during paint each fail the shared check. Six public module API comparisons against the pass baseline located changes in Markdown and UI. The [migration ledger](CHANGELOG.md#breaking-api-migration) covers the render result, confirmation decisions and pointer comparisons for scopes and three skins.

Flame CLI pins the previous releases. To upgrade it, store a `*markdown.Snapshot` in `apps/cli/internal/delivery/terminal/message_block.go`, assign each render result and clear the pointer on close. In the adjacent `markdown_media.go` pass the snapshot together with its diagnostic. Its separate architecture checkout has the same calls. Push the exact Oolong commits `72550d08` and `994c4c05` with the consumers before resolving their pseudo-versions from a remote.

The final production scan covered 384 Go files. The remaining clone matches are example program setup and the independent light and dark palette values. Across six cross targets, the baseline and final graphs of packages containing production Go source each have 69 packages and 334 internal edges. Each graph and its union across targets is acyclic. The separate Windows launcher implementations still need a Windows host to exercise child and pipe teardown. The preparation queue, render extent policy and persistent archive retain their triggers in the task pool above.

All seven modules passed native macOS build, vet and race tests, standalone tests against their declared commits, and tests and tidy with local replacements. Workspace sync produced no changes. All six cross targets passed build and vet. Go 1.27.0 ran the native tests and compiled the Linux and Windows tests. The Linux, macOS and Windows source sets passed lint and callable reachability. The pinned tools, formatting and release API ledger passed. The dependency scan reported zero reachable vulnerabilities. It also reported module-level advisories in the toolchain and SSH dependencies.

All 32 native fuzz targets passed 30 seconds each. The terminal emulator passed all 24 cases. The official Mermaid CLI ran with Chrome, including cancellation and browser loss. The bilingual documentation passed its audit, spelling, Markdown, diagram and site build checks. The [CI workflow](.github/workflows/ci.yml) contains the full commands. For the standalone check of unpublished revisions, run `scripts/local-revisions.sh go -C "$member" test -mod=readonly -count=1 ./...` for each member from `scripts/modules.sh`.

### Fifteenth pass

The fourteenth pass was merged into `main` and pushed at `73de56f8` before this pass began. Work continued on `codex/architecture-entropy` in `../oolong-entropy`. The integrated implementation is `5b1bd358`.

| Change | Commits | Reproduce from the repository root |
| --- | --- | --- |
| Input validation returns the queue charge. Physical and synthetic admission read the same rule. A captured event carries its charge into the owner queue. Malformed keys and pastes are refused at the test host. | `85a3f26c` | `go -C ui test -race -count=1 ./core/input ./core/scene ./core/program ./uitest` |
| A worker receives the confirmed image resource directly. The terminal owns request correlation and late-reply deletion. The examples require the exact UI commit that supplies this contract. | `57c5194d`, `5066dca2` | `go -C ui test -race -count=1 ./core/term ./core/graphics ./core/program` and `scripts/local-revisions.sh go -C examples test -mod=readonly -count=1 ./image` |
| The PNG viewer installs a delivered image in `Apply`. A revoked image reaches `Discard`, which releases it on a caller-owned host and returns the release error through the session. This removes the viewer's worker wait group and its cross-goroutine result assignment. | `0ed852da` | `go -C examples test -race -count=1 ./image` |
| Screen scrolling and ordinary cell repainting compete on actual encoded bytes, including hyperlinks and rendition. The winning output buffer is reused. The parallel cost calculation and repeat encoding of the chosen scroll are gone. Each candidate takes the canvas's current color depth. | `5b1bd358` | `go -C ui test -race -count=1 ./core/grid` and `npm test --prefix ui/core/grid/testdata/inline-reflow` |

Changing an event's accepted payload or its queue charge previously meant updating the validation switch and the separate size switch. Change its case in `input.Validate` now. For images, use `resource, err := images.Transmit(ctx, png)` on a worker. For input, use `size, err := input.Validate(event)`. The six public-module comparisons found six incompatible declarations in UI and one added method, `scene.CapturedInput.ByteSize`. The [migration ledger](CHANGELOG.md#breaking-api-migration) lists both contract changes.

The state example ran in a PTY through keyboard confirmation, pointer reset, palette change and exit. The PNG executable uploaded once and cropped the same terminal-assigned image to either half before deleting it on exit. Terminal lifecycle tests exercised delayed acknowledgement during close and refusal of handover with an outstanding allocation. The file picker paged through results, narrowed 25 files to one and returned the selection.

Moving three linked rows up one row dropped from 190 to 88 bytes in a 12-column screen. The dense scroll and sparse scroll fixtures stayed at 138 and 89 bytes, and an idle frame wrote zero. A separate comparison tried all 4,096 pairs of six-row binary patterns at three color depths. All 12,288 choices matched the shortest eligible encoding, including ties. The emulator suite compares incremental output with full repaint for cells, links, colors, cursor and margins.

The final scan covered 384 production Go files. The remaining structural clone matches were example entry-point setup and palette values. The union of production imports across the six cross targets remained acyclic with 69 packages and 334 internal edges. The example preparation queue retains its admission and coalescing guarantees. Its callers decide how to handle refused scheduling. The low-level graphics operations share PNG encoding and preserve both protocol choices, a supplied image ID or a request for the emulator to allocate one.

Flame CLI and its architecture checkout still use the upload result channel in `apps/cli/internal/delivery/terminal/inline_image.go`. On upgrade, assign the returned resource directly to the block's handle and propagate the call's error. The Markdown migration in the fourteenth pass also applies. The examples' UI dependency names `57c5194d` by hash, so it must be published with the consumer pin intact.

Mermaid-specific work was paused for the stack change. Its existing example can return success when a revoked upload's first release is refused and the shutdown retry succeeds. Revisit that reporting contract when choosing the replacement.

On the integrated code, all seven modules passed macOS builds, vet and race tests. Each module also passed tests against its declared revisions through `scripts/local-revisions.sh` and against local replacements with the workspace disabled. Tidy and workspace sync produced no changes in the disposable checkout. Go 1.27.0 ran the native suites and compiled the Linux and Windows tests. All six cross targets passed builds and vet. Linux, macOS and Windows source sets passed lint and callable reachability. Tool pins, formatting and the release API ledger passed.

All 32 fuzz targets passed 30 seconds each. All 24 terminal emulator cases passed. The dependency scan found zero reachable vulnerabilities and reported advisories at module level. The bilingual site passed its dependency audit, spelling, Markdown lint, diagram check and build. The [CI workflow](.github/workflows/ci.yml) and [contributing guide](CONTRIBUTING.md) contain the full commands.
