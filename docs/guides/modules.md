---
title: Choose modules and dependencies
description: Keep the UI layers together and optional dependency boundaries separate.
contentType: Reference
---

# Choose modules and dependencies

Language: English | [简体中文](../zh/guides/modules.md)

## Public distribution

`github.com/Tangerg/oolong/ui` contains `core`, `base`, `kit`, `automation` and `uitest`. Package boundaries express architecture without forcing every behavior and appearance change through multiple synchronized module versions. Go compiles imported packages; a UI module dependency does not require an application to import every widget.

Optional modules live at `github.com/Tangerg/oolong/extensions/<name>`. Parser, renderer and transport dependencies justify those module boundaries. Source imports and physical directories use the same hierarchy.

## Derive the workspace inventory

Run `scripts/modules.sh` for all workspace modules and `scripts/modules.sh --public` for publishable modules. The tools derive membership from the repository and Go package facts. This page intentionally does not maintain another dependency count or version catalog.

The `use` directives in `go.work` define workspace membership. `scripts/sync-workspace.sh` derives versioned replacements from member requirements. Pass `--check` to verify those replacements. CI tests both the current workspace integration and each module with `GOWORK=off`, no local replacements and its declared published dependencies. The release gate repeats the independent check for the selected module.

## Independent versions

Each public module owns its version, for example `ui/v0.1.0` or `extensions/markdown/v0.2.0`. Modules from one commit can [share release checks](releasing.md). A module that requires a new dependency tag must wait until that tag is available and its own `go.mod` records the version.

When development needs an API newer than the latest tag, push the lower module's implementation first and use `GOWORK=off go get <module>@<commit>` in each consumer that needs it. Go chooses the canonical pseudo-version and records its checksums. Then run `go mod tidy` with the workspace off and regenerate workspace replacements. A local replacement cannot substitute for a resolvable dependency requirement.
