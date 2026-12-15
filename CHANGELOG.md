# Changelog

## [Unreleased]

The standalone examples and extensions now require UI v0.38.0.

## [ui/v0.38.1] — 2026-12-15

Terminal image release now retires the handle when the ordinary frame queue is full. The terminal keeps the physical image ID reserved until the ordered writer accepts its deletion. A handover or shutdown waits for pending cleanup. Other admission failures still leave the caller responsible for a live handle.

## [ui/v0.38.0] — 2026-12-14

Use `base.EditSessionConfig.AcceptElements` to check proposed structured edits before publication. Command candidates can match secondary fields and preserve match positions across prefixes. Key hints can follow priority and pending sequences. Diff rows retain both source coordinates. Text previews wrap by cell width and image conversion accepts a pixel budget.

### Breaking changes

#### ui

- Use keyed literals for `base.EditSessionConfig` and compare individual settings. The optional admission function makes the configuration non-comparable.
- Replace `kit.PickerConfig.QueryChanged` with `kit.PickerConfig.Source`. Return a cancellation function for pending work, observe `Status` and call `Stop` on dismissal.
- Capture a `base.ReadingState` before replacing a transcript. Pass it to `base.(*TranscriptSearch).Restore` with the block mapping. The result reports whether the reading position was restored.
- Keyboard activation of a mounted list requires a visible selection in the last written frame. Use `PresentedCurrent` for additional shortcuts and explicit actions for programmatic selection.
- `core/scene.(*Root).Handle` consumes a reported repeat without a matching press in the current focus lifetime. `core/keymap.(*Map).SetResolver` schedules expiry for every pending prefix.
