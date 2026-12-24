---
title: Compose behavior and appearance
description: Use stable scene parts and choose a skin independently of interaction policy.
contentType: How-to
---

# Compose behavior and appearance

Language: English | [简体中文](../zh/guides/components.md)

## Start with a tested composition

Run `go run ./examples/picker` and read the [picker example](https://github.com/Tangerg/oolong/tree/main/examples/picker). Its application selects data and product behavior; base owns selection, navigation and actions; kit provides appearance; scene owns real structure.

Use a controller's typed operations for programmatic changes. For example, `base.NewButton(ButtonConfig)` exposes one activation action through its element, and forms expose their value and submission operations. Do not create a second semantic action in the skin merely to make it discoverable.

Put an application's own shortcuts around whatever they apply to with `base.NewShortcuts`. `Do` receives the action a key is bound to and reports whether it used the key; a key it declines goes on to whoever is next. The content is asked first, so a prompt keeps the keys it edits with. Set `First` for a key that must win over the content, such as an arrow that recalls an earlier prompt, and for one that must also work behind an open dialog, such as quit. The application and each control keep their own key map, so replacing one leaves the others alone, and all of them take sequences of several keys. A help row reads those same maps: `kit.Help{Keys: kit.KeySources{shortcuts.Bindings(), editor.Bindings()}}` names the keys of both as they are bound now. The [composer example](https://github.com/Tangerg/oolong/tree/main/examples/composer) has one `Shortcuts` around its prompt and another around the whole page.

Enable detected terminal hyperlinks with `paragraph.SetLinks(kit.LinkConfig{Enabled: true})`. Absolute POSIX paths, drive paths and UNC shares have file URIs even when the output originated on another OS. For example, `C:\work\a b.go:42` links to `file:///C:/work/a%20b.go`, and `LinkAt` retains line 42. Relative paths and device names are available through hit testing when detected.

## Keep receipts with the owner that issued them

A form calls `Submit(id)` with an opaque `base.SubmissionID`. Return `scene.Applied` for synchronous success or `scene.Started` after accepting asynchronous work. Deliver completion on the owner turn with `form.Settle(id, outcome)` after the callback returns. A different form, a superseded attempt, or an attempt still inside its callback cannot consume that receipt.

An editor element snapshot carries its captured text: call `element.Text()` even after editing. Use the opaque `base.ElementID` to key associated payloads, and pass it only to an editor sharing the issuing `EditSession`. Call `tabs.SetNoRule(true)` to remove the rule under the labels together with the row it occupies.

## Answer forms without a screen

Create one `kit.Prompter` for the lifetime of an input session. Reuse it for successive `*base.Form` values so bytes read ahead for a later answer stay with the same owner:

```go
prompter, err := kit.NewPrompter(kit.PrompterConfig{
    Input:  os.Stdin,
    Output: os.Stdout,
})
if err != nil {
    return err
}
for _, form := range forms {
    if _, err := prompter.Ask(form); err != nil {
        return err
    }
}
```

Here `forms` is the application's ordered `[]*base.Form`; a styled `kit.Form` supplies its existing owner through `Controller()`. The control in each field says how it is asked and what it accepts, and the form owns validation and submission. The prompter keeps no second answer model. See the [form example](https://github.com/Tangerg/oolong/tree/main/examples/form) for screen and textual flows sharing the same fields.

A form keeps the order of the fields it was given, and a check that fails on submission moves the focus to its field. Call `Form.Set` to replace the fields.

`PrompterConfig.MaxAnswerBytes` is an explicit transport budget in bytes. Zero imposes no size limit; a positive value excludes the LF or CRLF line ending. A final unterminated answer is accepted, with an optional trailing CR removed. An oversized line is discarded through its ending before `Ask` returns `kit.ErrAnswerTooLong`; the next call can read the following answer. Empty input before an answer returns `io.ErrUnexpectedEOF`, and a read failure cannot commit an unfinished answer. Failure to print a prompt leaves its answer unread.

Use `Ask` serially and keep the prompter's pointer: copying it or reading the borrowed input through another reader breaks ownership of buffered bytes. A callback attempting another `Ask` on the same prompter receives `kit.ErrPromptActive`. The caller owns closing both streams.

## Assemble real parts

A `scene.Group` receives keyed `scene.Item` children and a layout function. The function receives a `scene.Space`: the room there is, and where this frame shows the elements painted before the group. An overlay is a `scene.Group` with `GroupConfig.Overlay`; `GroupConfig.Modal` defines its modal boundary. These same parts determine paint, focus, routing, lifecycle and semantic observation. A key reaches every `Shortcut` from the root down, then every `Preview` from the root down to the focus, then `Handle` back up; a modal boundary stops `Preview` and `Handle`, never `Shortcut`. Focus starts at the first focusable element inside an element marked `ElementConfig.Autofocus`, or through `Element.SetAutofocus` on a control's element, so an editor below a transcript starts with the keys while the transcript stays focusable; with no such element it starts at the first focusable element in tree order.

Construct once and keep the component instance. Repeated calls to `Element()` are safe; reconstructing a controller every paint discards its identity and gestures. Change group membership on the owner before `Prepare`, then render the stable resulting tree.

Give each reorderable tab a unique `base.Tab.Key`. Calling `Tabs.Set` then preserves its trigger and keeps the selected pane attached when it moves. An unnamed tab takes its identity from its position. When the selection disappears, the previous index is clamped to the new range.

## Replace a skin

Keep the base controller and set its unmounted element's paint or measure slot; setting a slot on a mounted element panics. Draw the supplied `scene.Frame` using core text, grid and layout primitives. Read the controller for value and state. Use the provided candidate geometry for paint. In an event, ask the projection of the frame it belongs to with `scene.Event.Read`, for example for the row under the pointer.

For labels and decorative text, create `line := text.Of(value, style)` and use its `Width` and `Draw` methods together. The text projection owns control filtering, grapheme boundaries and tab stops. Tabs start at that line's own origin, so moving or clipping the view does not change its columns. `grid.View.Text` is the lower-level cell writer and does not expand tabs.

A `text.Projector` exposes the same `text.Line` projection that it draws through `Row.Content`. Use `line.Display().Clone()` when transferring a complete label: it filters controls, retains tabs and explicit grapheme boundaries, and gives the caller its own spans, which `Rows` promises. `Entry.Rows` retains this full projection across horizontal clipping so resizing does not change an existing selection's identity. `Line.String()` supplies bytes for copying or matching; reconstructing geometry from those bytes would discard explicit boundaries. Layout owns tab expansion and every byte-to-column conversion.

For a skin that belongs only to a particular composition, set `scene.Item.Paint` on the child relation. Removing the child reveals its own painter again. Use `Group.Replace` to install child relations and settle their controller together. Supply one `GroupItems` for the group itself or one for each affected direct child group. The callback runs only after all relations are installed. Call its notification before reentrant cleanup needs to observe the new model.

The [base reference](../base/index.md) and [kit reference](../kit/index.md) define what belongs on each side. The [state example](https://github.com/Tangerg/oolong/tree/main/examples/state) shows four owned drafts with submission normalization and rejection that preserves the draft, a `base.Value` shared by a choice in the form and a button outside it, and live ThemeOwner / ThemeScope composition.

## Use terminal images and layout-aware shortcuts

Run `go run ./examples/image` from the repository root in Kitty or Ghostty. Press `1` for the whole PNG, `2` for its left half or `3` for its right half. The example transmits the PNG once and changes the placement's source rectangle. You can also pass a PNG path. [Image example](https://github.com/Tangerg/oolong/tree/main/examples/image)

For a local terminal, enable the two capabilities independently when constructing a screen:

```go
features := term.Features{
    Probe:    true,
    Keyboard: term.KeyboardCompatible,
}
```

Pass `features` as `program.Config.Terminal`, the session settings that `program.ScreenConfig` and `program.InlineConfig` embed. The startup probe sends a one-pixel PNG query and a device-attributes request in the same round trip. A matching success confirms direct PNG support. An answering terminal that omits or rejects the graphics query cannot be promoted to Kitty graphics by its name. An incomplete exchange may still use terminal and environment hints. Use `cell, live := runtime.Images().LiveCell()` to check for live graphics and positive cell dimensions. Read the cell size again on `input.Resize`. On Unix, a change in cell pixels can cause a resize event even when the row and column counts stay the same. The PNG viewer waits for usable dimensions before uploading. The PNG and Mermaid viewers refit the existing picture when only the cell dimensions change. The widget shows `Alt` if it cannot display the picture.

On the UI owner, call `runtime.PrepareImages` with one `ImageBatch` key per placement. The worker calls `PNG` once per distinct key and uploads each successful result. `Ready` receives ordered results with independent placement IDs and individual errors. The PNG viewer uses a single key and keeps the set delivered to its view until the last frame.

Remove the placements before calling `ImageSet.Close`. Closing a pending set revokes delivery without waiting for the worker. The session waits for disposal and reports any error from `Run`. A refused release stays with the set. With a caller-owned host, call `Close` again after `Run` to retry only outstanding releases.

For a custom worker such as the Mermaid preview, call `resource, err := runtime.Images().Transmit(ctx, png)` in `program.Work.Run`. It waits for terminal acknowledgement. Install the resource in `Apply` on the UI owner. Use `Work.Discard` to release a revoked result through the caller-owned host. Cancellation ends an unfinished request. A returned resource lives until release, terminal handover or close.

Oolong sends Kitty image numbers (`I`) and accepts the physical image ID (`i`) allocated by the terminal. It never chooses a physical ID by a local counter. Request correlations are bounded, never reused across terminal instances in one process, and retained after cancellation until a late allocation can be deleted. Refused deletion admission is retried when output capacity returns. Terminal refusal, a malformed matching reply, input/output failure, cancellation and response timeout are explicit upload outcomes. A terminal session requires exclusive foreground ownership of input and output. Correlation is process-scoped; the protocol does not authenticate arbitrary preexisting or foreign bytes.

Set `kit.Image.Source` to a half-open rectangle in original PNG pixels, such as `image.Rect(16, 8, 48, 40)`. The zero rectangle selects the full image. For concurrent views of one transmission, give each view its own `Placement` ID. Remove its placements before releasing a live image. A terminal handover revokes its resources and a new transmission is required on return. [Kitty graphics specification](https://sw.kovidgoyal.net/kitty/graphics-protocol/)

`term.KeyboardCompatible` requests unambiguous input and alternate key codes. Keypad-specific bindings such as `kp-enter` take precedence over their ordinary equivalents. Inspect `runtime.Environment().Keyboard()` for the reported flags. Bind shortcuts with `keymap.Map`. Controls and `base.Shortcuts` match each press and repeat against it, and a `keymap.Matcher` does so for code that reads keys itself. An explicit binding in the active layout wins. For example, the alternate base key lets a `Ctrl+A` binding match the same physical key under a Cyrillic layout. Editors insert `Key.Text` when the terminal supplies it. Add `input.KeyboardReportEvents` for release events or `input.KeyboardReportText` for associated text. Requesting associated text also enables escape encoding for all keys as required by the protocol. [Keyboard example](https://github.com/Tangerg/oolong/tree/main/examples/keys) · [Kitty keyboard specification](https://sw.kovidgoyal.net/kitty/keyboard-protocol/)

The default `input.XTermKeyboard` dialect accepts XTerm's exact modified F3 forms, including Shift, Alt and Ctrl. A valid keyboard-flags reply identifies `input.KittyKeyboard` even when no enhancements are enabled; `CSI ... R` is then treated as a cursor report. The dialect also owns the shared function-key modifier fields: XTerm Meta and Kitty Super use the same bit. `CSI u` always follows its explicit Kitty grammar, and XTerm's modifyOtherKeys form `CSI 27 ; modifiers ; character ~` always follows XTerm's, so a terminal or multiplexer that sends it unrequested still delivers chords such as Shift+Enter. Acquisition sends one asynchronous keyboard query when keyboard features or startup probing are requested, including over SSH and after handover. `Terminal.Keyboard()` remains the startup probe's feature snapshot; protocol-family observations used by the decoder do not rewrite it. A custom parser may select its initial `input.ParserConfig.Keyboard` or `input.StreamConfig.Keyboard`. Cursor-query owners must use DEC private CPR (`CSI ?6n`): an unmarked reply at row 1 is byte-for-byte identical to a legacy modified F3 key. [XTerm control sequences](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html)

`grid.CursorReset` and a zero `grid.CursorStyle` request the terminal-specific DECSCUSR reset. On xterm that means a blinking block; it does not recover the user's configured or entry style. Set `term.Config.RestoreCursor` when opening a host to choose an explicit restoration target. Startup probing also queries the current cursor style and uses a valid DECRQSS reply for handover and close; without a reply, restoration uses the configured target. `ssh.Terminal.Open` applies the same explicit target without a blocking startup probe. Invalid cursor shapes are rejected before terminal acquisition, so correcting the configuration does not consume an SSH terminal's one-open lifetime. [XTerm cursor controls](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html)

Clipboard transport defaults to native OSC 52, including inside tmux. `TMUX` and `TERM` do not prove that DCS passthrough is enabled. Select `term.Features{Clipboard: clipboard.Config{TmuxPassthrough: true}}` only for a session explicitly configured for it; the SSH adapter uses the same configuration for the accepted remote terminal. Native application copying through tmux uses its `set-clipboard on` path. Passthrough requires tmux's separate `allow-passthrough` policy. [tmux clipboard](https://github.com/tmux/tmux/wiki/Clipboard) · [tmux passthrough](https://github.com/tmux/tmux/wiki/FAQ)

Use `runtime.Clipboard().Read(ctx, receive)` for a directed read. Admission errors return immediately; the callback receives the read result on the UI owner. Custom hosts implement `program.ClipboardReader.ReadClipboard(context.Context) (string, error)` and may block in that worker call. Caller cancellation or runtime shutdown revokes callback delivery. Ordinary bracketed paste remains an input event; an OSC 52 answer settles only the read that requested it.

`editor.Paste(ctx, complete)` captures the location the editor edits and its attachment. Moving focus cannot redirect the result to another editor. A successful read becomes stale if the text, the cursor or the selection changes before it arrives, even if they are the same again by then, or if the editor detaches; an unmounted editor may start a read only if it has never been attached. Read failures are reported unchanged without checking the edit location. Both admission and completion errors are explicit. `editor.ClipboardError()` belongs to the latest keyboard copy, cut or paste; an older paste completion cannot overwrite a newer refusal or success. `editor.Copy()` and `editor.Cut()` return the clipboard's refusal, and a keyboard copy or cut shows it in the same feedback row. A stale successful read is discarded quietly, while wrapped and joined provider failures remain visible. The default base Editor and Text and the kit Input and Editor presentations displays this feedback in a separate row and exposes its full reason through semantic `Description` and `StateInvalid`. Programmatic paste returns its own errors without replacing physical feedback. Empty clipboard contents succeed without deleting the current selection.

OSC 52 has no request identifier. A response timeout ends waiting after ten seconds but does not make a late reply safe for a newer request. Cancellation and terminal handover obey the same rule: `clipboard.ErrPending` remains until the earlier response is consumed. Repeated reads cannot bypass that unresolved query. Direct users of `clipboard.Channel` must provide a send callback with atomic admission; a partially emitted query is already sent and must retain its response obligation.

A complete matching answer received before its deadline that exceeds the clipboard or decoder budget settles with `clipboard.ErrResponse` and releases its query's wire slot. A cancelled result stays cancelled. A reply matches when it names the queried selection or none, because tmux leaves the field empty when the terminal it asked named several. An unfinished frame or a foreign selection cannot release the slot. Custom decoder hosts must pass the reply's first-byte and final-byte observation times to `clipboard.Channel.Answer` or `clipboard.Channel.Reject`, including the `input.OSCRejection.Prefix` for a complete oversized OSC 52. The first observation must follow query admission; the final observation must precede its deadline. `input.Stream` preserves these observations across transport reads and handles reply routing automatically. `input.Key.At` and `input.Mouse.At` likewise retain the first observation, including across Escape timeout decisions.

Ghostty implements both wire protocols. A custom libghostty host may build or configure them independently. Oolong uses the capabilities of the connected terminal. Its embedded SSH server adapter handles keyboard input but does not expose a live image host. Image passthrough through a multiplexer requires separate transport support. [Ghostty terminal features](https://ghostty.org/docs/features)
