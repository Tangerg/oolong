# Changelog

## [Unreleased]

The standalone examples and extensions now require UI v0.38.0.

## [ui/v0.38.3] — 2026-12-17

The editor keeps the caret on the intended row when a wide character wraps to the next line. Arrow keys, selection drags and returning from a dialog preserve the visual end of a short row. Snapshots, undo and redo now restore the same side of the wrap. Vertical movement also stays within the visible columns after narrowing the terminal.

## [ui/v0.38.2] — 2026-12-17

Screen updates keep text, selections and cursors aligned when a terminal uses an older Unicode width table. Editing an emoji clears its full cell range without leaving fragments behind or moving the following text. Terminals that split a compound emoji may display only the part that fits.
