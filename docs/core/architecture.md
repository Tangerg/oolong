---
title: Architecture and ownership
description: Locate each advancing fact in one owner and keep every projection read-only.
contentType: Conceptual
---

# Architecture and ownership

Language: English | [简体中文](../zh/core/architecture.md)

## Physical layers are logical layers

The public module lives in `ui/`. The intended composition is `core → base → kit`, analogous to platform primitives, Base UI behavior, and a polished component system. Dependencies point downward: `kit` may compose `base`; `base` may use `core`; core packages do not import widgets. Optional renderers and hosts live in `extensions/` and consume lower contracts.

| Directory | Responsibility |
| --- | --- |
| `ui/core/scene` | Attachment, focus, event routing, frame projections, semantic observation and typed actions |
| `ui/core/text` | Safe text, display widths, logical positions and layout projections |
| `ui/core/persistent` | Immutable sequences whose revisions share the values they keep |
| `ui/core/program` | The UI sequence, scoped resources, transport composition and session lifetime |
| `ui/core/publication` | Immutable permanent-content admission, bounded pending work and receipts |
| `ui/core/preparation` | Background rendering of streamed documents and layout of retained content ahead of a frame |
| `ui/base` | Reusable interaction and content policies over scene primitives |
| `ui/kit` | Appearance and useful compositions over base behavior |
| `ui/automation` | Owner-scheduled observation, location, invocation and conditional waiting |
| `ui/uitest` | In-process host tests and real-terminal conformance helpers |
| `extensions/` | Optional parser, renderer and host dependency boundaries |

The package graph is checked from Go import facts. Mentioning an upper-layer consumer in a comment does not introduce a code dependency. Documentation navigation may explain how a lower primitive is composed.

## One fact has one advancing owner

The [ownership map](https://github.com/Tangerg/oolong/blob/main/DESIGN.md#ownership-map) is the one list of facts, the owner that advances each of them and the representations that only read or derive them.

An accessor that reads application state and also keeps an independently writable local value is not a controlled component contract. A control either owns its answer or shows a `base.Value` that belongs to someone else, and never keeps a second writable one. Skins receive their controller; they do not copy its value, selection, focus, or routing policy.

## Model, layout and write progress differ

An input or typed action advances the model. `Root.Prepare` stages geometry in immutable frame projections. The terminal encoder prepares bytes without advancing its diff baseline. Writer admission then commits the complete scene and output candidate. Physical completion advances the written watermark later.

Aborting a candidate preserves the previous complete geometry and terminal baseline, while leaving already accepted model changes intact. Pointer events use the geometry of the frame that was shown when they arrived, including the local projections saved in `scene.Snapshot`. While a frame is written, that may be the new one or the one before, and a pointer reaches only what both show at its place. A pointer that has not moved since the press stays with the frame of the press, so the click counts even if the control has moved away. `Snapshot.Candidate` lets a later painter of the same frame read what an earlier one staged, so a parent can lay something out once for all its children. It panics for a value staged in the frame of another root, which can still be aborted. A resize invalidates incompatible geometry; a detached target never identifies its replacement.

An element that shows one thing at a time, such as a dialog, supplies `ElementConfig.Content`. It returns a `scene.ContentVersion` with an ID, a revision or both, and any change of it ends every earlier hit and a drag in progress. An element with several parts, such as a list, leaves it out and asks `Event.Read` for the part under the pointer. A change of another part then takes no click away. Painting and pointer routing read this version directly. Observers get theirs from `ElementConfig.Semantics`, which returns the version of what it describes in `Semantic.Content`, next to the description and the value.

## Composition has one structural mechanism

`scene.Group` owns actual child attachment, including overlays and modal boundaries configured by `GroupConfig.Overlay` and `GroupConfig.Modal`. Base components choose behavior and assemble these primitives. Kit components fill appearance slots or compose more primitives around the same behavior parts. There is no independently mutable widget tree for focus and another one for automation.

`scene.Action[P, R]` owns availability, parameter validation and the invocation result. Keyboard, pointer and automation paths reuse that action or the same typed owner operation. Disabled, read-only, busy and modal constraints remain meaningful for semantic callers.

## Bounds describe concrete stages

Source bytes, prepared cells, key metadata, per-turn measurement work, accepted task resources, publication storage and encoded writer payloads are different budgets. Each is enforced by its owner. A bounded viewport alone does not imply bounded parsing, retained history or queued output.

Full Markdown preparation retains the entire bounded source because later references can change earlier meaning. `VirtualWindow` bounds materialization and its measured cache, and validates all keys once per source revision. Scroll and resize use row totals to skip offscreen intervals. No end-to-end performance claim is inferred from cell diffing alone.

The [architecture diagram](/diagrams/oolong-architecture.html) is generated from the checked-in diagram source and follows these same owners.

## Further contracts

Read [text positions](text.md), [resource and publication lifetimes](lifetimes.md), [base behavior](../base/index.md), [kit appearance](../kit/index.md), and the [ownership decision](../decisions/ownership.md). Public API comments and executable tests carry the operation-level preconditions and failures.
