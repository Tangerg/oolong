---
title: Build an agent interface
description: Let human input and automation share typed actions, availability and result lifetimes.
contentType: How-to
---

# Build an agent interface

Language: English | [简体中文](../zh/guides/agent.md)

## Start from the real application

Run `go run ./examples/agent` and read the [agent example](https://github.com/Tangerg/oolong/tree/main/examples/agent). Domain tasks, tool events and persistence remain application policy. StreamDocument owns content semantics, Transcript owns reading and retention, and the runtime owns work delivery and terminal output.

Use `/plan fast` or `/plan careful` to choose the planning depth for the next request. `/help` lists the registered session commands.

A command starts with `/` at the start of the prompt. A space before the slash makes the line ordinary text. Type `/hez`, move left once and press Enter when Help appears. This replaces the entire command with `/help`, including the extra `z`. Press Enter again to run it. Searching `/careful` also finds `/plan` through its description.

## Observe without mutating

Construct the driver with `driver, err := automation.NewDriver(runtime)` and handle the error before retaining it. A missing session, scene or dispatcher returns `automation.ErrInvalid` at construction. The driver schedules queries and actions onto the UI owner. Its semantic handle may be retained from Build; queries run after attachment. It cannot prepare frames, advance a transport watermark, or close the program’s root. `Observe` reads the existing semantic projection and does not start painting, populate hidden content or create background work.

An element contributes an observation node if it declares a `Semantics` callback, a key or actions, or if the `scene.Item` that places it has a `Describe` callback, which adds to what the element says about itself. A callback that supplies only a value or description still identifies a node, even when that field is temporarily empty. Omit all of them on a structural group to expose its children directly under the nearest observed ancestor. When a page reaches its node limit, the next node's callback runs on the next page.

A `scene.Query` bounds depth and node count. `TextLimit` bounds each display field, `ByteLimit` bounds all returned node and action strings together, and `DetailLimit` bounds actions plus live relations. Zero limits select package defaults and positive limits are capped by the corresponding package maximum. These are projection budgets; allocations inside application callbacks and transport serialization have their own owners.

Pass the opaque `Observation.Next` back as `Query.Cursor`. It identifies the same scene, model revision, resolved subtree and depth; mixing traversals returns `ErrObservationChanged`. Page budgets can change. Each node, including its action and relation lists, is admitted as a whole. If the first node cannot fit, `ErrObservationBudget` asks the caller to increase the relevant budget instead of presenting an incomplete node as complete evidence. Keys, target parts, content IDs, action IDs and type names are never truncated. Action label and availability-reason clipping is recorded in `ActionDescription.TruncatedText`.

For `scene.Match`, use `scene.RoleNone` to accept any role. An unknown role returns `scene.ErrInvalid` from `FindUnique`, even on an incomplete page.

A zero cursor starts a new traversal. Sensitive values are redacted. `Progress` separately reports model, prepared layout and written-frame progress. An observation is not proof that its model has already appeared on the terminal.

## Locate and invoke one current target

Use `driver.Locate(query, scene.Match{Key: "submit"}).Invoke(ctx, scene.ActionSubmit, nil)` when an action takes no parameters. A locator stores intent, resolves exactly one current match, and invokes it in the same owner turn. Missing, ambiguous, truncated, detached and modal-blocked targets are explicit outcomes.

Actions requiring parameters receive their concrete parameter type. Mouse, key and semantic invocations share action availability and owner behavior. Avoid editing semantic values or controller internals as a shortcut around a disabled action. Keep received task and submission identifiers when later completion matters.

## Wait for the fact you need

`Driver.Wait` subscribes while observing on the owner, then rechecks on change. Its predicate states a specific requirement: a value changed, a particular target disappeared, a task result was applied, or a written watermark reached the relevant sequence. It does not wait for every future task an application could create.

Cancellation requests, worker completion, UI delivery, publication acceptance and terminal writing remain separate facts. A cancelled view cannot revive a detached target, and a successful background operation can still have revoked UI delivery.

A page can omit nodes before it as well as after it. Follow `Observation.Next` for pagination. `FindUnique` returns `ErrIncompleteObservation` when a missing page, depth boundary or clipped candidate name prevents a proof. A displayed name prefix never authorizes an exact-name action; clipping an unrelated description does not invalidate a complete name. Node eligibility comes from the same scene rule used by input and invocation.

Action discovery does not run a parameter-dependent precondition with a made-up value. Invocation accepts an actual nil for a nullable Go parameter, just as the typed action does. Semantic relations expose live attachments in the observed scene; a related target can legitimately lie outside the queried subtree.
