# Changelog

## [Unreleased]

## [extensions/markdown/v0.32.1] — 2026-12-13

Markdown checks link labels using the same display text as the renderer. Updating `golang.org/x/net` to v0.64.0 fixes [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) in host name conversion. The Markdown API is unchanged. This release requires [UI v0.34.0](https://github.com/Tangerg/oolong/blob/ui/v0.34.0/CHANGELOG.md), which moves content identity to `scene.ElementConfig.Content`.

## [extensions/latex/v0.31.1] — 2026-12-13

LaTeX measures and draws tall delimiters from the same prepared rows and reuses the middle piece. The LaTeX API is unchanged. This release requires [UI v0.34.0](https://github.com/Tangerg/oolong/blob/ui/v0.34.0/CHANGELOG.md), which moves content identity to `scene.ElementConfig.Content`.
