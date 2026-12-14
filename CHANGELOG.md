# Changelog

## [Unreleased]

Updated the Go dependencies of the extensions, examples and tooling along with the pinned checkers, documentation tools, CI actions and xterm emulator.

## [ui/v0.36.0] — 2026-12-14

Atomic editor elements carry caller values through snapshots and undo. Restoring a document starts a fresh history. Completion skips atomic text. Stream documents can finish with a corrected source.

Transcripts can retain a completed prefix locally, defer retirement of pending blocks, report completed pointer gestures and restore logical reading positions. Search follows an occurrence across reflow. Lists route actions within rows, pickers combine editing and filtering, and layered dialogs can pause and restore focus.

Image batches prepare and upload each distinct source once. Each occurrence receives an independent placement. Closing a batch revokes pending work and releases its resources.

### Breaking changes

#### ui

- Pass one `base.ElementSpec` to `base.(*Editor).InsertElement` and as the final argument of `base.(*Editor).ReplaceElement` in place of the kind and label arguments. Recover the caller value with `base.ElementID.Value`.
- Replace `base.(*Editor).RetainedElementIDs` and external payload maps with values on each element. Captures and undo records retain the values they need.
- Compare the specific policy fields you use in `base.TranscriptConfig`. Gesture and retirement callbacks make the configuration non-comparable.

## [extensions/markdown/v0.32.2] — 2026-12-14

The link check uses the cells a reader sees, including when standalone zero-width characters interrupt a label. A label naming a different address exposes the destination. This release uses UI v0.35.0, Goldmark v1.8.7 and `x/net` v0.65.0.
