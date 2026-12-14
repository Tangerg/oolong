# Changelog

## [Unreleased]

## [ui/v0.37.0] — 2026-12-14

Editors can install structured baselines, remove a family of elements in one edit and split a draft into plain text and positioned values. Internal yanks retain values and create new identities. Resetting a document ends its undo, kill and delayed insertion lifetime.

Completion follows editing positions and checks the last written selection before accepting keyboard input. Exact aliases rank ahead of partial names. Key maps can reserve actions for a fresh press. Search and reading positions survive a caller-defined block mapping.

Updated the Go dependencies of the extensions, examples and tooling along with the pinned checkers, documentation tools, CI actions and xterm emulator.

### Breaking changes

#### ui

- Set `base.ElementSpec.SpaceAfter` explicitly for a removable trailing space. Element removal no longer consumes a space supplied by the user.
- Compare individual fields of the now non-comparable `base.DefaultCompletionRenderer`. The marker and indicator now participate in measurement.
- Use `base.(*Completion).Do` for headless activation. Mounted keyboard acceptance requires a visible selection in the written frame.
- Use `base.(*Editor).SetText` for undoable replacement. Reset and restore now discard the editor's internal kill ring as well as undo.

## [extensions/markdown/v0.33.0] — 2026-12-14

Use `Snapshot.Embedded` and `Snapshot.WithEmbedded` to replace embedded content in source order without parsing the document again. Nested list geometry and existing snapshots stay independent.
