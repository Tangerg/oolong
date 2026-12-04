# Architecture work

[Design and ownership](DESIGN.md#ownership-map), the [runtime diagram](docs/diagrams/oolong.architecture.json) and the [verification guide](docs/guides/testing.md) describe the current system. Run `scripts/modules.sh` for the workspace inventory. The import edges for any member are available with `go list -deps ./...` from that module.

## Open decisions

| Status | Finding | Owner and revisit condition |
| --- | --- | --- |
| Decided | The SSH host and the local terminal each run an input loop and wire clipboard sequences to their writer. | Decoding, escape deadlines and clipboard replies already have one owner in `input.Stream` and `clipboard.Channel`. The loops differ in transport lifetime: the terminal adds handover, probe continuation and console records. A shared pump would need a hook for each, making its interface wider than either loop. |
| Retain in examples | The agent and streaming apps share the `examples/internal/docprep` queue. The reader prepares its input synchronously. | The queue coordinates one worker, per-document coalescing and transcript frame readiness. Revisit extraction when an application needs those guarantees. `grid.WidthPreparer` already owns the reusable width contract. |
| Requires product decision | A renderer may describe a representable extent larger than applications can afford to project eagerly. | A new allocation limit changes which documents a caller can prepare. Revisit with a concrete workload and a defined refusal contract. |
| Defer until a storage workload exists | Persistent archives and indexed large-history navigation. | Keep the current owners for source, live references and terminal history. The storage and migration criteria are in the [roadmap](ROADMAP.md). |

## Completed investigations

[Passes 1–25, including fault reproductions, measurements, commands and platform limitations](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/ARCHITECTURE_WORK.md) are preserved at the end of pass 25. An offline clone can read the same record with `git show 9f18c09e:ARCHITECTURE_WORK.md`.

## Current pass

The coordinated release index preserves each historical version heading. Its links resolve to the original notes at the archived revision. Module release ledgers remain available to the release tooling.

Scoped widget tests register frame cleanup at construction. Grid, text, base and kit tests share the same dotted representation of unwritten cells. Plain transcript rows use the grid’s text projection, including wide glyphs.

UI tests share the fatal check for an unexpected setup error. Go type checking verified the static error type at every migrated call across macOS, Linux and Windows. An injected failure stopped the test at the original caller.

Interactive tests now start programs with `uitest.Start(t, cfg.Run)`. A failed builder used to leave the agent fixture waiting forever. Startup observers now select on the same program exit that cleanup joins. The streaming and document queue tests use the shared host, whose owner closes the writer after program shutdown. The Markdown and LaTeX builders hand their only scene element straight to the runtime.

The module inventory runs CI commands once per member. It preserves input and argument boundaries and stops before dispatch if discovery fails. The independent check compares the actual inventory with Go’s main module directories and build-selected import paths.

A quoted literal used to trip the shell gate while a second failing substitution on the same line passed it. The gate now reads the shell syntax tree. Repository entry scripts check directory discovery before changing the working directory.

The rendering gate used to type-check valid 32-bit source using 64-bit word sizes. It now reads the target’s typed syntax from Go’s package loader, including build-selected files and dependency diagnostics.

The input decoder produced identical events for 524,288 numbered key reports after the wire tables were consolidated. The Markdown and LaTeX examples shared the same encoded frames and decoded rows as their original screens at five sizes. An injected Markdown error retained its footer. Removing the form exit binding in a test overlay failed both real forms on the primary and alternate keyboard layouts.
