---
title: Release modules
description: Check one commit and publish independent Go module versions.
contentType: How-to
---

# Release modules

Language: English | [简体中文](../zh/guides/releasing.md)

## Prepare the commit

Choose public directories with `scripts/modules.sh --public`. In `CHANGELOG.md`, give each selected module a heading such as `## [ui/v0.1.0]`. Put the newest batch first and retain the previous batch and `## [Unreleased]`. The first heading for each module supplies its version. An existing tag cannot be reused.

Commit the reviewed source, dependency versions and notes together. Every dependency must already be available with `GOWORK=off`. If an extension requires a new UI tag, release UI first, update the extension's requirement and checksums, then commit that change before releasing the extension.

## Publish from main

From a clean `main` matching `origin/main`, name all modules ready at that commit in one command. For a single module, give just its directory.

```sh
scripts/release.sh --execute ui extensions/markdown
```

One temporary checkout runs the [workspace checks](https://github.com/Tangerg/oolong/blob/main/CONTRIBUTING.md) once. Each module gets its own API migration check, independent dependency tests and version comparison. Changes to the caller's files cannot enter that checkout. A changed candidate or failed check stops the batch before any tag is created.

The script pushes and verifies each immutable tag in order. If a push or verification fails, inspect local and remote tags before proceeding. Earlier tags may already be published. Never delete, move or force a tag. The temporary checkout is removed on exit.

Omit `--execute` for a check without publishing. This is optional. Each invocation checks its own commit and shares no results with other invocations.

To find the public directory for a tag, run `scripts/module-tag.sh --resolve TAG`. It checks the module path and semantic import suffix even for major versions stored in separate directories. After each push, CI builds the published version from an empty consumer module outside the checkout.
