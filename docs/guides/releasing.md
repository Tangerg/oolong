---
title: Release one module
description: Review a single immutable module tag against independently resolvable dependencies.
contentType: How-to
---

# Release one module

Language: English | [简体中文](../zh/guides/releasing.md)

## Prepare the release commit

Choose the public module from `scripts/modules.sh --public`. Commit the reviewed source, required dependency versions and release notes under `## [module/vX.Y.Z]` in `CHANGELOG.md`. Keep the two most recent module releases across the repository, newest first. Retain `## [Unreleased]` for modules without a pending release heading.

Use a clean `main` matching `origin/main`. Published tags are immutable. Semantic import suffixes and physical module paths must agree; the release tool derives the tag prefix from that relationship.

## Inspect the dry run

```sh
scripts/release.sh ui 0.1.0
scripts/release.sh extensions/markdown 0.2.0
```

Each command selects only its named module. The tool runs repository gates, verifies the selected module with `GOWORK=off`, and checks the proposed API version. Shared workspace success cannot conceal an undeclared dependency or a version that has never been published.

All checks run in a temporary checkout of the captured commit. Edits to your original working tree cannot change the candidate being checked or tagged. A check that modifies the candidate aborts the release. The temporary checkout is removed after success or failure.

## Publish the reviewed tag

```sh
scripts/release.sh ui 0.1.0 --execute
```

Execution creates and pushes the one reviewed tag, then verifies its remote commit. Failure does not authorize tag deletion, movement, force-push or another release path. Inspect the actual state before deciding what to do next. See [CONTRIBUTING.md](https://github.com/Tangerg/oolong/blob/main/CONTRIBUTING.md) for exact tool pins and quality gates.

To identify the public directory for an existing tag, run `scripts/module-tag.sh --resolve TAG`. The command validates the forward mapping, including major versions stored in a subdirectory. The published API is exported outside the development workspace, and the current API uses this checkout’s workspace.

After a tag is pushed, CI creates an empty consumer module outside the checkout and builds the exact published version against its resolved dependencies. Manual validation of a proposed version uses the checked-out source.
