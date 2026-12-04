# Changelog

## [ui/v0.31.1] — 2026-12-02

- The PTY session teardown test makes both processes ignore terminal hangup before announcing readiness, so it can verify group termination on macOS and Linux.

## [ui/v0.31.0] — 2026-12-02

- `base.Transcript.SetMaxItems` changes the live retention limit while keeping block identities, selections and subscriptions. A limit below the number of retained blocks is refused.
- `base.Transcript.SelectMatch` changes the current match without scrolling. Use `RevealMatch` to scroll to it, `MatchCount` to read the accepted result count and `TranscriptLayout.SameProjection` to identify reusable results.
- `core/program.Work.Discard` receives a worker result when cancellation revokes delivery before `Apply` begins. Release acquired resources there. Program shutdown joins the cleanup before closing the host and returns its errors.
