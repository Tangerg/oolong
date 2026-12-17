# Changelog

## [Unreleased]

The standalone examples and extensions now require UI v0.38.0.

## [ui/v0.38.2] — 2026-12-17

Screen updates keep text, selections and cursors aligned when a terminal uses an older Unicode width table. Editing an emoji clears its full cell range without leaving fragments behind or moving the following text. Terminals that split a compound emoji may display only the part that fits.

## [ui/v0.38.1] — 2026-12-15

Terminal image release now retires the handle when the ordinary frame queue is full. The terminal keeps the physical image ID reserved until the ordered writer accepts its deletion. A handover or shutdown waits for pending cleanup. Other admission failures still leave the caller responsible for a live handle.
