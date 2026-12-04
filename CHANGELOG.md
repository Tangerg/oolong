# Changelog

Current public modules are independently versioned. `ui` contains the UI layers; optional dependency modules live under `extensions/`. Each release section names its module tag, for example `[ui/v0.1.0]`. Historical numeric sections below retain the coordinated release policy and API names that applied at the time.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). These modules are pre-1.0; incompatible changes are explicit migration decisions. The [release guide](docs/guides/releasing.md) describes the current procedure.

## [Unreleased]

### Breaking API migration

#### ui

- `uitest.Host.Shows` and `Hides` match the final cell rows of a full repaint, including erasure and overwrite. An unsupported painter fails a cell assertion. Use `host.Frame()` to assert its wire encoding. To decode completed output directly, call `ptytest.DecodeScreen(size, output)`.

- Replace `core/term.Relaunch` with `core/process.Relaunch(argv, env)`. Check the returned error for launch failure and use `errors.Is` for the OS cause. The `core/term.ErrRelaunch` sentinel is removed. Successful Windows launches return the child’s status. Successful Unix launches retain the process ID.

- Use `core/ansi.OSCiTerm2` in place of `core/ansi.OSCInlineFile`. Selector 1337 also carries metadata such as `CurrentDir=`. The `File=` subcommand selects an inline file.

- Custom `base.Field` implementations supply their painter through `Element()`. The separate `base.Field.Draw` requirement and `base.FormConfig.PaintField` override are removed. To accept a form's theme, implement `base.ThemedField.DrawWith`. A base form can supply the live look with `FieldLook: func() base.Look`. A kit form supplies it from its scope and glyphs.

- Replace `core/program.NewScreen`, `core/program.NewInline` and the one-use `core/program.Screen` and `core/program.Inline` handles with `cfg.Run(ctx)` on `program.ScreenConfig` or `program.InlineConfig`. Each call starts a fresh session, including after cancellation or a build failure. Remove handling of `core/program.ErrAlreadyRun`. For preflight, `cfg.Validate()` checks the builder, host settings and applicable publication limits before terminal I/O.

- Replace `base.Block` with `grid.Drawable` for `base.(*Transcript).Add`, `base.(*Transcript).Replace`, `base.(*Transcript).Block`, `base.(*Transcript).Last`, and `base.TranscriptLayout.Block`. A committed layout uses the prepared drawable at its staged width for painting and selection. A body that prepares selectable text implements `text.Projector` on that drawable. Use the live transcript to obtain the source or stage a new width to reflow.

- For an in-memory test host, read events through `host.Input().Events()` and the final result through `host.Input().Err()`. The direct methods `uitest.(*Host).Events` and `uitest.(*Host).Err` are removed. Keep the host returned by `uitest.New` to send input or close the session. For `uitest.(*Host).BindPointerInput`, use `host.Input().(program.PointerSource).BindPointerInput(capture)`. For `uitest.(*Host).Repaints`, use `host.Input().(program.RepaintSource).Repaints()`. The source orders both with physical events.
- Pass an opened `*term.Terminal` directly as `core/program.Config.Host` and remove `core/program.TerminalHost`. Read `terminal.Input().Events()` and, after closure, `terminal.Input().Err()` in place of `core/term.(*Terminal).Events` and `core/term.(*Terminal).InputErr`.
- Custom `core/program.Host.Input` and `core/program.Host.Writer` methods now return `core/input.Source` and `core/term.FrameSink`. These replace `core/program.EventSource` and `core/program.FrameWriter`, including the return types of `uitest.(*Host).Input` and `uitest.(*Host).Writer`. Use the sequence returned by each accepted `Queue` call. The global admission watermark formerly exposed by `core/term.FrameSink.Queued` belongs to the writer owner through `(*term.Writer).Queued`.

- Replace `core/publication.ErrTooLarge` with `grid.ErrCaptureLimit` when a permanent capture exceeds its per-item cell or storage budget. Retrying the same refusal preserves its identity. A transcript clears the refusal once the item is only waiting for layout or transport capacity.

- Replace `core/content.WidthPreparer`, `core/content.PrepareWidth` and `core/content.PreparedLayout` with their counterparts in `core/grid`. A permanent publisher reads the immutable projection at its current viewport width. On `publication.ErrLayoutNotReady`, prepare that width and retry. Pass `runtime.Publisher()` directly to a transcript and call `transcript.RetryPublication()` once the layout is ready.

- Replace `base.(*Scroll).Handle` with `viewport.Handle(event)` for a focusable scrolling widget. A custom control owns its key matcher, routes scroll actions to `scroll.Do(action)`, and passes mouse reports to `scroll.HandleWheel(mouse)`.

- `base.NewTable` takes `base.ListConfig[T]` directly. Remove the `base.TableConfig` wrapper and its embedded `base.TableConfig.ListConfig` field. Replace `base.TableConfig[T]{Items: items}` with `base.ListConfig[T]{Items: items}`. Configure sortable columns with `table.SetSortColumns`.

- Replace `core/program.(*Runtime).Start`, `core/program.(*Runtime).After` and `core/program.(*Runtime).Every` with `scope.Start(work)`, `scope.After(delay, fn)` and `scope.Every(interval, fn)`. Each scope schedules on its creating session. Remove handling for `core/program.ErrForeignScope`. A zero or ended scope refuses work with `program.ErrScopeClosed`.
  The same calls replace the three promoted methods on an inline runtime (`core/program.(*Runtime).Start, method set of *InlineRuntime`, `core/program.(*Runtime).After, method set of *InlineRuntime` and `core/program.(*Runtime).Every, method set of *InlineRuntime`).

- Replace `core/publication.Config.Width`, `core/publication.Config.Ground` and `core/publication.(*Publisher).SetGeometry` with `publication.Config{Viewport: canvas}`. Resize the canvas or call its `SetGround`. Each new capture reads the current values. A zero-width viewport refuses capture until it has width again.

- Replace `base.SettingsConfig.EditKeys`, `base.(*Settings[T]).EditKeys` and `base.(*Settings[T]).SetEditKeys` with one `Keys` map for navigation and value actions. Start with `keys := base.DefaultSettingsKeys()`, change bindings, and call `settings.SetKeys(keys)`. `settings.KeysFor(action)` reports both kinds of binding.

- Replace `core/publication.Batch.Items` and `core/publication.Contribution` with `batch.Contents()`. Pass the captures to `canvas.Prepare(batch.Contents()...)`. The receipt returned by `TryPublish` supplies the publication ID through `receipt.Snapshot().ID`.

- Remove `core/content.StreamConfig.Format` from stream construction. Pass the renderer to `document.Snapshot().Prepare(ctx, render)`. This replaces `core/content.(*Registry).Prepare` and `core/content.SourceSnapshot.Format`. For named dispatch, the application supplies a renderer that calls `registry.Render(ctx, format, source)` with its chosen format.

- `core/term.(*Terminal).Transmit`, `core/program.ImageHost.Transmit` and `core/program.Images.Transmit` return `(graphics.Resource, error)` after terminal acknowledgement. Call `resource, err := images.Transmit(ctx, png)` on a worker and install the resource on the UI owner. Hosts return their result directly. The single-result channel and `core/graphics.UploadResult` are removed.

- `core/input.Validate` returns `(int, error)`. The integer is the admitted event's queue charge, or zero on rejection. Replace `core/input.ByteSize` and any separate validation with `size, err := input.Validate(event)`. A `scene.CapturedInput` carries its admitted charge in `ByteSize()`. `uitest.Host.Send` now refuses malformed values before queueing them.

- `base.ConfirmControl.Change` now receives every live `base.Confirm.Request`, including stale revisions and requests for the currently displayed value. Check the revision in the owner. For a matching value, the owner can return `scene.Unchanged` or supersede an outstanding change.
- `kit.ThemeScope` stores a set of frozen role overrides. It and the skin values that contain it, `kit.Button`, `kit.Dialog` and `kit.Tabs`, can no longer be compared with `==` or used as map keys. Use the pointers returned by their constructors or scope methods for identity. Compare `scope.Snapshot().Palette` to check palette equality.
- `core/input.Stamp` takes and returns one event instead of a slice. Every caller stamped a single event at its arrival. Replace `input.Stamp([]input.Event{event}, at)[0]` with `input.Stamp(event, at)`.
- `base.ChoiceRow[T]` names the row painter shared by `base.SelectConfig.Row`, `base.MultiSelectConfig.Row`, and `base.(*choiceList[T]).Row` and `base.(*choiceList[T]).SetRow`, which `base.Select` and `base.MultiSelect` promote. Its parameters say which flag is the cursor's row and which marks an option that is part of the answer. Function literals still convert implicitly; a variable declared with the old unnamed function type must be converted.
- `base.(*TranscriptItem).Receipt` also reports whether the publisher admitted the item. Before admission, and for an item retired without publication, there is no receipt; the zero `core/publication.Receipt` it used to return read as a failed publication. Replace `item.Receipt()` with `receipt, ok := item.Receipt()`.
- `core/grid.Output` holds its transaction directly instead of through a shared pointer, so a copied `Output` value no longer settles with the original. Keep the `*Output` that `Prepare` returns; nothing in the API hands out values.
- Every live kit skin takes its palette from `Scope` alone. `kit.ButtonConfig.Theme`, `kit.DialogConfig.Theme`, `kit.EditorConfig.Theme`, `kit.FormConfig.Theme`, `kit.InputConfig.Theme`, `kit.PanelConfig.Theme`, `kit.SettingsConfig.Theme`, `kit.SliderConfig.Theme`, `kit.TabsConfig.Theme`, `kit.TranscriptConfig.Theme`, `kit.TreeConfig.Theme` are removed, and so are `kit.ButtonConfig.Appearance`, `kit.DialogConfig.Appearance`, `kit.EditorConfig.Appearance`, `kit.FormConfig.Appearance`, `kit.InputConfig.Appearance`, `kit.PanelConfig.Appearance`, `kit.SettingsConfig.Appearance`, `kit.SliderConfig.Appearance`, `kit.TabsConfig.Appearance`, `kit.TranscriptConfig.Appearance`, `kit.TreeConfig.Appearance`. A static Theme beside a Scope was a construction panic, and an Appearance override restated `ThemeScope.With`. Replace `Theme: theme` with `Scope: theme.Scope()`, using the new `kit.Theme.Scope`, and `Scope: scope, Appearance: override` with `Scope: scope.With(override)`.
- `base.Retention`, `base.Retain`, `base.PublishCompleted` and `base.TranscriptConfig.Retention` are removed. A configured `Publisher` now selects publication by itself: the enum restated whether one was present, and under `Retain` a transcript stored and subscribed to a publisher it never used. `base.TranscriptConfig.Validate` and `base.NewTranscript` refuse `PublishPartial` or `KeepCompleted` without a publisher, and a typed-nil publisher. Delete `Retention: base.PublishCompleted`; a transcript that keeps every item leaves the publication settings unset.
- `core/content.DocumentChange.Publishable` is removed. It called a partial result publishable and a failed one not, while `base.Transcript` publishes both only under `PublishPartial`, so the content package carried a second publication rule that disagreed with the owner of publication. The new `core/content.DocumentState.Settled` reports the fact the content package does own: the final revision has been prepared, and the document will not change again. Replace `change.Publishable()` with `change.State.Settled()` to ask whether a document has finished, or compare `change.State` with `content.Final` to ask for a complete result.
- Refusals to advance a 64-bit revision, identity or writer sequence are removed. A 64-bit counter advanced a billion times a second takes centuries to wrap. Operations that documented a panic or error for exhaustion, including `base.Transcript.Add`, `core/content.StreamDocument.Append`, `core/publication.Publisher.TryPublish`, `core/program.Runtime.Start`, `core/term.Writer.Queue` and `kit.ThemeOwner.Set`, no longer have that failure.

#### extensions/markdown

- Replace `markdown.(*Look).SetRenderer` and its callback types `markdown.Renderer` and `markdown.ExtensionRenderer` with the fields `Look.RenderCode` and `Look.RenderMath`. Code receives the caller context, language and source. Math receives the context and source. A nil field displays the original source.
- Replace `markdown.NewRenderer` and `markdown.RendererConfig` with `look.Renderer()` for repeated preparation. A direct call takes the same context in `markdown.Render(ctx, source, look)`. Cancellation stops the next block and returns its cause together with any diagnostics already reported.

- `markdown.Render` returns a `*markdown.Snapshot`. Replace `markdown.Doc` and its `SetBlocks` call with `doc, err := markdown.Render(ctx, source, look)`. Assign the returned pointer on replacement. For incremental input, append bytes to a `content.StreamDocument` and prepare its complete source. Use `doc.Blocks()` when a caller needs individual blocks. A failed embedded renderer can return a diagnostic alongside a readable outer document. Both rendering entry points preserve that result.

#### extensions/mermaid

- Replace `mermaid.New`, `mermaid.Renderer` and `mermaid.(*Renderer).Render` with `mermaid.Parse(source, config)`. Its `Diagram` draws Unicode text at a column width, returns SVG and writes PNG to an `io.Writer`. Replace `mermaid.Image`, `mermaid.(*Image).PNG` and `mermaid.(*Image).Size` with the chosen output. Calls are synchronous. Scope revocation discards obsolete results and a running Sketch call finishes on its worker.
- `mermaid.Config.Theme` takes a Sketch theme name. `mermaid.Theme`, `mermaid.ThemeBase`, `mermaid.ThemeDark`, `mermaid.ThemeDefault`, `mermaid.ThemeForest` and `mermaid.ThemeNeutral` are removed. Empty selects the default palette.
- Remove `mermaid.Config.Executable`, `mermaid.Config.Node`, `mermaid.Config.Browser`, `mermaid.Config.Timeout`, `mermaid.Config.Width`, `mermaid.Config.Height`, `mermaid.Config.MaxEdges`, `mermaid.Config.MaxOutputBytes`, `mermaid.Config.MaxPixels` and `mermaid.Config.MaxSourceBytes`. Sketch and the extension enforce input and drawing limits in process. Parse failures carry Sketch error codes in place of `mermaid.ErrLimit`. Syntax follows Pele 1.13.0.

#### extensions/ssh

- `(*Host).Input` returns `input.Source` and `(*Host).Writer` returns `term.FrameSink`. Both use the same transport contracts as a local terminal.

### Added

- `base.EditSession.Capture` saves a text range with its atomic element identities. `base.Editor.SetContent` restores it in one undoable revision. The composer uses it to recall a draft with its original paste bytes.

- `core/program.Scope.StartStream` runs a producer with an ordered, bounded writer and delivers its final outcome to the scope's owner. The returned task reports worker completion and delivery separately.

- `core/content.StreamDocument.Abort` closes an unfinished source and settles failed final preparation in one notification. `DocumentChange.Err()` preserves a sole cause unchanged and combines both causes when source and preparation fail independently.
- `base.Transcript.RetryPublication` retries a completed prefix when its content becomes ready. The streaming examples use it after width-specific layout completes. Another transcript with a prepared body can publish immediately.

- `ui/uitest/drawtest` checks repeated measurement, drawing and semantic state for components and renderer extensions. `drawtest.Capture` also records a frame for comparisons across widths or worker operations.

- `core/grid.WidthPreparer` names the contract between a rendered body whose layout at a width can be completed on a worker and the scheduler that does so. `core/grid.PrepareWidth` and `core/grid.PreparedLayout` apply it to any body, treating one without width preparation as its own projection at every width. A scheduler used to restate the interface privately and found out only at run time when an implementation no longer matched it; `markdown.Snapshot` now declares that it satisfies the interface.
- `core/content.SourceSnapshot.Failed` settles a revision whose preparation ended with an error before producing a body, such as a refused or abandoned worker. It replaces a renderer that ignored its input to return that error, which also had to pick a context `Prepare` would read first.
- `core/process.RunGroup` runs a Unix command as a process group leader and ends the whole group before reaping it. An already cancelled context prevents startup and returns its cause. During execution, cancellation sends SIGINT and then, after a caller-chosen grace period, SIGKILL. It owns the signal-then-reap order that each caller of `SignalGroup` and `WaitExit` used to repeat.
- `core/text.Line.Field` prepares an independent field without padding it, the preparation `Line.Pad` applies first. Replace `line.Pad(0, layout.Start)` with `line.Field()`.

### Changed

- The `run` example uses the child’s original stdin, stdout and stderr when input or output is redirected. On an interactive terminal it returns the completed command’s exit code or 130 when interrupted before completion. [Command examples](docs/guides/examples.md#command-output-admission)

- `core/content.SourceSnapshot.Prepare` calls the renderer it is given without first checking it for nil. It used to settle a nil renderer as `ErrUnknownFormat`, naming a format problem for what is a caller bug; `ErrUnknownFormat` now comes only from a `Registry` that has no binding for the format.
- `base.Text` must be constructed with `base.NewText`, which builds its single-line editor with `base.NewEditor`. The zero value used to be forced back to one line on every edit, and the constructor repeated the editor's own validation.
- Methods that used to accept a nil or zero receiver and quietly do nothing now require a constructed value: `core/scene.Root`, `core/scene.Group`, `core/scene.Prepared`, `core/scene.Action`, `core/publication.Publisher` and `core/publication.Receipt`, `core/content.StreamDocument` and `core/content.Registry`, `core/text.Layout` and `core/text.Block`, `core/grid.Surface`, `core/keymap.Matcher`, `core/anim.Timeline`, `core/program.Screen`, `core/program.Inline`, `core/program.Scope`, `core/program.ByteIngress`, the `Snapshot`, `Done` and `Settled` methods of `core/program.Task`, `uitest.Host`, `uitest/ptytest.Screen` and `automation.Driver`. A nil receiver there was always a caller bug that the silent default hid. Capability handles that a `core/program.Runtime` hands out keep a stopped zero value, a nil `core/program.Timer` still has nothing to stop, and a nil `core/program.Task` still reports that cancellation did not start.
- `kit.NewEditor` accepts a `Behavior.Session`, so a skinned editor can be one more view of a shared `base.EditSession`. Only `Behavior.Look`, which the skin paints, must stay unset.
- `kit.NewEditor` builds its controller with `base.NewEditor(config.Behavior)`, like every other kit skin, instead of replaying the behavior through setters, so a behavior setting cannot be dropped by the skin.

### Fixed

- The SSH extension now selects `golang.org/x/crypto` v0.59.0. This release excludes the unused OpenPGP package covered by [GO-2026-5932](https://pkg.go.dev/vuln/GO-2026-5932).

- Plain paragraphs, spoken form questions and file previews preserve logical lines across LF, CRLF and CR input. Use `text.LogicalLines` to apply the same rule to plain source, including its final empty line.

- Supervised commands now settle normally on Wine 11. The Windows Job observer begins with limited query access and requests the other documented query right only after a denied membership check. Each handle must establish membership before it is retained. [Win32 membership contract](https://learn.microsoft.com/en-us/windows/win32/api/jobapi/nf-jobapi-isprocessinjob)
- The Windows command runner closes the output pipe reader as soon as the destination refuses a write. A child producing more than the pipe can hold can then exit, and the caller receives the original write failure.
- A modal can take keyboard input once its frame is confirmed, including when the terminal resized while the write was pending. Old coordinates expire on resize. Custom scene hosts must report completed writes with `Root.Wrote` to release pending frame capacity across resizes.
- `core/link.FileURI` encodes absolute paths for OSC 7 directory reports and OSC 8 paragraph links. A UNC path such as `\\server\share\work` uses `file://server/share/work`. A drive path uses the supplied host. Paragraphs can now emit links for drive and UNC paths produced by another operating system. [File URI authority](https://www.rfc-editor.org/rfc/rfc8089.html#appendix-E.3.1)

- `core/program.Runtime.NewScope` refuses an unattached element lease during `Build`. A session-bound scope can still be created during construction.
- A task snapshot reports `DeliveryDelivered` on entry to `Apply`. `Task.Settled` continues to wait for the callback to unwind.
- A terminal write failure observed during display handover settles pending inline publication receipts before `Session.Hand` returns.
- Measuring a Markdown snapshot concurrently preserves a ready layout for the same width.
- A form requests cancellation of work accepted by a submit callback that the callback itself superseded before returning.
- A worker can query image capabilities while its program shuts down without racing host teardown.
- A writer drain that times out still advances scene and publication progress through the confirmed prefix.

## [ui/v0.31.1] — 2026-12-02

- The PTY session teardown test makes both processes ignore terminal hangup before announcing readiness, so it can verify group termination on macOS and Linux.

## [ui/v0.31.0] — 2026-12-02

- `base.Transcript.SetMaxItems` changes the live retention limit while keeping block identities, selections and subscriptions. A limit below the number of retained blocks is refused.
- `base.Transcript.SelectMatch` changes the current match without scrolling. Use `RevealMatch` to scroll to it, `MatchCount` to read the accepted result count and `TranscriptLayout.SameProjection` to identify reusable results.
- `core/program.Work.Discard` receives a worker result when cancellation revokes delivery before `Apply` begins. Release acquired resources there. Program shutdown joins the cleanup before closing the host and returns its errors.

## [ui/v0.30.1] — 2026-11-28

### Fixed

- Route modal keys and paste using the completed frame write even when input arrives ahead of the writer's notification.
- Preserve ANSI and UTF-8 boundaries across PTY resizes and use complete synchronized updates for screen assertions.

## [ui/v0.30.0] — 2026-11-23

### Breaking API migration

#### ui

- `core/scene.Availability` is opaque. The `core/scene.Availability.Disabled` and `core/scene.Availability.Reason` fields become methods, the zero value still allows an operation, and `core/scene.Unavailable(reason)` constructs a refusal; an empty reason panics. An available operation can no longer carry a refusal reason: replace `Availability{Disabled: cond, Reason: r}` with a branch that returns `Unavailable(r)` only when `cond` holds.
- `core/scene.ActionDescription.Availability` is replaced by the `Disabled` and `Reason` fields. The observed reason may be truncated by the query budget, even to nothing, without making a refused action read as available.
- A behavior's `core/scene.Semantic.State` may no longer report `StateFocused` or `StateDisabled`. Observation derives both from actual focus and eligibility and refuses a behavior that reports them with `scene.ErrInvalid`, instead of silently overwriting its value.
- `core/input.WheelFor` and `core/graphics.Detect` read only the driven terminal's environment, as a `core/termenv.Lookup`; the reported name and Sixel claim they also took are applied by `Wheel.Negotiated` and `Protocol.Negotiated`, which recognize terminals through the same `core/termenv.Recognize`. Replace `input.WheelFor(lookup, name)` with `input.WheelFor(lookup).Negotiated(name)` and `graphics.Detect(lookup, name, sixel)` with `graphics.Detect(lookup).Negotiated(name, sixel)`.
- `core/term.OpenOn`, `core/term.Config.Modes`, `core/term.DetectDepth` and `core/term.DetectLocale` take a `core/termenv.Lookup`. `os.LookupEnv` and any function of the same shape still convert implicitly.
- `base.Field.Prompt` is replaced by `base.Field.Label`, and `base.(*Text).Prompt`, `base.(*Confirm).Prompt`, `base.(*choiceList[T]).Prompt, method set of *Select` and `base.(*choiceList[T]).Prompt, method set of *MultiSelect` are removed. Each field already exposed the same label through `Label` beside its `SetLabel`; a custom field renames its `Prompt` method to `Label`.
- `base.(*Scroll).Wheel` is renamed `base.(*Scroll).SetWheel`, the name of what it does.
- `core/program.Dispatcher.Post` refuses a nil callback instead of reading it as a frame request. Use `core/program.(*Runtime).Refresh` to request a frame without work; a posted callback already requests one.
- `core/ansi.ShowCursor` and `core/ansi.HideCursor` are replaced by `core/ansi.ModeCursorVisible.Set()` and `Reset()`. Every DEC private mode the framework sets is an `ansi.Mode`, whose number is spelled once for both halves.
- `core/input.Key.FallbackRune` is replaced by `core/input.Key.Typed`, which owns the whole rule for what a key enters: nothing for a release or a key held with a modifier other than Shift, the reported text when there is some, and otherwise the character the key stands for. Callers that combined `FallbackRune` with their own modifier and transition checks call `Typed` and insert a non-empty result.
- `kit.(*Transcript).Draw` returns the `base.TranscriptView` it staged, as `kit.Box.Draw` returns its interior, so a paint slot decorates the same rows instead of reimplementing selection and match painting over a second window. Install it as a paint slot through a closure, `func(frame scene.Frame) { skin.Draw(frame) }`.
- `base.(*Editor).Cursor` returns a `base.Caret`, and `base.(*Editor).SetCursor` and `base.(*Editor).ElementAt` take one. A logical position is a `Caret` everywhere the editor speaks of one, as `Selection`, `At` and `Spans` already did. Replace `line, offset := editor.Cursor()` with `at := editor.Cursor()` and `editor.SetCursor(line, offset)` with `editor.SetCursor(base.Caret{Line: line, Byte: offset})`.
- `core/clipboard.Command` is removed. OSC command numbers belong to `core/ansi`; use `core/ansi.OSCClipboard`.
- `core/scene.MeasureRows` moves to `core/layout.MeasureRows`, beside `core/layout.MeasureFunc`, which `core/scene.ElementConfig.Measure` and `core/scene.Element.SetMeasure` now take. Function literals still convert implicitly.
- Every kit configuration over a base controller carries the controller's configuration in `Behavior`, as `kit.ButtonConfig`, `kit.SliderConfig` and `kit.TranscriptConfig` already did, instead of repeating its fields and drifting from them. Move these fields into `Behavior`: `kit.ComposerConfig.Clipboard`, `kit.ComposerConfig.Initial`, `kit.ComposerConfig.Keys`, `kit.ComposerConfig.MaxRows` and `kit.ComposerConfig.Placeholder`, now `kit.EditorConfig.Behavior` (a `base.EditorConfig`); `kit.DialogConfig.Description`, `kit.DialogConfig.DismissOutside`, `kit.DialogConfig.Dismissed`, `kit.DialogConfig.Initial`, `kit.DialogConfig.Keys` and `kit.DialogConfig.Title`, with `kit.DialogConfig.Body` becoming `Behavior.Content` (a `base.DialogConfig`); `kit.FormConfig.Cancel`, `kit.FormConfig.Check`, `kit.FormConfig.Fields`, `kit.FormConfig.Gap`, `kit.FormConfig.Key`, `kit.FormConfig.Keys`, `kit.FormConfig.Submit` and `kit.FormConfig.Title` (a `base.FormConfig`); `kit.InputConfig.Clipboard`, `kit.InputConfig.Initial`, `kit.InputConfig.Key`, `kit.InputConfig.Keys`, `kit.InputConfig.Label` and `kit.InputConfig.Placeholder`, with `kit.InputConfig.Validate` becoming `Behavior.Check` (a `base.TextConfig`); `kit.SettingsConfig.Change`, `kit.SettingsConfig.EditKeys`, `kit.SettingsConfig.Items`, `kit.SettingsConfig.Keys` and `kit.SettingsConfig.Wrap` (a `base.SettingsConfig`, which now holds the items, keys and wrapping it used to leave to post-construction setters); `kit.TabsConfig.Initial`, `kit.TabsConfig.Items`, `kit.TabsConfig.Keys` and `kit.TabsConfig.NoWrap` (a `base.TabsConfig`); and `kit.TreeConfig.Nodes` (a `base.TreeConfig`). A `Behavior` field naming an appearance slot the skin fills, such as a form's `PaintField` or an editor's `Look`, panics instead of being silently ignored. The kit tree and editor gain the keys, gutter, cursor style and single-line settings their skins used to drop.
- `base.NewTree` takes a `base.TreeConfig` with the nodes, row painter and key map, like the other collection controllers, instead of variadic nodes. Replace `base.NewTree(nodes...)` with `base.NewTree(base.TreeConfig[T]{Nodes: nodes})`.
- `uitest/ptytest.(*Transcript).Screen` takes no size. The transcript records the geometry each `Session.Resize` sets and decodes only the output written for the current one, so a test no longer repeats the size it configured or slices off the output laid out before a resize. Replace `Transcript().Screen(size)` with `Transcript().Screen()`.
- `base.NewTranscript`, `kit.NewTranscript` and `base.NewVirtualWindow` panic for an invalid configuration instead of returning an error, like every other base and kit constructor. `base.TranscriptConfig.Validate` and `base.VirtualConfig.Validate` report the same refusal for settings that come from outside the program. Every kit constructor now refuses competing `Theme` and `Scope` sources the same way; `kit.NewTranscript` no longer reports it as an error.
- `base.(*Settings[T]).List` is removed. `base.Settings`, `base.Table` and `base.List` share one set of rows, so a settings list or a table answers `Selected`, `Select`, `Move`, `Items`, `Len`, `At`, `Hit`, `Scroll`, `Subscribe`, `SetRow`, `SetKeys`, `SetWrap` and the rest of the list API directly; `base.Table` gains `Hit` and `Subscribe` this way. Replace `settings.List().Select(i)` with `settings.Select(i)`.
- `core/scene.(*Root).FocusNext`, `core/scene.Event.FocusNext` and `core/scene.KeyboardLease.FocusNext` take no direction; `FocusPrev` moves the other way. Replace `FocusNext(false)` with `FocusNext()` and `FocusNext(true)` with `FocusPrev()`.
- `core/ansi.QueryCursorStyle` and the other composed `core/ansi` sequences are typed string constants, because each is now spelled from the bytes that select it rather than from a second literal.
- Methods of `base` and `kit` types panic on a nil receiver, as `base.List`'s already did, instead of some reading a nil value as empty and some setters ignoring it. A nil `core/keymap.Map` still reads as empty and now panics when changed, like a built-in map.
- `base.(*Table[T]).Sorted` returns the active `base.SortOrder` and whether the rows are sorted, instead of spreading the same order across a column, a direction and a flag; `kit.Table.Sorted` takes the same shape, so `Sorted: rows.Sorted` still wires a header to a table. `base.(*Table[T]).ClearSort` reports whether the rows were sorted, as `SetSort` already did.
- `core/publication.(*Publisher).Fail` is removed. `Close` is the one way to end publication: pending items fail and items a writer accepted settle as unknown partial, which is what every caller of `Fail` asked for.
- `base.(*Dialog).Show` and `base.(*Dialog).Dismiss` report whether they changed the dialog, like `base.(*Completion).Dismiss`, so the dialog's semantic actions report `Unchanged` for a dialog that was already open or closed.
- Clipboard copy reports failure as an error at every layer, as reads already did: `core/clipboard.(*Channel).Copy` returns `core/clipboard.ErrTooLarge`, `errors.ErrUnsupported` or `core/clipboard.ErrSelection`; `core/term.(*Terminal).Copy`, `core/program.CopyHost.Copy`, `core/program.Clipboard.Copy` and `base.Clipboard.Copy` return an error instead of a bool, and `core/program.Clipboard.Copy` returns `core/program.ErrStopped` once its program has ended. `base.(*Editor).Copy` and `base.(*Editor).Cut` return the clipboard's refusal, and a keyboard copy or cut shows it in the editor's feedback row, so text too large to copy no longer vanishes silently. `base.(*Editor).PasteError` and `base.(*Text).PasteError` become `ClipboardError`, which covers copy, cut and paste.
- `kit.Status` embeds the `kit.Spinner` it draws instead of repeating its fields and keeping a second animation frame: `kit.Status.Theme`, `kit.Status.Glyphs` and the label are the spinner's, and `kit.Status.Doing` becomes the promoted `Label`. Replace `kit.Status{Theme: t, Glyphs: g, Doing: d}` with `kit.Status{Theme: t, Glyphs: g, Label: d}`.
- `core/keymap.(*Map).Bind` and `core/keymap.(*Map).Rebind` panic for the empty action, which is reserved for no action, as they already did for an invalid chord, instead of silently binding nothing. `base.(*Commands[T]).Add` panics for an empty name, as it already did for an empty alias, instead of silently registering nothing.
- A program delivers `core/input.FocusIn` to its scene after requesting the full repaint it already made, as it delivers `FocusOut`, so an application can follow terminal focus without inferring the return from keystrokes.
- A `kit.Panel` whose content holds the keyboard draws its border in the palette's `Accent`.
- `base.TableConfig` embeds `base.ListConfig` instead of repeating `base.TableConfig.Items`, `base.TableConfig.Row`, `base.TableConfig.Keys` and `base.TableConfig.Wrap`; a table's rows take exactly a list's settings, and composite literals naming those fields still compile. `base.DefaultListKeys` binds Enter to `base.Activate`; a list without an activation does not consume it.
- `core/scene.Element.SetPaint`, `core/scene.Element.SetMeasure` and `core/scene.Element.SetFocusable` panic instead of returning an error, with `scene.ErrInvalid` for a zero element, `scene.ErrMounted` for a mounted one and `scene.ErrBusy` during presentation or observation. Filling a capability slot is assembly, and every caller could only panic on the error. Replace `if err := element.SetPaint(paint); err != nil { panic(err) }` with `element.SetPaint(paint)`. `SetFocusable(nil)` makes an element never focusable.
- A modal layer takes keys and pastes only once a written frame has shown it as it is now composed. Opening a layer or replacing its content waits for that frame, and typed input that arrives before it is consumed without delivery, so a key typed at what lay beneath cannot answer a dialog the user has not seen; terminal reports and focus notices still arrive. A test that opens a dialog and then sends keys draws a frame in between, as the program loop does.
- A `base.Form` without fields takes keyboard focus itself, so its submit and cancel keys reach it; a form with fields still leaves focus to them.
- `kit.Entry.Body` is any passive block instead of a string, so a rendered document or a diff takes the same label, gutter and spacing as a paragraph instead of an application drawing that layout again. `kit.Entry` has value methods. Replace `Body: s` with `Body: kit.NewParagraph(s, theme.Text)`.
- A `base.Completion` element reports its widest candidate when measured across, so a panel or box around it measures that width plus its own frame.
- A click on transcript text that does not drag leaves nothing selected instead of selecting the character under it, so a click no longer highlights a stray cell or gives a copy that one character. Dragging still selects, and a double or triple click still selects the word or the line.
- `base.Doer` is removed. Nothing consumed it: every controller with a key map has `Do(action) bool`, which reports whether it consumed the action, and a caller that needs the method declares the interface it consumes.
- `kit.Composer`, `kit.ComposerConfig` and `kit.NewComposer` are renamed `kit.Editor`, `kit.EditorConfig` and `kit.NewEditor`, the skin of a `base.Editor` named after what it dresses, as `kit.Transcript` and `kit.Tree` are. `kit.DefaultComposerRows` is removed: `kit.EditorConfig.Behavior.MaxRows` means what `base.EditorConfig.MaxRows` means, so zero leaves the field unlimited at construction as it does afterwards, instead of a full-height editor passing an arbitrarily large cap; an editor that should stay short sets its cap.

### Added

- `base.Transcript` keeps a current item, the one commands such as a copy act on. `Current` and `SetCurrent` read and move it, `Do` steps it for `SelectPrev`, `SelectNext`, `SelectFirst` and `SelectLast` bound in the transcript's key map and reveals where it lands, a first step lands on an item in view, and a press on an item makes it current; `base.TranscriptLayout.BlockText` reads one item's text by the rule a selection over it copies. Retention owns it with the items: when the current item retires, the oldest retained item becomes current, so an application no longer keeps its own cursor and recomputes the retained range to keep it valid.
- `core/scene.ElementConfig.Autofocus`, with `core/scene.Element.SetAutofocus` for a control's element, marks where keyboard focus starts when a layer settles focus with nothing focused: the first focusable element inside an autofocus element, ahead of focusable elements outside one. An editor below a scrolling log and a form below the document it concerns start with the keys, without posting a focus request after construction or taking focus away from what precedes them. `base.(*Viewport).Handle` scrolls for input forwarded from a composition that keeps focus elsewhere, from the viewport's own effective key map, as `base.(*Transcript).Handle` and the list controllers already did.
- `kit.Disclosure` is a summary that opens onto details, with a marker that says whether there is anything to open and whether it is open, and `kit.Framed` is a body inside a `kit.Box` as one passive block. Both measure, draw and project text as one layout, so collapsible details or a block set apart on its own surface no longer hand-align their copied rows.
- `core/scene.ElementConfig.Shortcut` sees every key root-first before any `Preview`, and still runs while a modal layer the element contains holds the keyboard. Commands that belong to the whole composition, such as quitting or cancelling work, go there instead of being installed again inside every dialog's content. `core/text.JoinRows` is the logical text of rendered rows, joined by each `Row.Separator` after `core/text.Row.Display` removes what a terminal shows nothing for; copied and searched text use that one rule.
- `base.Layers` keeps content beneath an ordered stack of overlays: `Show` adds an overlay or raises one already shown without remounting it, `Dismiss` removes it, and the most recently shown overlay draws on top and, when modal, holds the keyboard. `base.EditSessionConfig.Mask`, `base.EditorConfig.Mask` and `base.TextConfig.Mask`, carried by `kit.EditorConfig.Behavior` and `kit.InputConfig.Behavior`, make a password field construction state instead of a setter called afterwards; a mask beside a supplied `Session` panics like the other competing document policies.
- `base.TranscriptLayout.Text` returns the logical text of every block, joined exactly as a selection over all of them copies it, so copying with nothing selected no longer reassembles rows by hand.
- `base.ListConfig.Same` and `base.FilterConfig.Same` identify items, so replacing a list, table or filter source keeps the cursor on the same item wherever it moved instead of on the same index or, for a filter, the top; a new filter pattern still starts at the top. `kit.Indent.Rule` and `kit.Indent.RuleStyle` draw a one-cell rule beside every body row, the quote bar or rail a block draws beside its details, without projecting it as text.
- `base.ListConfig.Activate` and `base.FilterConfig.Activate` open or choose an item from the activation key or from a click that presses and releases the same row, so a picker no longer tracks its own presses or wires Enter beside the list; a drag to another row cannot activate. List, Filter and Table expose the same activation to automation as `scene.ActionActivate` on a `base.CollectionIndex`.
- `kit.Split` draws one row with a truncating start and an end pinned whole against the right edge, dropped rather than cut when the row is too narrow, and projects both for selection. `kit.Status` draws through it. `core/program.Images` documents that its methods are safe from any goroutine, and `core/program.ImageHost` requires it, so a worker uploads directly instead of starting the upload through the dispatcher.
- `core/scene.Passive` configures an element that draws passive content and measures its height, so `scene.NewElement(scene.Passive(content))` replaces the paint-and-measure configuration every application wrote by hand. `kit.DialogConfig.Fit`, with `kit.(*Dialog).SetFit`, sizes a dialog's panel to its content up to its placement and follows the content as it changes, so forms no longer reserve rows for validation messages or restate the dialog chrome.
- `core/scene.AppliedIf` reports an action that finished synchronously as `Applied` or `Unchanged` from whether it changed its owner. `core/ansi` adds the `CHA`, `ED`, `VPA` and `HVP` function mnemonics and `DECPrivate`, the marker of a private mode, so terminal-output models decode with the same vocabulary renderers encode with.
- `core/ansi.Piece.CursorStyle` reads a DECSCUSR sequence back into the `core/ansi.CursorStyle` it selects, and `core/ansi.ControlIntroducer` is the byte that opens a control sequence, so decoders and output models no longer spell either themselves.
- `core/termenv` owns terminal identification from a session's explicit environment. `Lookup` reads variables, `TERM` and the joined terminal identity, multiplexer and WSL sessions, and memoizes a startup snapshot; `Terminal`, `Lookup.Terminal` and `Recognize` name the emulator from native markers, environment names or a reported name. Wheel batching, image-protocol detection and keyboard compatibility map that one identity to their own policies instead of keeping separate name tables.
- `core/ansi` owns the control-sequence vocabulary encoders and decoders share: `CSI`, `ST`, the `OSCIntroducer`, `DCSIntroducer` and `APCIntroducer` strings, the `Function` final-byte mnemonics, `AppendCSI`, the `Mode` DEC private modes, `OSCHyperlink`, `Delete` and the `C0` byte class.
- Status and input enumerations print as words: `core/scene.Role` uses ARIA role names, `core/scene.SemanticState` joins its flags, and `ContentAvailability`, `RelationKind`, `ActionState`, `core/program.TaskState`, `core/program.DeliveryState`, `core/publication.State`, `core/content.DocumentState`, `core/termenv.Terminal`, `core/input.Transition`, `core/input.MouseAction`, `core/input.Button`, `base.ContentState` and `base.SubmissionState` gain `String` methods. Unknown values name their type and number.
- `core/input.Mouse.Presses` completes `Releases` and `Drags`. `core/text.Class.InWord` is the one rule for whether a cluster belongs to a word; editor word motion and completion triggers use it.
- `core/text.SingleLine` turns every line ending into one space; one-line editing uses it. `core/text.WrapMode.Validate` and `ErrInvalidWrapMode` refuse an unknown wrap mode like the other text enums.
- `base.(*Transcript).Replace` revises retained passive content in place, keeping its identity, position and the reader's place; a selection touching it ends and document content stays with its document. `base.(*Transcript).DiscardBefore` releases the content older than an identity without publishing it, for owners that alone know which content has settled. `base.(*Transcript).RevealBlock` scrolls an item into view as it currently measures. `base.ErrNotRetained` reports an identity the transcript no longer holds. Together they replace rebuilding a transcript to show changed content, which lost identities, the reading position and the selection.
- `kit.Stack`, `kit.Indent` and `kit.Gap` compose passive blocks while keeping their text projection aligned with their drawing, and `kit.Label` projects its text. A composed block copies and searches as it is drawn without each caller offsetting and padding rows by hand.
- `core/scene.Event.Result` answers an event for a handler that only reports consumption: a consumed left press also takes focus and captures the pointer, so the rest of the gesture returns to it. Base controls and the examples use it instead of restating the rule.
- `core/grid.Ground.Light` is the one rule for whether a reported background is light; `kit.Suited` uses it, and an application choosing a syntax or diagram theme no longer restates it.
- `core/keymap.(*Map).Rebind` replaces every sequence of an action in one change, for applying configured shortcuts without leaving defaults live. `core/keymap.(*Map).Continuations` lists the bindings a typed prefix can still complete.
- `core/ansi` owns the session traffic encoders and output models share: the OSC command numbers from `OSCTitle` to `OSCInlineFile` with `OSCPrefix`, the probe and restoration requests `QueryPrimaryAttributes`, `QuerySecondaryAttributes`, `QueryTerminalVersion`, `QueryKeyboard`, `PushKeyboard`, `PopKeyboard`, `PushTitle` and `PopTitle`, and the `DesignateG0` and `DesignateASCII` character-set designations. The PTY screen model recognizes exactly the requests the terminal session sends instead of keeping its own copies.
- `core/text.Line.Tile` repeats a line across a row anchored at column zero, the one rule behind kit rules and dividers and Markdown thematic breaks. `core/text.ProjectedRows` aligns any drawable's text projection with the rows it draws, which kit compositions and Markdown documents share.
- Every base controller with a key map answers `KeysFor(action)` from the map it handles keys with, defaults included, as `base.(*Editor).KeysFor` and `base.(*Form).KeysFor` did: `Completion`, `Confirm`, `Filter`, `List`, `MultiSelect`, `Select`, `Slider`, `Table`, `Tabs`, `Text`, `Transcript`, `Tree` and `Viewport`. A help row reading `Keys()` showed nothing for a controller left on its defaults.
- `uitest/ptytest.(*Transcript).WaitForScreen` waits until the decoded screen shows every token, waiting past a frame that has not finished arriving, instead of a test polling `Screen` on a timer.

### Fixed

- An open dialog's dismiss action and an available select value no longer describe themselves with the refusal reason of their unavailable state.
- Screen and inline canvases share one record of what the terminal cursor shows. A screen re-anchors the cursor after any cell output even when the canvas was invalidated, because the terminal's advance over cells is only estimated.
- Captured content applies one byte-budget rule. A zero-width cluster joining a previous atom is now charged against the bytes already retained, not only against the total budget.
- Resizing a canvas keeps the previous frame's native image regions for erasure explicitly instead of saving and restoring them around a surface reset.
- Terminal progress encodes every state through one rule, and probed foreground and background colours are kept as a `grid.Ground` whose unknown colours stay terminal defaults.
- A multiplexed session no longer starts with the Kitty image protocol because an outer terminal's marker leaked into it: tmux and screen drop image commands they were not configured to pass through. A probe that hears the terminal itself still selects a protocol.
- The iTerm2 release-event workaround and the VS Code WSL keyboard workaround recognize their terminals through the same identity as wheel batching. iTerm2 reached over ssh, which names itself only in `LC_TERMINAL`, now receives the workaround too.
- `kit.Entry` is composed from `Stack`, `Indent`, `Gap` and `Label`, so its measurement, drawing and text projection are one layout. A `kit.Label` projects its display text, without the controls drawing removes.
- A runtime capability that has outlived its program reports `program.ErrStopped` instead of `errors.ErrUnsupported`: `Session.Hand`, `Suspend`, `SetTitle`, `SetProgress`, `Bell`, `Notify` and `ReportDirectory`, and `Images.Transmit` and `Release`, now agree with `Clipboard.Read` and inline publication. `errors.ErrUnsupported` again means only that a running host lacks the capability, so an application releasing resources at shutdown no longer reads it as a terminal limitation.
- A transcript reader scrolled away from the end keeps the text they were reading when content above it changes, not only when the width does. The reading anchor is also read from the retained start: a reader of a publishing transcript no longer jumps to still-retained content above when a published prefix and a reflow land in the same frame.

The extensions that use the new text and clipboard contracts release below and require `ui v0.30.0`; each module resolves its released dependencies.

## [extensions/markdown/v0.30.0] — 2026-11-23

### Added

- `extensions/markdown.Unicode`, `ASCII` and `GlyphsFor` choose Markdown glyphs from the terminal locale like the LaTeX extension does, so an application no longer maps its toolkit glyphs onto Markdown by hand.

### Changed

- Require `ui v0.30.0`. Thematic breaks tile their rule through `core/text.Line.Tile`, and composed blocks align their text projection through `core/text.ProjectedRows`, instead of keeping their own copies of those rules.
- `(*Doc).Len` and `(*Doc).Blocks` panic on a nil receiver, as the ui types do, instead of reading a nil document as empty.

## [extensions/latex/v0.30.0] — 2026-11-23

### Changed

- Require `ui v0.30.0`. Methods of `*Formula` panic on a nil receiver, as the ui types do, instead of reading a nil formula as empty.

## [extensions/mermaid/v0.29.0] — 2026-11-23

### Changed

- Require `ui v0.30.0`. `(*Image).PNG`, `(*Image).Size` and `(*Renderer).Render` panic on a nil receiver, as the ui types do. The official Mermaid CLI package and command names are spelled once; the CLI integration is unchanged.

## [extensions/highlight/v0.27.2] — 2026-11-23

### Changed

- Require `ui v0.30.0`. Highlighting APIs are unchanged.

## [extensions/ssh/v0.29.0] — 2026-11-23

### Breaking API migration

#### extensions/ssh

- Require `ui v0.30.0`. `(*Host).Copy` returns an error instead of a bool, so a refused or oversized copy says why, matching `core/program.CopyHost`.

## [ui/v0.29.0] — 2026-11-12

### Breaking API migration

#### ui

- `base.(*Commands[T]).Add` requires every command name and alias to have one owner. Empty aliases and spellings already owned by another command panic before registration or recency changes. Remove or replace the previous registration to release a spelling before assigning it elsewhere; lookup no longer arbitrates between names and aliases or registration order.
- `core/text.Row` and `core/text.LayoutRow` carry their display projection directly. `core/text.Row.Text` is replaced by `core/text.Row.Content`, a `core/text.Line`; `core/text.Row.Line` becomes `core/text.Row.SourceLine`. `core/text.LayoutConfig.Lines` accepts `[]core/text.Line`, and `core/text.LayoutRow.Text` becomes `core/text.LayoutRow.Content`. `core/text.LayoutRow.Width` is now a method derived from that content. Keep the line projection through rendering, selection, hit testing and search; use `Line.String()` only to serialize text. Explicit `Span.BreakBefore` boundaries retain independent display atoms that cannot be reconstructed from plain bytes. Ordinary style spans keep this field false. Producers return detached row snapshots with `CloneRows` or `Line.Clone`.
- Remove the package-level `core/text.Truncate` and `core/text.Fill` string helpers. Use `text.Of(value, style).Truncate(width, suffix)` or `line.Fill(width)` and draw the returned line. `Line.Display`, `Line.Clusters`, `Line.ColumnOf`, `Line.OffsetAt`, `Line.NextCluster`, `Line.PrevCluster`, `Line.WordAt`, `Line.ByteLen` and `Line.Slice` preserve the same projection instead of flattening and segmenting it again. A cluster reports both source byte endpoints because display filtering can remove bytes.
- `core/text.(*Decoder).Feed` and `core/text.(*Decoder).Flush` return `([]Line, error)`. Handle returned completed lines before the error. Construct a bounded decoder with `NewDecoder(DecoderConfig{MaxLineBytes: ..., MaxLineSpans: ...})`; zero limits remain unbounded. An admission refusal matches `ErrLineLimit`, retains the accepted open prefix, and remains in force until `Reset`. Successful `Flush` transfers its final line once.
- `base.SettingsConfig.Change`, `kit.SettingsConfig.Change`, `base.(*Settings[T]).Change` and `base.(*Settings[T]).SetChange` use `func(context.Context, int, T, keymap.Action) (scene.ActionResult[bool], error)`. Domain acceptance and failure are explicit; the result value only says whether physical input was consumed. Use `Settings.Request` for typed calls and read the latest physical request's `ChangeError` for presentation. Kit delegates row and feedback geometry to its base controller.

The format extensions and examples migrate to the same display-projection contracts. The dependent releases below require `ui v0.29.0`; each module resolves its declared dependencies without `go.work` or local replacements.

### Fixed

- Keyboard paste retains clipboard read failures after the document, caret or selection changes. Edit-location freshness only gates successful reads; it no longer adds a stale-target error to a failed read or hides a provider failure containing that sentinel.
- Prompter preserves reader failures, including bare buffer-full errors and wrapped or joined EOF and buffer-full errors, instead of submitting partial answers or continuing to read after failure. Buffered failures remain visible after an earlier complete answer, and simultaneous answer-budget failures retain both causes.
- Coalesced redraw requests report pacing readiness from their earliest pending deadline. A later request with a longer interval can no longer report a due frame as delayed; writer backpressure still waits for output completion independently.
- Command output failure tests control child exit status instead of racing a second write against pipe closure, while retaining assertions for both the output failure and the requested exit code.
- The run example separates joined error messages within its single status line. Output-limit diagnostics remain visible when Windows reports the child exit before its output failure; validation checks both failure status and the original cause without imposing a platform-specific ordering.
- Changing wheel report batching starts fresh gesture classification without losing fractional row credit. Reports collected under the previous batching policy can no longer spuriously accelerate the first report or keep a batched wheel classified as a touchpad; changing only row distances preserves the current gesture. Zero reports no longer start or prolong a gesture.
- Image and Mermaid examples reserve task completion capacity before starting a terminal upload. A refused task no longer transmits an image or needs an unreserved compensation worker; cancellation after admission still records and releases the accepted resource.
- Transcript click sequences are tied to the presented text mapping, so scrolling or reflow cannot turn a click on different text into a double-click. Repainting the same mapping preserves ordinary double-click selection.
- Directed editor paste uses the same replacement range as editing. Beginning or clearing an empty selection no longer rejects a pending paste when its caret and effective replacement range remain unchanged.
- Forms reject typed-nil fields before changing their relation or revoking a pending submission. Confirmation rejects a typed-nil domain control before subscribing, rather than accepting an absent answer owner or failing inside its callbacks.
- Terminal and SSH input retain an observed read failure when event delivery stops midway through the same batch. Terminal startup handoff and protocol-handler failures preserve the read cause too; only bare EOF is normalized to success. Pump delivery returns its outcome directly instead of storing a parallel failure field.
- A session's first fatal capability failure remains its termination cause until consumed, including when its builder later fails. A later writer failure observed by publication can no longer replace an earlier frame failure; shutdown still reports the writer failure alongside it.
- A session cancelled before Run acquires no terminal or host services and does not invoke its builder. Cancellation still ends normally and consumes the session's single launch.
- PTY test sessions refuse an already cancelled launch with its cause and observe later cancellation through their existing ownership-release signal. Closing no longer retains caller context values or depends on an external cancellation stop hook returning before releasing the terminal and process identity.
- Scene preparation refuses an exhausted layout revision before claiming the paint phase, so recovery leaves observation and shutdown available. Private input, focus and geometry lifetimes use fresh identities; event authority ends with its callback instead of depending on paired counter increments. Atomic editor ranges derive their end from the owned single-line mark rather than silently clipping an impossible cross-line state.
- Scene frame admission consumes writer completion already reported before commit. Input routing and pending capacity no longer wait for a duplicate acknowledgement; the ledger distinguishes an unreported prefix from an explicitly confirmed sequence zero.
- Spoken choices and confirmation use Unicode case folding for exact labels, prefixes and ambiguity detection. Equivalent sigma and long-s forms no longer refuse valid replies or select an ambiguous answer. Select shares the key-binding default resolver, and Settings composes its activation bindings from their existing owner.
- Scopes retain the external cancellation signal needed for admission and release the observation callback on close. Interrupted registration releases reserved capacity; shutdown commits owned cleanup before calling external stop hooks, so reentry, panic and goroutine exit cannot strand that capacity.
- Revoking a task's queued delivery releases its result and callback without waiting for another UI turn. The completed worker outcome remains unchanged.
- Burst repaint coverage controls pacing and interprets visible terminal cells, so valid incremental frames no longer appear to lose the final update merely because unchanged characters were omitted from the wire.
- Command recency admits only the bounded retained prefix, so an evicted command name cannot survive in spare storage after removal from the registry. Settings shares the key-binding owner's default resolution instead of keeping a second implementation.
- Typed and semantic actions, confirmation, search and file-loading examples retain `context.Cause` when cancellation refuses work. Request owners' failure reasons remain visible instead of becoming generic cancellation errors.
- PNG reads settle cancellation together with each read result at the reader boundary. Independent read failures survive concurrent cancellation, bare EOF can still settle as cancellation, and a successful close does not wrap a bare cancellation into a failed task outcome.
- Scroll owns whether a reveal is still pending after frame admission. Shared editor views query that lifetime instead of interpreting a retained command pointer; a peer edit no longer replays a consumed cursor reveal or shifts a settled reader. An aborted candidate still preserves the pending request.
- SSH input preserves the underlying reader error when rejecting an invalid byte count. Joined EOF and channel failures remain observable through `errors.Is` rather than disappearing behind the count diagnostic.
- Unknown `core/link.Kind` and `core/graphics.Protocol` values print `Kind(n)` and `Protocol(n)` diagnostics, keeping malformed metadata distinguishable from a URL or no negotiated graphics capability.
- Tree nodes own their expansion state directly. Visible rows borrow those nodes and public row snapshots remain detached; branch identity allocation, the parallel expansion map and its pruning machinery are removed.
- Delayed input, focus notifications, validation and request feedback use fresh identities rather than wrapping counters. Confirmation, choice and collection revisions refuse exhaustion before mutation, including the complete state of composed trees, filters, tables and completions. Pointer routing uses the same collection revision as semantic row addresses. The unused slider revision and generic scalar wrapper are removed; the local confirmation owner retains its complete answer snapshot directly.
- The prompter reports short writes before consuming an answer, including incomplete validation output. Accepted invalid drafts remain available without consuming the next reply. API-ledger progress reporting also refuses short writes instead of declaring a partial report successful.
- Button callbacks, task cancellation bridges, normalized content formats and transcript metadata no longer retain obsolete constructor data or the backing allocation of a discarded string suffix.
- Text components, decorative rules, Markdown tables and LaTeX layout share `text.Line` geometry. Control filtering, tab stops, truncation, wrapping and suffixes no longer disagree with painted cells. Materialized tab spaces retain their boundary from an independent modifier; row snapshots, transcript identity and search preserve it across reflow.
- `core/input.Chord.Validate` owns legal chord identity. Keymap binding checks it before admitting a change or notifying borrowers, and malformed chords report their actual code, rune and modifiers. `core/scene.ActionState.Validate` similarly owns the accepted state vocabulary for semantic actions, Confirm, Settings and Form boundaries; invalid callback states preserve the original error while reporting `scene.ErrInvalid`.
- Superseding a form attempt cancels the retired request after publishing its replacement, even when publication or a resolver panics or exits its goroutine. Reentrant cancellation cannot retire the replacement attempt. Spoken field replies retain an accepted draft when later validation fails, and the prompter stops on unavailable or superseded replies instead of replaying an answer.
- Clipboard paste and Settings feedback belong to the latest physical request. A late older completion cannot erase a newer failure. Field validation and operation failures appear in visual and semantic projections without creating a second error owner or treating an operation failure as an invalid field value.
- The run example bounds each open decoded output line to 64 KiB and 1,024 style/link spans, cancels an over-limit producer, and drains its already accepted completed prefix. Independent output failures and short writes remain observable when cancellation also kills the command.
- The terminal test screen applies vertical cursor movement within the appropriate scroll region, treats LF, VT and FF consistently, preserves deferred wrap through NUL, BEL, DEL and a tab at the right margin, and rejects unsupported controls explicitly.
- Removing text marks clears the discarded backing-array tail so retired owners are not retained. Redundant narration comments are removed from the reviewed example and extension paths.

## [extensions/highlight/v0.27.1] — 2026-11-12

### Changed

- Require `ui v0.29.0` instead of a development pseudo-version. Highlighting APIs are unchanged; returned lines use the released display-projection contracts.

## [extensions/latex/v0.29.0] — 2026-11-12

### Breaking API migration

#### extensions/latex

- Require `ui v0.29.0`. `Formula.Rows` returns detached `core/text.Row` projections: read `Row.Content`, a `text.Line`, instead of `Row.Text`, and `Row.SourceLine` instead of `Row.Line` when consuming the shared row type. Keep the styled projection through drawing, selection and search; use `Line.String()` only when serializing text.

### Fixed

- Mathematical atoms retain independent display boundaries. Joining graphemes, control filtering and rule filling preserve the columns used by prepared formula geometry.
- Prepared formulas retain their rows and owned alignment/clipping policy instead of the complete parsing appearance. Unused construction glyphs and a short clipping marker no longer retain the caller's backing storage.

## [extensions/markdown/v0.29.0] — 2026-11-12

### Breaking API migration

#### extensions/markdown

- Require `ui v0.29.0`. `Snapshot.Rows` returns detached `core/text.Row` projections: read `Row.Content`, a `text.Line`, instead of `Row.Text`, and `Row.SourceLine` instead of `Row.Line` when consuming the shared row type. Embedded projectors must preserve independent display atoms rather than flattening and reconstructing their rows.

### Fixed

- List items and embedded content return owned row projections, so edits to returned style spans cannot change retained document layout.
- Tables and decorative rules retain styled display atoms through measurement, wrapping, padding and filling. Independent modifiers and materialized tab spaces no longer change columns when adjacent content is composed.

## [extensions/mermaid/v0.28.1] — 2026-11-12

### Changed

- Require `ui v0.29.0` instead of a development pseudo-version. Rendering APIs and the official Mermaid CLI integration are unchanged.

## [extensions/ssh/v0.28.1] — 2026-11-12

### Changed

- Require `ui v0.29.0` instead of a development pseudo-version. Session APIs are unchanged.

### Fixed

- Input delivery preserves an observed reader failure when the same event batch is interrupted. Only bare EOF ends input successfully.
- Invalid reader byte counts retain the underlying reader error, including wrapped or joined EOF and channel failures.

## [ui/v0.28.0] — 2026-11-10

### Breaking API migration

#### ui

- `kit.Panel` resolves its palette like every live skin: set `kit.PanelConfig.Theme` or `Scope` (and optionally `Appearance`) instead of `Box.Theme`, which `NewPanel` and `SetBox` now refuse. An application theme change restyles the frame together with its content. `kit.Box.Bare` is removed; a box with neither glyphs nor a border has no frame.
- `kit.Help.Keys` is a `kit.KeyBindings` interface; `*keymap.Map` still satisfies it. Use `kit.KeysFunc(controller.KeysFor)` with the new `base.(*Editor).KeysFor` and `base.(*Form).KeysFor` to show the bindings a controller actually uses, including its defaults.
- Construct `kit.Composer` with `kit.NewComposer`; the zero value is no longer assembled lazily by `Element` or `Controller`. `ComposerConfig.Glyphs`, `Composer.Glyphs` and `SetGlyphs` supply the placeholder ellipsis.
- Remove `automation.ErrStopped`. `Driver.Wait` reports a stopped owner with the owner's own refusal, the same error `Observe` and `Invoke` return, whenever the stop is observed.
- Rename `core/input.Advance` to `WheelAccumulator`, with `SetWheel` and `Accumulate` replacing `Wheel` and `Rows`.
- `core/input.Validate` refuses control characters as a key's `Rune`, `ShiftedRune` or `BaseRune`; no key reports one. `ParseChord` and `UnmarshalText` refuse them and any function-key spelling `String` never writes, such as `f+1` or `f01`, and `MarshalText` refuses chords that would not round-trip.
- Rename `core/graphics.Placement` to `Persistence`. `Sixel.Supports(Printed)` reports false because nothing in the package encodes Sixel. `graphics.Inline` writes `auto` for a zero box dimension, as `ImagePlacement.Paint` already treats zero.
- `core/term.Config.Modes` returns `(Modes, error)`, and `Config.Validate` refuses a configuration no session can honour. Both local and SSH terminals validate before acquiring anything.
- `base.(*Editor).Replace` takes the line explicitly: `Replace(token.Line, token.Start, token.End, value)`. A range read from one line can no longer edit the line the cursor has since moved to.
- `base.MultiSelectConfig.Limit` sets the choice limit before `Initial`, which must respect it. Interactive paths refuse a count beyond the limit; `SetTaken` and `SetLimit` keep the earliest choices.
- Remove `base.(*Selection).ContentChanged` and `base.(*Selection).DiscardBefore`. A selection is reached only through its transcript, which owns the content identities and is the only one that retires them.
- `base.TextProjector` moves to `core/text.Projector`, beside the `text.Row` it produces, so format extensions name the same contract without depending on `base`.
- `core/ansi.Piece.Family` names a `String` piece's command family; `Piece.Final` is now zero for string pieces instead of holding their introducer. Compare `piece.Family == ansi.OSC` where code compared `piece.Final == ']'`.
- `core/text.Mark` is generic over the caller's `Kind` label, and `core/text.Edit.Shift` over the marks it moves: write `text.Mark[MyKind]` (or `text.Mark[struct{}]` when nothing labels a mark). A label keeps its type through every edit instead of passing through `int`.
- Add `core/scene.MeasureRows`, `core/text.NormalizeLineEndings` and `base.SpokenField`, the contract `kit.Prompter` drives.
- Remove the forwarding accessors `base.(*Transcript).Width`, `base.(*Transcript).Height`, `base.(*Transcript).StartRow`, `base.(*Transcript).EndRow`, `base.(*Transcript).Extent`, `base.(*Transcript).At` and `base.(*Transcript).Rows`; read them from `Transcript.Layout()`. `base.(*Transcript).Visible` moves to `base.TranscriptLayout.Visible`.
- Replace the writable component fields listed below with methods: read `Field()` and update through `SetField(value)`, or supply the existing configuration field during construction. Mutations validate before retention, obey the scene mutation gate, invalidate presentation and semantic observations, and notify subscribers. Keys borrowed from a shared map participate in the same gate and notification lifetime. Mutable glyph and hint slices are copied at admission and observation, so a returned configuration cannot bypass its owner.
- `base.Completion.CurrentToken` is now a domain query returning `(Token, bool)`; install its provider with `SetCurrentToken`. `base.NewCompletion`, `base.NewList`, `base.NewFilter`, `base.NewSettings`, `base.NewSticky` and `base.NewTable` accept explicit configuration values. A zero-value owner remains useful. Negative row limits, gaps, label widths and indentation fail at configuration admission; zero retains its documented meaning.
- Remove writable `core/keymap.Map.Timeout` and `core/keymap.Map.Resolve`. Use `Timeout`/`SetTimeout` and `Resolver`/`SetResolver`. A policy change advances the same map revision as binding changes. `Subscribe` returns a consumer-owned handle; close it on rebinding or release. Checks run before commit, every consumer publishes its projection before notifications, and a rejected check leaves the shared map unchanged. Mutation or subscription during checks panics with `ErrChecking`, and during publication with `ErrPublishing`; notification callbacks may reenter. `Matcher.ResetStale` revokes only matching against an obsolete map revision, preserving a new sequence started during another consumer's notification.
- Rename `core/grid.CursorDefault` to `core/grid.CursorReset`. The zero style explicitly requests DECSCUSR reset, whose meaning is terminal-specific; it does not promise the user's preferred or pre-session shape. Local startup probing records a valid DECRQSS cursor-style reply and uses that same restoration target for close and handover. `core/term.Config.RestoreCursor` supplies the target when probing is disabled or unsupported, including remote transports. Invalid restoration shapes are rejected before acquiring a local or SSH terminal.
- Synthetic and transport input share `core/input.Validate`. Invalid event shapes, enum values, modifiers, scalar values or text are rejected at scene/program admission; an invalid key transition cannot execute an action. Handle `core/input.ErrInvalidEvent` or the program's `ErrInvalidInput` result at the corresponding boundary. Legal synthetic negative pointer coordinates, zero-value keys and unrecognized nonnegative keyboard feature bits remain representable.

The `examples` and `extensions/ssh` modules now declare the updated UI dependency, including the owner methods and `RestoreCursor`, so their declared dependency graphs build without workspace replacements.

| Component owner | Fields replaced by owner methods |
| --- | --- |
| `base.Completion` | `base.Completion.Accept`, `base.Completion.Look`, `base.Completion.CurrentToken`, `base.Completion.Renderer`, `base.Completion.MaxRows`, `base.Completion.Keys` |
| `base.Confirm` | `base.Confirm.Label`, `base.Confirm.Yes`, `base.Confirm.No`, `base.Confirm.Keys` |
| `base.Editor` | `base.Editor.Gutter`, `base.Editor.CursorStyle`, `base.Editor.Placeholder`, `base.Editor.Look`, `base.Editor.Keys`, `base.Editor.Clipboard`, `base.Editor.MaxRows` |
| `base.Filter` | `base.Filter.Row`, `base.Filter.Keys` |
| `base.Form` | `base.Form.Keys`, `base.Form.Gap` |
| `base.List` | `base.List.Row`, `base.List.Keys`, `base.List.Wrap` |
| `base.MultiSelect` | `base.MultiSelect.Rows`, `base.MultiSelect.Keys`, `base.MultiSelect.Row`, `base.MultiSelect.Label` |
| `base.Select` | `base.Select.Label`, `base.Select.Rows`, `base.Select.Keys`, `base.Select.Row` |
| `base.Settings` | `base.Settings.Change`, `base.Settings.EditKeys` |
| `base.Slider` | `base.Slider.Keys` |
| `base.Sticky` | `base.Sticky.MinHeight`, `base.Sticky.Gap` |
| `base.Table` | `base.Table.Row`, `base.Table.Keys`, `base.Table.Wrap` |
| `base.Tabs` | `base.Tabs.Keys`, `base.Tabs.NoWrap` |
| `base.Text` | `base.Text.Keys`, `base.Text.Clipboard`, `base.Text.Gutter`, `base.Text.CursorStyle`, `base.Text.Label`, `base.Text.Placeholder` |
| `base.Tree` | `base.Tree.Row`, `base.Tree.Keys` |
| `base.Viewport` | `base.Viewport.Keys` |
| `kit.Composer` | `kit.Composer.Hints`, `kit.Composer.Prompt` |
| `kit.Dialog` | `kit.Dialog.Where` |
| `kit.Form` | `kit.Form.Glyphs` |
| `kit.Panel` | `kit.Panel.Box` |
| `kit.Settings` | `kit.Settings.Glyphs`, `kit.Settings.Label`, `kit.Settings.Value`, `kit.Settings.ValueWidth` |
| `kit.Slider` | `kit.Slider.Glyphs`, `kit.Slider.Format` |
| `kit.Transcript` | `kit.Transcript.Glyphs` |
| `kit.Tree` | `kit.Tree.Indent`, `kit.Tree.Text`, `kit.Tree.Glyphs` |

- `core/input.NewParser` and `core/input.NewStream` panic for an unknown keyboard dialect; `NewStream` also rejects negative Escape grace. Zero grace still selects `DefaultEscapeTimeout`. Validate external settings with `KeyboardDialect.Validate` or `StreamConfig.Validate` and handle `ErrInvalidKeyboardDialect` or `ErrInvalidEscapeGrace` before construction.
- `core/term.Terminal.SetProgress` and `core/program.Session.SetProgress` return `core/term.ErrInvalidProgressState` for unknown states, before changing accepted progress or calling a custom `ProgressHost`. Use `ProgressState.Validate` at external configuration boundaries. Legal percentage clamping and explicit `ProgressNone` clearing remain unchanged.
- Unknown `core/layout.Axis`, `Align` and `Anchor` values now panic at layout, measurement and component admission boundaries. Their `Validate` methods return the corresponding `ErrInvalidAxis`, `ErrInvalidAlign` or `ErrInvalidAnchor`. A complete flow slot set, box title/footer or table column set is checked before measurement callbacks or painting; invalid values no longer imply down, start or bottom-right placement.
- `core/diff.Kind.String` and `Script.Same`, `String` and `Hunks` panic for an unknown line kind. Check externally assembled values with `Kind.Validate` or `Script.Validate` and handle `ErrInvalidKind`. `kit.NewDiff` and `Diff.SetHunks` validate every candidate hunk before retaining it; a rejected replacement preserves the previous hunks and layout.
- `core/grid.View.PlaceCursor` panics for an unknown `CursorShape`, including on clipped and offscreen views, before changing the frame cursor. `CursorShape.Validate` reports `ErrInvalidCursorShape`. Explicit `CursorReset` still ignores blink; unknown shapes no longer select that default.
- `core/text.Layout` position and range operations panic for an unknown `Affinity`, even on nil or empty layouts. `base.Selection` rejects such endpoints before changing anchors or gesture state, and `TranscriptLayout.Caret` rejects them before checking projection freshness. Use `Affinity.Validate` and handle `ErrInvalidAffinity`; line, byte and grapheme clamping for legal affinities remains unchanged.
- Remove `kit.Ask`. Construct one `kit.Prompter` with `kit.NewPrompter(kit.PrompterConfig{Input: in, Output: out})` and reuse its `Ask` method for successive forms on that input. The session owns read-ahead; fields still own answers and validation. `MaxAnswerBytes` is an explicit transport budget excluding the line ending, with zero meaning unlimited. An overlong answer is drained before `kit.ErrAnswerTooLong`, so the next call starts at the next answer. Input and output are borrowed, and calls must be serial.
- `core/clipboard.(*Channel).Answer` and `core/clipboard.(*Channel).Reject` now require `(params, started, completed)` and `(prefix, started, completed)`. Record both observations at the transport boundary: the first byte must follow query admission, and the final byte must meet the response deadline. Use `core/input.Stream` to retain these origins across arbitrary read boundaries; substituting decode time would authorize an old reply for a new query.
- `core/input.Key.At` and `core/input.Mouse.At` now identify the protocol unit's first observed byte. Completion, queueing, Escape expiry and Windows surrogate assembly preserve that origin. `core/input.Parser.Flush` and `core/input.Stream.Flush` discard incomplete control strings at EOF instead of allowing them to continue in a later stream; use `Expire` for a live stream's Escape ambiguity.
- `core/text.Line` now segments the filtered display before measuring, drawing, wrapping, truncating, styling or mapping source coordinates. When filtering joins source graphemes, the first retained byte owns the whole display atom's appearance. `core/text.ColumnOf` maps an offset inside such an atom after the atom. A leading standalone zero-width cluster cannot change a canvas cell outside the line; use the lower-level `core/grid.View.Text` only when cross-call joining is intended.
- Use `uitest.Host.Pointer` for synthetic clicks against acknowledged output and leave `Mouse.At` zero. `uitest.Host.Send` remains physical input with strict arrival-time evidence. A `core/program.PointerSource` binds `core/scene.Root.CapturePresentedInput` for one input-session lifetime, using the completed prefix from the same writer; `core/term.Writer.WrittenNow` supplies that current observation. This explicit admission path needs no clock advance and retains its original geometry while queued.
- A pending preparation can now settle its repaint callback with `core/program.ErrRepaintBackpressure` when bounded input cannot advance. Handle this refusal independently of `ErrStopped`: the program resumes the admitted input prefix, which can then reveal EOF or a source failure. Increasing capacity or adding a timeout is not required for progress.
- Remove writable `base.Select.Same` and `base.MultiSelect.Same`. Construct nonempty choice fields with `base.NewSelect` or `base.NewMultiSelect` and their existing `Config.Same` identity relation; that relation stays fixed for the field's lifetime. A zero-value field remains empty and cannot install nonempty options. Option payloads are shallow values: keep referenced domain data immutable while installed and publish replacements through `SetOptions`.
- Replace writable `base.Text.Check`, `base.Select.Check`, `base.MultiSelect.Check` and `base.Confirm.Check` with the corresponding `SetCheck` method. Initial construction still accepts `Config.Check`; passing nil to `SetCheck` removes the rule. Every installation revokes previous validation receipts, including reinstalling the same callback. Call the field's `InvalidateValidation` before publishing changes to a rule's captured domain dependencies; this revokes validation without changing the answer revision or running the check.
- `base.TokenAt` now returns no token for invalid UTF-8, out-of-range cursors or coordinates that split a grapheme. It no longer clamps the cursor. Trigger prefixes, query endpoints and replacement endpoints must all preserve complete text boundaries. One segmentation pass supplies each call's boundary evidence, so rejected prefixes do not repeatedly rescan earlier graphemes.
- `core/program.FrameWriter` and `core/term.FrameSink` now require `core/program.FrameWriter.WrittenAt` and `core/term.FrameSink.WrittenAt`, with signature `WrittenAt(time.Time) (uint64, bool)`. Implement it from the transport's bounded write-start/completion history, using the same process clock as input timestamps. Uncertain, expired, future and partially written intervals must return false. `core/term.Writer` supplies this evidence directly; an owner-observed notification time is not a substitute.
- `core/scene.(*Root).CaptureInput` now requires the writer's concurrent-safe `WrittenAt` callback. Physical input must use this path. `core/scene.(*Root).Handle` explicitly injects synthetic owner-side input against the currently written geometry. Remove `core/scene.RootConfig.Now`; scene admission no longer invents a transport completion time, and synthetic tests use `Handle` or explicit transport evidence.
- Invalid `core/grid.Depth` values now fail `core/program.Config.Validate` and panic before mutation or encoding in `core/grid.(*Screen).SetDepth`, `core/grid.(*Inline).SetDepth` and `core/grid.EncodeRow`. Use `core/grid.Depth.Validate` and handle `core/grid.ErrInvalidDepth` at configuration boundaries instead of relying on an unknown value behaving like truecolor.
- Editor selection extension uses the explicit `base.ExtendLeft`, `base.ExtendRight`, `base.ExtendUp`, `base.ExtendDown`, `base.ExtendWordLeft`, `base.ExtendWordRight`, `base.ExtendLineStart` and `base.ExtendLineEnd` actions. Custom key maps must bind the desired extension actions; Shift is no longer stripped before matching. Dialog traversal likewise comes from `base.DefaultDialogKeys` and its focus actions, so replacement bindings and multi-key sequences have the same authority as defaults.
- `core/grid.NewInline`, `NativeTarget.Inline` and `(*Inline).Resize` now require the terminal's actual viewport dimensions; draw fewer rows to shrink the live block. `Prepare` and `PrepareFinish` reject dimensions that fail `ValidateTerminalSize`. Inline requires automatic wrapping and either cursor-line-preserving resize reflow or no reflow. A `Painter.Paint` used in an inline frame must preserve its existing soft-wrap boundaries as well as cursor and modes. Height-shrunk prefixes already in scrollback remain outside the renderer's cleanup authority.
- `kit.Glyphs.BarFull`, `kit.Glyphs.BarEmpty`, `kit.Glyphs.SliderTrack`, `kit.Glyphs.SliderThumb`, `kit.Glyphs.ScrollTrack` and `kit.Glyphs.ScrollThumb` now use `kit.CellGlyph`; `kit.Glyphs.BarSteps` and `kit.Glyphs.Sparkline` use `[]kit.CellGlyph`. Construct custom marks with `kit.NewCellGlyph` and handle `kit.ErrInvalidCellGlyph`. A nonempty mark must be one printable grapheme occupying one column; zero omits it. Read its text with `CellGlyph.String`. Built-in glyph sets already satisfy this contract.
- `kit.Border.Top`, `kit.Border.Bottom`, `kit.Border.Left`, `kit.Border.Right`, `kit.Border.TopLeft`, `kit.Border.TopRight`, `kit.Border.BottomLeft` and `kit.Border.BottomRight` now use `kit.CellGlyph`. Validate custom marks with `kit.NewCellGlyph` before constructing the border. Empty marks remain valid; wide, combining-only and multi-grapheme marks cannot occupy a one-cell edge.
- `kit.Glyphs.Horizontal`, `kit.Glyphs.Vertical`, `kit.Glyphs.TopLeft`, `kit.Glyphs.TopRight`, `kit.Glyphs.BottomLeft`, `kit.Glyphs.BottomRight`, `kit.Glyphs.RoundTopLeft`, `kit.Glyphs.RoundTopRight`, `kit.Glyphs.RoundBottomLeft` and `kit.Glyphs.RoundBottomRight` now use `kit.CellGlyph`. Use `CellGlyph.String` when projecting a mark into text. Customize `kit.Glyphs.Rule` for repeated divider patterns in Tabs, Transcript and Markdown looks; it accepts multi-column patterns independently of border geometry. Unicode and ASCII sets initialize both policies explicitly.
- `automation.NewDriver` now returns `(*Driver, error)`. Handle `automation.ErrInvalid` when the session, its scene or its automation owner is absent, including typed nil values. Invalid construction no longer returns a driver that fails only at its first observation.
- Remove `kit.Composer.MaxRows` field access and keyed literals. Use `kit.ComposerConfig.MaxRows` at construction and `composer.Controller().SetMaxRows(value)` for later changes. The retained Editor is the sole owner of the limit; setting its limit to zero after initialization now removes the cap instead of competing with a second Composer limit.
- `base.(*Transcript).SetMatches` returns `base.ErrInvalidMatches` for unordered or out-of-range rows, empty row spans, negative cell ranges and overflowing cell endpoints. Handle the admission error: the owner validates the complete candidate before publishing it. Rejected results leave the previous search state unchanged; overlapping matches and zero-width spans remain valid.
- `base.(*Sticky).SetBlocks` and `Add` panic before mutation when block identities are zero, duplicated or out of order. An appended batch must follow the current last identity. Supply strictly increasing identities; the owner does not sort or silently accept invalid input.

### Changed

- Run, review and status state in the agent example belong to the run that owns them: its task, clock, start time and live status live on one `agentRun` with an explicit streaming/finishing phase, and the review request settles once. The example is split by responsibility.
- `publication.Publisher` keeps one explicit admission phase with one refusal cause instead of two nullable errors with a precedence rule. `term.Writer` admission is likewise one state (admitting, handed over, sealed).
- The keymap matcher keeps its partially typed sequence as one value. Re-binding an identical binding changes nothing and notifies no one.
- One owner each for: "nil keymap means defaults" in base controllers, non-negative counts in base constructors and setters, the geometry currency rule in scene, the theme role list in kit, glyph replacement in kit skins, selected-row styling in kit lists, wheel profiles, and the line-ending rule across editors and formats.
- Live component configuration has one owner. Text delegates editor policy to its retained Editor, Table and Filter delegate list policy to their retained List, and agent/streaming examples resolve commands and help from their current Editor keymap. Picker commands match full semantic key actions, including modifiers and alternate key identities.
- ANSI cursor controls and Kitty graphics field/action vocabulary are encoded by their protocol owners. EOF, Escape expiry and newly available input are separate parser transitions.
- Control-string boundaries belong to `core/ansi.StringFamily.Step`. Complete, incremental, retained and oversized parsing share its family-specific termination and cancellation rules. Retention pressure does not give a recognized protocol payload keyboard authority.
- `base.TranscriptPublisher.Subscribe` explicitly inherits `core/publication.Publisher.Subscribe`'s deferred owner-turn notification contract. Notifications run after the consumer has transferred capture responsibility and settled the receipt, while synchronous notification from admission or settlement is invalid. The standard publisher already follows this contract.
- Choice field revisions identify the complete answer snapshot independently of identity matching. Selecting a different single-choice option or replacing options that supply an answer advances the revision conservatively, even when identities match. Multi-choice cursor movement and an unchanged canonical chosen set do not create answer changes. Validation and submission receipts cannot certify a replacement payload through identity equality alone.
- The render-effect gate classifies `core/grid.Inline.Finish` and `core/program.Dispatcher.Dispatch` alongside their existing output and dispatch operations. A source-derived check requires effect declarations for exported grid methods that accept an external `io.Writer`; borrowed frame painting remains pure.
- `Runtime.SetFramePreparation` composes an owner-side readiness check that does not block with scoped background preparation. Its `func(width, height int) (bool, error)` returns `(false, nil)` to wait, `(true, nil)` to draw, and an error to terminate `Run`. `Runtime.Size` reads the compositor's current canvas. A cold width retains the requested frame without polling; a repaint request acknowledges success only after the ready frame is written. Input EOF settles a waiting repaint with `ErrStopped` and zero dimensions, then drains the already admitted input prefix before returning the source result. Shutdown never restarts cancelled preparation. When preparation is pending and the view has pending permanent captures, shutdown replaces the old live block with those captures in FIFO order; otherwise it finishes the previously admitted live block. The pending-capture path discards transient live UI so a retired item is not printed twice.
- The streaming and agent examples share `examples/internal/docprep`: at most one renderer executes, pending snapshots of one document coalesce, and EOF remains an ordered preparation request. Source parsing, Markdown width layout and text projection run before UI measurement. `markdown.Snapshot` owns immutable syntax and a bounded derived layout cache; an immutable `PreparedLayout` pins a prepared width for capture. Neither the preparation queue nor the renderer publishes scene geometry.
- Transcript reuses its last committed layout and text mapping for the same transcript revision and width. Changed content and resized candidates invalidate that projection; aborted frames cannot install a cache, and retirement releases the existing projection's content references.
- `TranscriptConfig.PublishPartial` also permits retiring a failed final preparation with no body. The publisher admits its empty capture in order without writing bytes; the original failure remains on the item. A failed prefix can no longer strand later diagnostics and replies when partial publication is enabled.
- `scripts/tools.sh` owns Go tool versions for CI installation and release admission. Release checks verify each executable's Go package, module version and absence of replacements. Contributor documentation consumes these commands instead of copying the pins.
- Screen diff/full frame sequences now run through the pinned independent xterm model as well as a separately specified cell model. The gate covers style and hyperlink transitions, wide and combining characters, resizing, cursor state and scroll margins, including deterministic seeded sequences.
- The agent example exposes `/plan <fast|careful>` and names the corresponding state `planningMode`. This controls the optional inspection step, not a model provider; `/model` is removed.
- Component tests share one explicit scene scope. Each test, fuzz sample and example owns and closes its roots and identity cache; no package-global registry retains earlier widget graphs.
- `base.Submission` documents an observation-time snapshot: `Current` compares submitted revisions with the form draft at that observation.
- The run example interprets `EDITOR` as a native shell command, including its arguments. Quote executable paths containing spaces using the host's `sh` or `cmd.exe` syntax. The temporary filename is carried separately, and the existing empty-value default remains `vi`; unquoted whole-path guessing is not retained.
- Transcript search results, their source identity and current selection belong to one private search aggregate. Its prefix-end index is derived only from an accepted result snapshot, so overlapping matches can be queried without a second source of truth.
- Program frame composition and final output now live together in `core/program/compositor.go`; runtime state and ownership stay unchanged. Private forwarding aliases with no additional contract were removed from program and text paths.
- Emoji variation bases are generated offline from the pinned Unicode 17 source data that matches the width dependency. The generated table has no independent editing path; its provenance, license and source-to-table equivalence are checked in the repository.
- `core/grid.Color` can be a palette entry: `grid.PaletteColor(index)` and `Color.Palette()`. A palette entry crosses the wire as its index at every depth that has it, so the terminal's theme decides how it looks; `Color.RGB` reports xterm's estimate of it. `core/text.Decoder` reads named (`31`, `91`) and indexed (`38;5;n`) colours as palette entries, so a command's coloured output keeps the user's terminal colours instead of xterm's defaults.
- `Select` and `MultiSelect` share one choice list for label, rows, keys, row painter, measurement and focus; a negative `Rows` now reports `choice Rows`. A Confirm without a domain control owns its answer through the same `ConfirmControl` protocol a domain owner implements.

### Fixed

- Closing a terminal restores cooked mode last, after the leave sequence and writer drain, so a keystroke during shutdown can neither raise a signal nor echo into a display still in session modes. A failed reacquisition after a handover seals the writer with that failure instead of leaving it reporting a handover in progress. The writer takes the byte stream only after the startup probe has finished writing to it.
- Windows consoles without `TERM` default to truecolor, which the virtual terminal processing enabled at startup interprets.
- `ESC O` followed by a byte that cannot end SS3 is Alt+O and the byte is read again; legacy `ESC O <modifier> <final>` decodes. A sequence split by the transport across the Escape wait is discarded through its final byte instead of being replayed as keys. Two Escapes before a CSI or SS3 sequence are Alt with that key. Modified numbered keys that rxvt ends with `$`, `^` or `@` decode.
- Focusing into a modal that opens by enabling itself records the original opener, so closing it restores focus there. A changed action or invalidating task always settles modal layers. Ending a gesture waits for a frame already prepared. A pointer a modal blocks reaches the modal through hover, Preview and Handle. Capturing implies consumption. `Event.CurrentLayout` agrees with `Read` for keys. Observations refuse uninterpretable semantic values, and an unavailable action says whether its target is disabled or outside the active modal.
- A quoted sentence no longer hides the rooted path inside it from link detection, and a URL inside a quoted sentence leaves the sentence's final period. One-sided diff hunks report their real line positions.
- `text.Truncate` expands tabs, so labels drawn with `View.Text` keep their alignment. Wrapping keeps leading indentation instead of hiding it in an unjoined row's gap. `View.Text` reports the same advance whether or not the joined atom is clipped.
- A superseded pending form submission is cancelled through `FormConfig.Cancel`. A numeric label said exactly chooses that label; a numeral that names one choice by number and another by label is refused. A multi-choice label may contain a comma. An empty table keeps the sort it is given. Button and Confirm failures from keys or pointer appear in their semantics.
- A handled no-op edit ends the typing run however the key was encoded, and any edit ends a pointer drag. An edit in one view no longer scrolls another view that has scrolled away.
- Validation attempts revoke and publish old receipts before calling external validators. Panic, goroutine exit, a rejected reply and reentrant no-op feedback cannot leave a form presenting a revoked error or result. A rejected cancellation does not advance the feedback authority of the active request.
- Shared keymap mutations check every mounted borrower before committing, then notify all borrowers even when a callback panics or exits. A notification from an old subscription cannot reset a matcher installed by a reentrant replacement, and delayed delivery cannot erase a sequence already started against the committed map. Every consumer publishes its scene revision before resolver cancellation can observe or prepare another scene.
- CAN/SUB cancels every supported control-string family, including oversized rejected strings. Rejected CSI input remains quarantined until its real boundary or EOF; Escape expiry cannot promote its remaining payload into keys.
- Terminal startup reports query-write, short-write and deadline failures. Failed startup joins all workers, restores raw mode and rejects subsequent frame admission. Missing capability replies remain an ordinary unsupported/unknown result.
- Transcript revision exhaustion is checked before changing retained state, leaving the previous snapshot intact on refusal.
- Editor clipboard regression fixtures use controlled virtual receipt times, and queued pointer fixtures use acknowledged presentation capture. They no longer depend on host clock resolution, while physical input still requires strictly later arrival evidence. The stale-list-hit regression asserts that capture succeeded before replacing the collection, so an empty capture cannot make the test pass.
- Dialog placement is resolved before painting its backdrop. An invalid replacement anchor cannot tint a candidate surface before rejection, and the resolved rectangle is reused for staging.
- Bounded input and a repaint awaiting preparation cannot deadlock each other. The reader alone owns byte credits and reports current pressure through an owner-requested handshake; already returned credits cannot leave a stale refusal. Physical events, synthetic pointer captures and repaint requests retain one FIFO.
- `Runtime.Size` remains the live canvas size during final inline preparation and painting, then becomes zero after shutdown. Closing task admission no longer prematurely erases geometry needed by final output. Reader settlement is consumed once during shutdown, including pointer-binding cleanup that panics or exits its goroutine; transport cleanup cannot suppress an otherwise valid final inline frame.
- Presenter draw history and scheduled readiness use explicit absence, so a valid zero-time draw or deadline is not confused with an uninitialized presenter. Failed draws and backward clock movement retain the same scheduling rules.
- DCS, APC, PM and SOS bodies do not end at BEL; DCS CAN and SUB cancel the current string. An oversized control string whose ST terminator spans reads cannot leak Escape or backslash keys across an Escape timeout.
- Text filtering preserves one display atom, width, style and hyperlink across direct drawing and derived lines, including joined regional indicators. Standalone modifiers cannot widen or restyle unrelated cells to the left of a line or in an unpainted tab gap.
- Form prompting retains buffered answers between forms, accepts answers beyond the former implicit scanner limit, and never submits partial data after a non-EOF input failure. Output failures do not consume an answer, and field callbacks cannot reenter the same prompting session.
- Documentation base, sitemap root and favicon URL derive from one site-base value.
- Equal timestamps cannot prove input order at writer creation, write boundaries or scene layout admission. `WrittenAt` reports uncertain evidence, and `CaptureInput` retains no hit map instead of falling back to older geometry. Clipboard `Answer` and `Reject` likewise require reception strictly after query admission; ambiguous replies cannot settle delivery or release the outstanding wire slot. Deterministic tests distinguish equal and strictly later instants without relying on host clock precision.
- Go tool verification resolves the executable selected by the shell to its native Windows path before reading build metadata. An omitted `.exe` suffix is restored only when file identity proves it is the selected executable; unrelated adjacent files cannot replace it. Installation checks also cover paths containing spaces.
- The form and state examples resolve exit shortcuts through their key maps. Alternate-layout Ctrl-C works, while releases and extra modifiers cannot accidentally exit a session.
- Mouse input is associated with actual writer completion evidence even when completion notifications are delayed or coalesced. Missing history and admission/write ambiguity refuse coordinates instead of activating a target in another frame.
- Repaint reply callbacks use the normal owner mutation and frame scheduling postcondition. A callback that invalidates an element schedules its resulting frame even when the reply has no invalidation return value.
- Zero-distance scrolling preserves pending reveal and follow intent, including fractional wheel events that have not accumulated a row.
- Agent completion waits for final preparation and reports final renderer failure; a cancelled or superseded preparation cannot announce success. Clearing a conversation cannot admit a second parser while a noncooperative predecessor is still running.
- Bare host, IP and IDNA link labels use the same canonical destination comparison as explicit URLs. Misleading address text exposes its real target without a concealed hyperlink.
- The dashboard stops its timer after work and history samples settle, and avoids rewriting identical list state. Example help is projected from the same action bindings used by keyboard and mouse behavior.
- Image input checks cancellation, admits only bounded regular files, rejects special files and symbolic links before blocking reads, and shares file-open policy with the files example.
- An oversized, completely terminated OSC reply emits bounded `core/input.OSCRejection` evidence. `core/clipboard.(*Channel).Reject` matches and settles it through the same owner as `Answer`, releasing an answered query's wire slot while preserving cancellation, deadline, selection and receive-time rules. Partial or abandoned frames cannot release a pending query.
- File links consume complete decimal line and column tokens before range validation. Leading zeros preserve the complete value; zero or overflowing positions are omitted instead of becoming a different location through prefix truncation.
- Release checks run in a temporary checkout of the exact commit selected for the tag. Editing the caller's working tree cannot change the checked candidate, and gate mutations abort before tag creation. Success and failure both remove the temporary checkout.
- Inline painting establishes one cursor-containing soft-wrap group before writing independent row atoms. On supported terminal reflow policies, narrowing no longer leaves an old live prefix above the replacement. Diffs preserve the group, finish restores hard boundaries, and aborted or over-budget output does not advance the accepted anchor. A pinned xterm regression runs actual resize behavior in CI.
- The run example accepts editor commands such as `code --wait` without looking for an executable whose name includes the arguments. Unix and Windows command interpreters own their respective quoting rules, while filenames remain independent arguments and process failures retain their exit status.
- `core/text.Line.WithSuffix` owns bounded composition for `Truncate` and capped `kit.Paragraph` rows. Suffixes keep an independent grapheme boundary and never inherit a source hyperlink; variation selectors, enclosing key cap sequences, regional indicators and tabs cannot widen the result beyond its budget. A joining-only suffix survives without a source prefix.
- The composer example dispatches submission, history and exit through the editor's actual keymap. Modified Enter cannot accidentally submit, and replacing bindings updates both behavior and help without a second raw-key switch.
- Editor atomic elements and repeated masks test the actual joining byte boundary through `core/text.IsClusterBoundary`. Regional indicators can change their pairing without changing the total grapheme count; such a join now inserts the existing element separator or rejects the mask before changing document state.
- Cell-based progress bars, bar charts, sliders, scrollbars and sparkline charts cannot accept wide or zero-width nonempty glyphs that overwrite adjacent cells or erase their entire display. Their shared `CellGlyph` admission boundary owns this geometry constraint.
- `core/input.Parser` retains exclusive ownership of an X10 mouse payload after its introducer is recognized. A pause between payload bytes no longer lets an Escape deadline reinterpret them as keyboard input; an incomplete report at EOF is discarded.
- `core/grid.ClusterWidth` requires a valid, adjacent Unicode emoji variation base before a selector can widen it. Ordinary text followed by VARIATION SELECTOR-16 stays at its original width, and spacing kana marks add their own columns after emoji presentation is resolved.
- `base.(*Transcript).MatchesIn` includes earlier long matches that overlap a viewport even when intervening matches end before it. The returned contiguous range preserves the original result indices used to highlight the current match.
- `base.Dialog` traverses focus only for a Tab or Shift+Tab going down. On terminals that report key events, a release that reaches the dialog after a field's keymap consumed the press no longer moves focus a second time.
- `core/grid.ClusterWidth` measures an emoji presentation sequence, a text-default symbol followed by VARIATION SELECTOR-16 such as `⚠️`, `❤️` or `#️⃣`, as two columns. iTerm2, Kitty, WezTerm, Ghostty, Windows Terminal, VS Code and tmux draw these sequences two columns wide, so a one-column measurement shifted the rest of the line and left stale cells on repaint. Text presentation (`⚠︎`) and ambiguous-width characters keep one column. Layouts containing such sequences change width.
- `core/text` no longer lets a removed control join the clusters on either side of it. A variation selector stranded by a dropped newline used to attach to the symbol before the newline in wrapped, truncated and drawn text.
- `core/input.Parser` decodes X10-encoded mouse reports (`CSI M Cb Cx Cy`) into `input.Mouse` events. Terminals that track pointer motion but not SGR coordinates previously typed three characters into the focused control for every report. In this encoding, a release does not identify its button. A report whose coordinate falls outside the encoding is consumed without producing an event.

## [extensions/highlight/v0.27.0] — 2026-11-10

### Breaking API migration

#### extensions/highlight

- Rename `Style` to `Scheme` and `Styles` to `Schemes`; the values name color schemes. Untyped string arguments to `New` are unchanged.

## [extensions/latex/v0.28.0] — 2026-11-10

### Breaking API migration

#### extensions/latex

- Text commands now preserve literal punctuation and whitespace in a distinct text context; operators retain math scripts and math spacing. `\texttt` still parses command/group syntax, and unescaped `_` or `^` in text is rejected instead of becoming a math script. Use escaped text characters such as `\_`. A `%` comment consumes its line ending, so `\texttt{left%comment\nright}` renders `leftright`; this deliberately replaces the former subset rule that inserted a space.
- `Render` panics for an invalid `Look.Align` before parsing or retaining a formula, including empty source. Validate external alignment with `core/layout.Align.Validate` and handle `core/layout.ErrInvalidAlign`. The declared UI requirement supplies that validation API for standalone consumers.

## [extensions/markdown/v0.28.0] — 2026-11-10

### Breaking API migration

#### extensions/markdown

- Add `markdown.Format`, the content label for Markdown source, so registries and stream documents need not spell it. `Extension` has a `String` method used by diagnostics.
- `Render`, `Doc.Blocks` and `Doc.Len` retain and count each complete list item as one `Block`, including its child paragraphs and nested lists. Do not treat this sequence as a flattened syntax-node index. `ExtensionError.Block` identifies the containing returned block for a nested failure; independent retained blocks keep their marker and child geometry.
- `markdown.(*Look).SetRenderer` panics before mutation for an unknown extension identity, including removal with a nil renderer. Use `markdown.FencedCode` or `markdown.DisplayMath`: these identify Markdown-owned syntax, not user-defined grammar. The method keeps its void signature, and rejected configuration leaves existing renderers unchanged. Renderer and source failures still use their existing error results.

### Changed

- Markdown declares the published UI revision that supplies the text layout used by hyperlink validation, so standalone consumers receive the same filtering semantics as workspace builds.

### Fixed

- Markdown prepared layouts retain recursively prepared list geometry and text projections across width replacement and shared Blocks. Cancellation reaches nested measurement and row preparation, and retained drawing never remeasures a source child after another width replaces its memo.
- Markdown hyperlink decisions use the label's rendered text. Removed controls and stranded zero-width graphemes cannot conceal an address mismatch from validation while leaving a different address visible on screen. The text renderer owns this projection for both painting and link validation.
- Markdown link labels compare complete web hosts and mailbox recipients with their actual targets. Unicode host names use IDNA normalization; mailbox local-parts retain their case and `+` characters. A misleading or ambiguous address label exposes the actual target and does not receive its hidden click destination, including extra `mailto` recipients.
- Markdown list markers survive extension children with zero height, including empty LaTeX formulas. Placement uses the current width; an entirely invisible item retains a marker-only row without inventing copy text.
- `extensions/markdown` makes only `http`, `https` and `mailto` destinations clickable. A link, image or autolink to any other scheme, or to a relative address, keeps its text and link style without an OSC 8 hyperlink: such a destination could name a local file or launch a registered application. Words that show a URL on a different host than the destination no longer carry the link, and the real destination is written after them even when `Look.Target` is zero.

## [extensions/mermaid/v0.28.0] — 2026-11-10

### Changed

- The mermaid renderer reports a cancellation cause once: the context that owns the deadline is its only reporter, and the backend script no longer keeps a second deadline. Platform supervisors receive an explicit launch description instead of a partially used `exec.Cmd`.

### Fixed

- The Mermaid backend names Chrome explicitly, so an ambient `PUPPETEER_BROWSER` cannot change the executable or its arguments.

## [extensions/ssh/v0.28.0] — 2026-11-10

### Breaking API migration

#### extensions/ssh

- Opening a terminal validates its `term.Config` before claiming the session's one open, and a refused mode-entry sequence is returned instead of producing a host that would later leave modes it never entered.

## [ui/v0.27.0] — 2026-11-05

### Breaking API migration

#### ui

- `core/grid.RGB.Blend`, `Color.Blend`, `View.Blend` and `View.Fade` reject NaN opacity before changing colors or cells, including otherwise empty operations. Ordered values retain their existing clamp to the unit interval.

- `core/keymap.(*Matcher).Handle` now accepts `(bindings, key, current, do)`. Capture `element.KeyboardLease()` for retained input and pass its `Valid` method. Only a standalone caller with no scene lifetime should pass nil. A lease follows the actual keyboard route; leaving that route, detaching or closing the root permanently revokes the sequence. Deferred focus traversal uses the same lease's `FocusNext` operation.
- Rename `core/program.DeliveryApplied` to `core/program.DeliveryDelivered`. The receipt records entry into `Work.Apply`, including a callback that later panics or calls `runtime.Goexit`. `Task.Settled` closes after that callback unwinds; it does not assert successful application effects or a published frame. Revocation is possible only before delivery begins.
- Replace `base.(*Table[T]).SetLess` with `SetSortColumns(func(column int) func(a, b T) int)`. The column owner returns its pure three-way comparator or nil for an unsupported column. Keyboard, pointer and semantic sorting share this resolver; there is no separately configured column count or validity table. Replacing the resolver clears an active order whose column was removed.
- Move `kit.ButtonConfig.Key`, `kit.ButtonConfig.Label`, `kit.ButtonConfig.Keys`, `kit.ButtonConfig.Availability` and `kit.ButtonConfig.Activate` into `kit.ButtonConfig.Behavior`, a `base.ButtonConfig`. The skin passes that configuration intact to its sole behavior controller.
- Move `kit.SliderConfig.Initial`, `kit.SliderConfig.Minimum`, `kit.SliderConfig.Maximum`, `kit.SliderConfig.Step`, `kit.SliderConfig.Label` and `kit.SliderConfig.Keys` into `kit.SliderConfig.Behavior`, a `base.SliderConfig`. Appearance and pure formatting remain in the kit configuration.
- Move `kit.TranscriptConfig.Key`, `kit.TranscriptConfig.Name`, `kit.TranscriptConfig.Publisher`, `kit.TranscriptConfig.Retention`, `kit.TranscriptConfig.PublishPartial`, `kit.TranscriptConfig.KeepCompleted`, `kit.TranscriptConfig.MaxItems` and `kit.TranscriptConfig.Keys` into `kit.TranscriptConfig.Behavior`, a `base.TranscriptConfig`.

- Rename `base.Caret.Col` to `base.Caret.Byte`. Carets address bytes in logical lines; `base.Point.Col` and `base.RowSpan.Col` remain terminal-cell columns. Update keyed caret literals and field access directly; there is no mirrored compatibility field.
- Replace `core/graphics.ReplyPrefix` with `core/graphics.MatchReplyPrefix` when framing terminal responses. The matcher and `ParseReply` share the response grammar, including failures that carry only an image number. Low-level `ImagePlacement.Paint` now refuses dimensions or crop coordinates outside Kitty's unsigned integer range before writing; zero cell dimensions retain protocol automatic sizing.

- Replace `core/clipboard.(*Channel).Request` with `core/clipboard.(*Channel).Read(ctx, selection, send)`. The call waits away from the UI owner and returns the read result or error. The send callback must atomically admit the query. Replace `core/clipboard.(*Channel).CancelPending` with `core/clipboard.(*Channel).Interrupt`; cancellation, interruption and the response deadline revoke delivery but retain an unanswered wire query. `core/clipboard.(*Channel).Answer` now returns only whether it consumed that query's reply. Handle `clipboard.ErrPending` until the old reply arrives; OSC 52 has no request identifier that would make timeout-based reuse safe.
- Replace `core/program.PasteHost` with `core/program.ClipboardReader`, implementing `ReadClipboard(context.Context) (string, error)`. Replace `core/term.(*Terminal).Paste` with `ReadClipboard` and `core/program.Clipboard.Paste` with `Read(ctx, receive)`. Runtime completion runs on the owner; cancellation or runtime shutdown revokes the callback. `core/input.OSC.Paste` is removed: an OSC 52 reply settles its originating read and is never converted to ordinary `input.Paste`. Native bracketed paste remains normal input.
- Implement `base.Clipboard.Read` with `Read(ctx, receive) error` in place of `base.Clipboard.Paste`. Call `base.(*Editor).Paste` with `(ctx, complete)` and a non-nil completion receiver. Admission errors return immediately; eligible completion reports the final result. A changed document, revision, selection or attachment returns `base.ErrPasteStale` instead of redirecting insertion. Keyboard paste failures are available through `base.(*Editor).PasteError`; `base.Text` exposes the same operations through its retained editor. A standalone editor can read only before it has ever been attached; `scene.Element.HasBeenAttached` projects that existing lifecycle fact.

- Completion's `scene.ActionSelect` and `scene.ActionActivate` now accept `base.CollectionIndex` instead of a bare index or an empty activation argument. Read candidates with `base.ActionReadItems` and a revision-qualified `base.CollectionQuery`; pass the returned revision and candidate index to either action. Activation accepts that candidate in one owner turn, so a replacement offer cannot inherit an earlier selection or acceptance. Candidate match offsets are detached in returned projections.
- Keep live `kit.Tabs`, `kit.Slider`, `kit.Settings`, `kit.Tree`, `kit.Dialog`, `kit.Form` and `kit.Transcript` values behind pointers after construction. Their measurement and rendering callbacks retain the constructed identity; the existing Go vet no-copy marker now guards each type. Construct another instance from configuration when independent appearance is required.
- `core/term.(*Terminal).Hand` keeps input active while pending image allocations settle before handover. Unresolved obligations return `core/term.ErrImageCleanupIncomplete` without running the child or surrendering the terminal. `Close` still restores terminal state and returns this error when it cannot confirm cleanup. Do not treat a cancelled upload result as proof that its physical allocation has been released.

- `core/program.ImageHost.Transmit`, `core/program.Images.Transmit` and `core/term.(*Terminal).Transmit` now accept a context and return `(<-chan graphics.UploadResult, error)`. The immediate error reports admission refusal. Receive the buffered, single completion away from the UI owner; only a successful terminal acknowledgement supplies a `Resource`. Cancellation ends an unfinished upload, not a resource already returned. Update host implementations and mocks to this contract. Replace `core/term.ErrImageIDsExhausted` with `core/term.ErrImageNumbersExhausted`; handle `ErrImageUploadCapacity` and `ErrImageResponseTimeout` explicitly.
- Construct clipboard channels with `core/clipboard.New` and an explicit `clipboard.Config{...}`. Native OSC 52 is the useful zero transport; set `TmuxPassthrough` only when the enclosing multiplexer is configured for that route. Pass this policy through `core/term.Features.Clipboard` for terminal, program and SSH hosts. `core/clipboard.System` and `core/clipboard.Primary` now use their wire-valued selection bytes. Zero still chooses the system clipboard; other unsupported values are refused.
- `core/program.ScopeConfig.Attachment` is now `*scene.Attachment`. Leave it nil for session lifetime, or pass the address of a mounted element's lease. Construction copies the lease and rejects an explicit empty, ended or foreign lease with `ErrScopeClosed`.
- Rename `base.VirtualConfig.MaxMeasurements` to `base.VirtualConfig.MaxMeasurementsPerResolve`. It bounds new measurement work per resolution; retained measurements are bounded by `MaxItems` and survive scrolling for the same source revision and width. `VirtualWindow.Cached()` therefore reports accumulated geometry knowledge rather than the latest materialization window.
- `base.Settings.Change` and `kit.SettingsConfig.Change` now return `scene.ActionResult[bool]`. `Value` reports accepted input; `State` reports the domain owner's actual outcome. Return `Value: true` with `scene.Unchanged` for an accepted boundary action that changes nothing.
- `uitest/ptytest.Session.Wait` observes the direct child's exit without reaping it. Always call `Close`, even after a successful wait, to release the reserved process identity. Failed child outcomes from `Wait` are `*process.ExitError` from `core/process`; `Close` retains the final command, transcript and teardown errors. Do not independently reap the child or configure automatic `SIGCHLD` reaping.

- Implement `core/grid.Painter.Paint` and `core/grid.Painter.Erase` with the signature `func(grid.PaintContext) error` instead of accepting a writer and separate size. The context implements `io.Writer`; read cell dimensions through `PaintContext.Size()` and the compositor-assigned native layer through `PaintContext.Layer()`. Context copies lose write access together when the callback ends. `core/grid.NativeTarget.Accepts` now accepts that same context. `core/graphics.ResourcePlacement.Paint` and `core/graphics.ResourcePlacement.Erase` use it directly. There is no writer-based compatibility path.
- Pass an explicit negative native layer to `core/graphics.ImagePlacement.Paint` as `placement.Paint(writer, size, layer)` when using the low-level protocol encoder. The frame compositor supplies the layer for live resources. An image ID identifies uploaded data and does not decide placement order.
- Replace `base.TranscriptView.From` with `base.TranscriptView.BodyFrom` in custom skins. `Scroll.Offset` describes the full viewport; `BodyFrom` is the first content row visible below the pinned overlay. A pinned header no longer changes the scroll range or page size.
- Set `kit.ButtonConfig.Ellipsis` and `kit.Paragraph.Ellipsis` from the resolved `Glyphs.Ellipsis` when a truncation marker is desired. Their zero value now truncates silently, matching `kit.Label`; no component independently assumes Unicode support.
- `term.Suspend` preserves host signal policy and relies on synchronous job-control delivery on Linux, Darwin and FreeBSD. An ignored or handled signal, or an orphaned process group, may leave the process running. A blocked stop signal and other platforms return `errors.ErrUnsupported` without queuing a delayed stop. `program.Session.Suspend` applies this contract inside terminal handover.

### Changed

- `core/text.Line.Pad` prepares independently aligned fields, completing edge graphemes before measuring and padding them. It preserves content styles and links while keeping padding separate.
- `core/text.Fill` owns exact-column pattern filling for Markdown table rules and LaTeX fraction and overline rules. It shares text normalization and grapheme measurement, including tabs, zero-width patterns and joining repeats.
- EditSession now owns normalization, document replacement, element identities, undo history, policy changes and transaction publication. Editors retain their own caret, selection and viewport state. Reset no longer constructs a synthetic editor, and each transaction settles peer views before notifying subscribers. Rejected edits preserve the existing typing group as well as text, identities and history.
- Kit behavior configuration composes the corresponding base configuration instead of maintaining field-by-field mirrors. English and Chinese documentation navigation share one typed route tree and order. CI and release builds use one module-build script, including modules that mix commands and library packages.
- ANSI palette forward and reverse mapping derive cube and gray-ramp bounds from the same protocol definitions.
- Protocol bit fields, terminal queue capacities, tab part identity and example retention/source budgets have local semantic names. The state example derives its validation and visible length limit from one rune-count policy.
- Windows command launchers and Mermaid compose one `core/process.Job` for atomic job membership, process observation, termination and handle cleanup. Each adapter retains its own standard streams, output delivery and cancellation policy. `process.JobStartConfig` borrows explicitly prepared files; the caller reaps the returned launcher and closes its job.
- CI checks every module against its declared published dependencies with `GOWORK=off` and no local replacements, separately from workspace integration. Consumers declare the canonical UI revision they require; workspace replacements are generated from those requirements.
- Key help and sequence timing read the actual keymap. Dashboard tab ranges derive from the tab collection, and its activity panel composes real scene children so slider painting and input share the child layout's geometry.
- Collection controllers expose bounded typed item reads and revision-qualified selection through their existing scene elements. Filter, MultiSelect, Tree, Table, Settings, Viewport and Form add their corresponding typed operations by calling the same owners as keyboard and pointer input. Form reads expose the opaque current submission ID before cancellation; no second semantic item or submission model is maintained.
- The dashboard defines each column's header, comparator and cell projection together. Completion totals and state styling have names matching their results. Composed-content format identities, Box border-label geometry and theme contrast policies have one named definition per independently varying rule.
- Clipboard OSC 52 selection/encoding, terminal color queries/replies and Kitty reply grammar are shared by their protocol consumers. Legacy modified F3 is interpreted under the active keyboard dialect; Kitty negotiation switches that dialect in input order. Cursor-position clients must use private DEC reports to avoid the legacy unmarked F3 ambiguity.
- Frame composition owns native placement order independently of upload identities. Text cells remain above native image layers; order within each plane follows composition. A change restores cells and redraws regions in order, so custom painters must tolerate repeated erasure and placement. An unchanged composition emits no output, and retained image data is not retransmitted.
- Semantic observation has one per-page budget for all returned string payloads and one for actions plus live relations, in addition to node and display-text limits. `scene.Query.ByteLimit` and `scene.Query.DetailLimit` paginate complete nodes; a node that cannot fit on an empty page returns `scene.ErrObservationBudget`. Keys, target parts, content IDs, action IDs and type names remain complete. Action labels and availability reasons can be clipped with explicit `ActionDescription.TruncatedText` evidence.
- The agent example defines workflow identities and step descriptions once. Backend events carry those identities; a typed session outcome owns idle feedback, styling and native progress. Composer attachments preserve original paste bytes while deriving line counts from CR, LF and CRLF boundaries.
- Resource defaults now have local semantic names. Reusable storage shares one overflow-safe compaction policy. Button measurement and drawing derive decoration width from the decoration itself. Redundant comments are removed while ownership, lifetime, concurrency and failure contracts remain documented; lint retains existing-comment checks without requiring a comment for every exported spelling.
- An editor with a masked document refuses clipboard copy and cut from every view sharing that document. A refused cut preserves the selection and its contents.
- Multi-select options that compare equal under `Same` share one selection and one place in the selection limit. `Taken` returns the first matching option in option order.
- Completion providers can bind `Completion.CurrentToken` to `Editor.TokenAtCursor` to make an offer unavailable after the caret leaves its original token. `Token.Line` identifies the logical editor line. External unkeyed token literals must name their fields or use the token constructors.
- The agent example passes the selected planning mode to the backend when each run starts. Fast mode skips the optional inspection step. Both modes require approval before the mock tool call.

### Fixed

- Form field replacement revokes its own deferred shortcuts and partial key sequences after validation, including when the focused field stays mounted.
- Form publishes a new idle submission attempt before invoking external validation, so a panic or goroutine exit cannot leave observers showing the superseded attempt or feedback.
- Button, Confirm and Form cancellation retain feedback from the newest UI request when callbacks reenter. A successful form cancellation retry clears the earlier cancellation error.
- Scene notifications pause when an earlier callback prepares a frame and resume in order after that candidate settles.
- Accepted workers always settle their outcome, delivery and reserved capacity, even when formatting a recovered panic value exits the goroutine.
- Tree branch changes preserve the selected node, select the closing ancestor when a selected descendant becomes hidden, and revoke deferred navigation before publishing the new rows. Subscribers see one settled selection.
- A key resolver that retains its callback and then panics or exits its goroutine can no longer dispatch the abandoned sequence. A newer sequence created by resolver reentry keeps its own lifetime.
- A physical pointer release, cancellation or replacement press ends its old capture even when an eligibility or content callback unwinds before routing. Cleanup cannot cancel a newer reentrant press.
- Settled scene candidates release their root, transaction and layout. Closed roots release their projection clocks and node storage, and closed transcripts release their committed content projections without changing immutable layouts retained by callers.
- Virtual windows reject typed-nil sources at construction instead of failing during a later resolution.
- Darwin process-group cleanup recognizes irreversible exit before zombie state becomes visible. A retained leader is still required, and members without exit evidence preserve permission failures, avoiding a spurious permission error while descendants finish exiting.
- Delayed key prefixes and queued exact matches cannot act after their keyboard route expires. Form preserves accepted `Started`, `Applied` and `Unchanged` results alongside errors; a partially accepted pending submission can still be settled by its original identity.
- Image resources retain only their lightweight allocation ledger, so a released or closed resource cannot keep its terminal, host callbacks and output buffers alive.
- Rendering purity analysis resolves generic helpers, function aliases and actual imported declarations. Package loading and type checking fail closed; unrelated pure methods named Print or Commit no longer trigger spelling-based publication rules. Plain paragraph construction stays separate from semantic link detection, keeping Entry's presentation memo pure.
- Transition and Timeline interpolate opposite-sign finite endpoints without overflowing their difference and preserve exact keyframe values. Spring response avoids overflow and cancellation in extreme damping and frequency regimes. Non-finite inputs and unrepresentable motion are rejected before state changes.
- Task delivery remains delivered when an entered Apply callback unwinds abnormally, while its worker outcome and propagated panic remain independent.
- Terminal shutdown revokes ordinary input delivery before draining image replies, so a full application event queue cannot block the sole input pump from settling and deleting acknowledged allocations.
- Kitty failures without a physical image ID remain protocol responses, retain their request number and cannot become user keystrokes. Conflicting identities and successful replies without a physical ID remain invalid.
- `Scroll` alone owns end-following intent. Candidate reveal, resize and reading-anchor refinement contain geometry only and cannot cancel that intent.
- Transcript publishes late publication errors through scene invalidation without replacing content revisions or disturbing selection. Publisher stores each closing refusal at its transition, so retries read the same error instead of manufacturing another observed change.
- Editor vertical navigation preserves a valid desired column of zero across wrapped atomic elements. Movement selects the atomic boundary in its own direction, preventing upward navigation from sticking at the trailing boundary.
- File detection consumes drive and backslash path prefixes before classification. Rooted and relative references preserve the complete source target and byte span; filesystem evidence is requested only for the complete relative path, independently of the host OS.
- Clipboard read completion stays with the originating editor across focus changes. Detached or edited targets cannot inherit an earlier read, and an expired query cannot donate a late reply to a newer request. Invalid UTF-8 replacement cannot expand a received payload beyond the clipboard's byte limit.
- Editor Fill always delegates replacement to the edit session. Equal displayed text still removes atomic element identity, records undo and reports the owner's revision change. Atomic labels normalize both grapheme edges in one segmentation instead of repeatedly scanning a shrinking string.
- File detection consumes complete Unicode tokens, preserving original byte spans, quoted names and line/column suffixes. Rejected relative tokens cannot donate a rooted suffix or trigger a second filesystem query for a fragment.
- Windows descendant tests recognize both orderly TCP closure and connection reset as the witness connection ending; live connections, unexpected data and unrelated errors still fail. Unix command documentation describes process-group ownership without promising containment of processes that deliberately leave the group.
- Button and confirmation changes publish applied or started effects even when the action also returns an error. UI error creation and clearing publish only after feedback is installed; synchronous confirmation-domain notifications share that settlement boundary without copying the domain answer.
- Standalone `grid.EncodeRow` establishes default SGR and closes inherited OSC 8 links before emitting cells, including empty rows, and leaves the same clean boundary for subsequent output. Inline composition retains its existing known-rendition path.
- Pending Kitty image acknowledgements retain their cleanup owner across handover refusal and shutdown. The terminal settles and precisely deletes allocations while it still owns the input and display, rather than discarding an unanswered request or deleting by an unconfirmed image number.
- The run example owns its command's process group or Windows job until command and descendant cleanup settles. Cancelling its task no longer leaves an ordinary descendant alive merely because pipe waiting completed.
- Windows job observers verify that an opened process handle belongs to their job before retaining it; a delayed notification containing a reused PID cannot make Mermaid or the run example wait on an unrelated process. Command launching preserves extension resolution for explicit paths that omit `.exe`.
- The scope attachment regression waits for worker completion before asserting task outcome; delivery revocation remains independently observable and does not wait for a non-cooperative worker. Writer shutdown deadline coverage uses controlled virtual time, so scheduler delays cannot manufacture a timeout failure.
- Independent grid atoms retain their coordinates when adjacent strings would otherwise form a larger Unicode grapheme on the wire. Full frames, diffs, inline rows and frozen publication use the same conditional cursor boundary. Extending a stored atom recomputes its width and continuation cells while preserving its appearance.
- Multiline editors reserve a visible insertion row after a completely filled final visual row. Caret placement, measurement, hit testing, navigation, selection, gutters and scrolling share `text.LayoutConfig.ReserveCaret`; passive text layout keeps its ordinary row count.
- Virtual-window geometry no longer forgets measured prefixes during scrolling or reverses a row's position on an identical resolve. Scope construction no longer treats an explicitly invalid attachment as an unbound session scope.
- High-level Kitty uploads request terminal allocation with an image number and bind only the acknowledged physical image ID. Request correlation is monotonic across terminal instances in this process. Cancellation, timeout, writer failure, late acknowledgements, capacity pressure and handover settle through the same upload owner; deferred cleanup retains its capacity until admitted.
- Clipboard routing no longer infers tmux passthrough from environment variables. Native tmux clipboard integration works without enabling passthrough, and SSH forwards the selected transport policy.
- HTTP(S) schemes and the bare WWW prefix are recognized without regard to case. Original path/query spelling is preserved, and quoted URLs cannot trigger local filesystem evidence checks.
- PTY cleanup no longer signals a numeric process group after releasing its leader identity. Failed exit observation revokes further numeric cleanup authority. Darwin zombie-only groups are distinguished from a real signal-permission failure while that identity is still reserved.
- Suspend no longer waits forever for a continuation signal when the operating system did not stop the process. Linux, Darwin and FreeBSD share subprocess regression cases for stop/continue, orphaned groups and host signal policy.
- Public editor, scroll, selection and sticky mutations invalidate their owning element only after the complete operation settles. No-op commands do not manufacture revisions. Editor page and bottom navigation use the scroll owner's effective viewport, including immediately after committed layout changes.
- Transcript sticky headers, visible rows, pointer coordinates, paging and reading anchors share the full viewport's coordinate system. Following the end no longer feeds a reduced body height back into scroll state. Reveal positions are derived through that same viewport projection so a pinned header cannot hide the requested row or let a reading anchor override it.
- Opaque painter callbacks start and end with reset SGR and closed OSC 8 state. Copied paint contexts cannot write into a later frame. Kitty image layers preserve composition order even when upload IDs are reversed.
- Text decoding records explicit SGR attribute enable and disable decisions, so selective resets can clear attributes inherited from a base style. Encoder and decoder consume the same named protocol parameters.
- URL detection preserves apostrophes inside paths and queries, including `O'Brien`, while recognizing surrounding single quotes as prose delimiters.
- Large composer pastes containing carriage returns retain their original payload when attached, submitted and restored from history. ASCII glyph selection reaches button and paragraph truncation without a hidden Unicode ellipsis.
- Terminal shutdown joins its input reader before restoring modes or returning ownership. Windows reads bounded virtual-terminal character records without entering a blocking character read after a non-character event; retained records drain before handover, and relaunch no longer guesses completion with a fixed delay.
- Screen and inline rendering erase the previous native composition before restoring cells and painting the next one. Reordering, inserting, moving or removing regions preserves overlap order and restores covered text. Failed preparation and aborted output retain the same invalidation state.
- Panel and tab measurement use the child geometry that layout actually allocates, including decoration and the tab strip. Line-number measurement normalizes the line count before subtracting, including the minimum integer.
- `Editor.ElementAt` rejects invalid line and byte-column coordinates instead of clamping them onto a real element.
- Startup probes yield to normal input after a bounded byte prefix and accept only well-formed terminal reports. An empty `NO_COLOR` leaves color detection enabled. Set it to a nonempty value to disable color.
- Text decoding and terminal output use the same hyperlink target validation. Wrapped paragraph links use the displayed tab columns for both clicks and terminal hyperlinks.
- Invalidating scene geometry ends the old hover. Assigning the same panel content preserves its focused child. Box padding and image placement use the same geometry for measurement and drawing.
- Killing a word across a line break retains the newline for yank.
- The image example retires its transmission on a caller-owned host. Visibility assertions wait for new output after an unsuccessful repaint.

## [extensions/markdown/v0.27.0] — 2026-11-05

### Breaking API migration

#### extensions/markdown

- `Render` and `NewRenderer` reject more than 256 simultaneously open Markdown blocks with `ErrBlockNestingLimit`. The parser owns the nesting count, including paragraphs and list items; this bound does not claim to limit every inline construct or all parse work. A rejected parse returns no content, so a finalized stream document reports `Failed` instead of an empty `Partial` result.

### Changed

- Require `github.com/Tangerg/oolong/ui v0.27.0` instead of a development pseudo-version.

### Fixed

- Markdown table fields complete boundary graphemes before column allocation, preserving alignment, separator styles and agreement between drawing and text rows. Each column also reserves its widest indivisible grapheme; tables use their existing record layout when those minimums cannot fit.
- Markdown rules occupy exactly their allocated terminal columns for wide, zero-width, tabbed and joining divider patterns.
- Markdown entity decoding preserves inline word boundaries and interprets numeric entities as Unicode scalar values without HTML's Windows-1252 remapping. Entity text cannot create new Markdown structure.
- Markdown replaces NUL at the single source-normalization boundary, before parsing. Prose, code, reference identity, image labels and extension callbacks now consume the same normalized source.
- Display math closes only at a valid delimiter, and fenced math recognizes tab-separated attributes.

## [extensions/latex/v0.27.0] — 2026-11-05

### Breaking API migration

#### extensions/latex

- Formula atoms whose joining moves any terminal column boundary now preserve the source and report `Formula.Err` instead of publishing shifted scripts or rules. Keep joined display graphemes within one syntax atom. `\exp` follows the common named-operator grammar; use an explicit spacing command when a space is required.

- `\hspace` is no longer accepted as successful output: the terminal layout has no TeX length model. Unsupported spacing preserves the source and returns the existing parse diagnostic rather than discarding its argument.

### Changed

- Require `github.com/Tangerg/oolong/ui v0.27.0` instead of a development pseudo-version.

- LaTeX parses its expression subset directly into terminal layout. Command arguments, whitespace and scripts have one grammar owner; symbol names continue to use the dependency's symbol tables. Go literal rules, parser wrappers and process-global diagnostics no longer participate.

### Fixed

- LaTeX rules occupy exactly their allocated terminal columns for wide, zero-width, tabbed and joining divider patterns.
- LaTeX named operators accept `\exp`, `\exp x` and `\exp^2(x)` through their shared grammar. Unsupported macro diagnostics quote control characters before exposing error text.
- LaTeX symbol-cache keys detach from formula input at the sole insertion boundary, preventing a short macro name from retaining a large source allocation.
- Formula diagnostics remain in `Formula.Err` and never write stdout or stderr. Mathematical text such as `08`, `1e` and `0x` is not interpreted as a Go numeric literal. Formula atoms preserve complete display graphemes when computing geometry.

## [extensions/mermaid/v0.27.0] — 2026-11-05

### Breaking API migration

#### extensions/mermaid

- `mermaid.Config.Theme` now uses `mermaid.Theme`. Use `ThemeDefault`, `ThemeDark`, `ThemeForest`, `ThemeNeutral` or `ThemeBase`; convert a runtime string explicitly at the configuration boundary. Empty still selects the default, and construction rejects every unknown value.

- Unix cancellation now retains the launcher identity until all group signals finish, then reaps that launcher and settles its pipes. Reaping non-child zombies belongs to their external reaper and no longer controls a render's outcome. Linux, Darwin, FreeBSD, NetBSD and DragonFly have the required non-reaping observation; other Unix hosts now reject construction with `errors.ErrUnsupported`. Windows retains its job-object ownership. The adapter now composes `ui/core/process`.

### Changed

- Require `github.com/Tangerg/oolong/ui v0.27.0` instead of a development pseudo-version.

- Native Mermaid backend CI includes Linux alongside macOS and Windows. The backend resolves its installed Puppeteer headless shell for both rendering and Linux sandbox setup. A path-scoped AppArmor profile permits that executable's user namespace; browser sandboxing stays enabled, and native rendering remains a required gate.

### Fixed

- Linux Mermaid shutdown tests collect their own orphaned browser in an isolated process. They verify completed cleanup and visible cleanup failure without depending on the host's process-reaping timing or relaxing the production deadline.
- Process-group cleanup preserves the launcher identity through cancellation. Darwin recognizes irreversible exit before zombie state becomes visible without suppressing permission failures for live members.
- Windows renderers share the UI job owner, which verifies process membership before retaining delayed process notifications. Explicit command paths retain extension resolution.

## [extensions/ssh/v0.27.0] — 2026-11-05

### Breaking API migration

#### extensions/ssh

- Replace `ssh.(*Host).Paste` with `ReadClipboard(context.Context) (string, error)`. The read belongs to its caller and preserves unresolved OSC 52 queries across cancellation or terminal handover.

- Replace `ssh.Open`, `ssh.Config` and `ssh.NewAdapter(...)` with a server-scoped `var adapter ssh.Adapter`. Before serving, call `server.SetOption(adapter.Install)` with a vacant PTY handler slot. Use `server.PtyCallback` for admission decisions formerly made in `ssh.AdapterConfig.Allocate`. In the accepted handler call `adapter.Bind(session)` with the original session, then `terminal.Open(term.Config{...})`. Acquire and release application resources in this handler. The adapter owns emulated window intake from PTY acceptance through channel teardown. Each channel can open one host. Configure OS-allocated PTYs on a separate server.

### Changed

- Require `github.com/Tangerg/oolong/ui v0.27.0` instead of a development pseudo-version.

### Fixed

- Clipboard reads preserve the selected transport policy and remain tied to the originating caller through cancellation and terminal handover.

## [extensions/highlight/v0.26.1] — 2026-11-05

### Changed

- Require `github.com/Tangerg/oolong/ui v0.27.0` instead of a development pseudo-version.

### Fixed

- Normalize CRLF and bare carriage returns at the source boundary while preserving every source row.
- Bound stalled lexer output and fall back to the complete source when tokens are incomplete, altered or interrupted. Token styles can classify source bytes but cannot replace them.

## [ui/v0.26.0] — 2026-11-01

### Added

- Publish the unified `github.com/Tangerg/oolong/ui` module with core primitives, base behavior, kit appearance, semantic automation and test support. This is the first release under the new module path.
- Local terminal probing now checks direct PNG support on the active channel. Set `kit.Image.Source` to show a region of a transmitted PNG. Run `go run ./examples/image` to try it.
- Kitty keyboard reports retain shifted and base-layout key identities, F13–F35, and dedicated keypad keys. `keymap.Map.ActionFor` and sequence matching use them for shortcuts. Editors preserve associated text. Use keyed literals for `input.Key`, `kit.Image`, and `graphics.ImagePlacement` when setting their optional fields.

### Breaking changes

- Retransmit Kitty images needed after a terminal handoff. The outgoing session releases its live images and cancels outstanding clipboard reads. Calling `Terminal.Transmit` without live-image support returns `errors.ErrUnsupported`.
- Text marshaling for keys rejects values that cannot round-trip. Chords spell whitespace and control characters as Unicode code points.
- A writer that has stopped accepting frames returns `term.ErrClosed` to a new producer. Inspect `Writer.Err()` for the outcome of writes already admitted. An invalid or interrupted frame admission can leave the attempted publication prefix in `publication.UnknownPartial`.
- Permanent capture charges distinct owned strings during drawing and in the final receipt. A drawable that repeatedly overwrites a cell with distinct large strings can exhaust its capture budget. At each entry point a drawable holding a typed nil follows the same absence policy as an untyped nil.
- Copies of a `grid.Output` share settlement. A `grid.Render` callback view expires when the call returns. Keep `ThemeOwner` as the theme identity. Separate calls to `ThemeOwner.Scope()` may return separate handles to it.

- Replace calls through `base.Field.HeightForWidth` with `field.Element().Measure(layout.Down, width)`. A custom field supplies its intrinsic size on the same element the form arranges. Concrete built-in fields retain their measurement methods.
- A masked editor or text field returns an empty value from the semantic fill action. Check the action state to learn whether it applied. `Editor.Insert` starts an independent undo step for programmatic insertion.
- `kit.Cell.HeightForWidth` reports one clipped table row. Use `Cell.Preferred` for the requested column width.

- `base.FormConfig.Submit` takes a form-issued `base.SubmissionID` and returns `(scene.ActionState, error)`. Only an accepted asynchronous attempt can be settled. Carry the opaque ID to the owner turn; do not construct or replay a number.
- `base.Element.Text()` returns captured text without taking an editor. Use the comparable `base.ElementID` for payloads and removal in the issuing edit session. `kit.Tabs.SetRule` changes decoration and measured height together; `base.TabsConfig.StripRows` measures current appearance.
- Prepare grants each painter a synchronous cell and geometry borrow. Do not retain a `scene.Frame`, its `grid.View` or a `scene.Staged` handle for a sibling callback. A captured press consumes its route; pointer commands require valid original content and receiver geometry. `Event.Read` reports presence in the scene's projection, including for nil values.
- Use `grid.ValidateTerminalSize`, `grid.ErrInvalidTerminalSize` and `grid.MaxTerminalCells` for physical terminal geometry. Standalone offscreen surfaces keep their separate storage contract.
- `uitest.Host.Repaint(ctx)` returns a completed `FrameSnapshot` and an error. A custom `program.RepaintSource` supplies callbacks of type `func(width, height int, err error)`; dimensions describe the painted frame.
- Use the frame sink returned by `Terminal.Writer()` or `Writer.Frames()` to submit ordinary frames. The writer owner retains control and shutdown operations. A terminal being used by a child refuses ordinary output from the suspended session.
- Runtime image APIs now use `graphics.Resource` issued by the display's `ImageOwner`. A host supplies its `NativeTarget`; release via the issuing host. A number or a low-level `graphics.Image` is not a live transmission. Low-level wire encoders remain separately usable.

- Use `automation.NewDriver(runtime)` instead of `automation.DriverConfig`. A custom UI session supplies its own `Scene()` and `Dispatcher()`. Separate scene and dispatcher arguments could schedule an action on a different session's owner.
- `scene.Target.Node`, `Generation` and `Part` are read-only methods. Keep the target issued by the current mount; editing numeric identity fields is no longer possible.
- Transcript search uses `SetMatches(source, matches)`, `MatchesIn(source, from, to)` and `CurrentMatch(source)`. Retain the layout used to compute text and check `base.ErrStaleMatches` when installing results.
- Hosts send concrete `input.Key`, `input.Mouse`, `input.Paste` and other terminal values. Mutable pointers, wrappers and nil input return `program.ErrInvalidInput` at admission. `input.ByteSize` is the shared admission and payload accounting rule.
- A modal bounds preview as well as bubbling. Install shortcuts intended for the active modal inside it. Use `DialogConfig.Dismissed` to settle application work when the dialog actually closes, including by semantic action.

- Read a routed event through `scene.Event.Input()` and `Target()`, and a captured input through `scene.CapturedInput.Input()`. Focus and capture commands belong to the active handler. To request focus later, use the current element or root.
- A detached element with outstanding lifecycle callbacks returns `scene.ErrCleanupPending` on remount. Settle its old root's notifications on its owner sequence before reusing it. Retained children keep their attachment when reordered.
- Custom `base.Field.Validation` receipts must identify the checked answer on failed as well as successful validations. Spoken confirmation distinguishes an unavailable or pending domain request from an accepted answer. `Form.SubmitWith` binds external answer collection to the submission it validates.
- `scene.Cursor` is opaque. Pass `Observation.Next` unchanged as `Query.Cursor` until it equals `scene.Cursor{}`; do not construct an offset or compare numeric revisions across scenes.
- Use keyed literals for `scene.Item`; its optional `Paint` belongs to the child relation and leaves the element's own painter intact.

- Replace `program.(*InlineRuntime).Publish` with `runtime.Publisher().TryPublish(body)`. The returned `program.Publisher` grants admission and notification only. The compositor owns geometry and settlement. `program.InlineConfig.Publication` accepts `publication.Limits`; only a standalone publisher configures width and ground. Transcript configs consume the producer contract.
- `program.(*Runtime).Scene` returns a session-bound semantic capability, not the compositor's root. Keep it from Build and use Observe, Invoke and Changes on the owner sequence. A driver binds the semantic view and dispatcher through the same session.
- `scene.SemanticNode.TextTruncated` is replaced by `TruncatedText` with per-field flags. A continuation page is incomplete even when it is the last page. Check `Next` to continue paging and handle `scene.ErrIncompleteObservation` when exact absence or uniqueness cannot be proved. Use the Element's Enabled predicate to disable a node; scene owns its observed disabled and focused flags.
- A password mask belongs to the shared edit session. Applying it affects input normalization, rendering and semantic redaction in every connected editor; use separate sessions for independent policies.

- Remove `base.Selection.Clicks`: gesture history is private to the selection owner. Use `(*base.Selection).SetClickInterval` to configure the multi-click interval; scene projection phases reject this mutation just like other selection commands.
- Controller drawing and staging require the frame of their mounted Element's root. Mount the actual Element and configure its paint slot before mounting instead of painting an unmounted controller through an unrelated wrapper. `Element.CheckProjection(frame)` exposes this ownership check to composed controls. Read-only projection and measurement cannot start while that root has an unsettled candidate.
- `base.ScrollLayout` is a preparation borrow: read its offset and refine it only inside its producing paint callback. After preparation, read the current controller position through `Scroll.Offset`. Candidate geometry has one staged representation, so refused refinements cannot leave a second offset ahead of the frame.
- Replace the separate `core`, `components` and `ptytest` module paths with `github.com/Tangerg/oolong/ui`. Core primitives now live in `ui/core`, unstyled behavior in `ui/base`, appearance in `ui/kit`, semantic automation in `ui/automation`, and test support in `ui/uitest`. Optional modules move to `extensions/{markdown,highlight,latex,mermaid,ssh}`. There are no forwarding packages or compatibility aliases.
- Replace `program.Run` and ambiguous `Config.Root` / `Config.Inline` selection with `program.NewScreen` / `program.NewInline`, typed Build functions returning `scene.Element`, and the constructed program's `Run`. One scene root now owns attachment, focus, capture, modal eligibility, geometry and semantics; the independent headless routing tree is removed.
- Kit components hold private base controllers and expose `Controller()` and the same `Element()`. Stateful construction uses explicit Config values. Editable text and undo belong to EditSession; ambiguous controlled accessors and duplicate mutation paths are removed. Explicit domain controls use versioned Snapshot / Change / Subscribe contracts without a local answer copy. ThemeOwner owns application palette changes, with immutable scopes and per-instance overrides.
- Background results use scoped typed work and owner-side application. Cancellation, completion, stale delivery and physical output settlement are separately observable. Typed scene actions and bounded automation snapshots share production controller commands.
- Replace Transcript Append / Changed / Finish / Commit glue with Add or AddDocument and explicit retention configuration. Transcript owns subscriptions, finalization policy, reading state and publication resumption. KeepCompleted preserves bounded recent interactive context; MaxItems bounds retained references. Selection uses content identity, revision and logical text positions.
- Replace Inline Print / Append / Tail / Break queues with publication admission and immutable frozen content. The inline producer returns a Receipt; Accepted differs from Written, Failed and UnknownPartial. Grid output is a candidate with Commit / Abort, and exact encoded payload admission precedes owner commits. Native paint is refused for permanent history.
- Add bounded VirtualWindow materialization with stable keys, source revisions and explicit estimated extent. Archive storage and offscreen loading remain application policies rather than hidden copies of transcript content.
- Release one explicitly named public module at a time. The release script does not bump dependencies or other modules, create implementation commits, or publish a coordinated tag set. Declared dependencies must already be independently consumable.

### Breaking API migration

#### ui

- Replace `program.Dispatcher.Inspect` with `program.Dispatcher.Dispatch`. Custom implementations of `automation.Owner` provide `automation.Owner.Dispatch` and `Done` in place of `automation.Owner.Inspect` and `automation.Owner.Invoke`. Dispatch serializes observation and action execution without claiming a model change. Use `program.Dispatcher.Invoke` for application callbacks that require implicit invalidation.

### Fixed

- Terminal handover waits for exclusive input ownership. If the reader cannot park, the handover returns a deadline error and the session resumes accepting frames. Supplying a typed nil transport is rejected at admission.
- Undo in a shared editor preserves each view's cursor and selection. Retained tabs and viewports preserve the focused descendant. History, transcript and sticky headers release storage when their retained prefix is discarded.
- An automation action reporting an applied change or a start advances the scene even when a later step reports an error. A missing target, rejected action or unchanged result leaves the model revision intact unless the action itself invalidated the scene.
- Markdown image links preserve the surrounding destination. Failed highlighting retains the complete source. Rejected streaming submissions keep their drafts, and spoken form prompts and validation messages render terminal controls as text.

- Input, clipboard requests and live images respect terminal handoff. A rejected frame cannot replace the transport failure for earlier frames. Closing a byte ingress wakes every blocked producer. Confirmations arriving before publication admission are retained.
- An intercepted captured release cancels the gesture exactly once, including when a preview panics or starts another press. Automation pagination resumes at the next node and preserves its semantic parent without replaying earlier siblings.
- Cross-axis flow measurement accounts for allocated child widths. Viewport anchors survive repaint and header resizing. A transcript exposes the last painted visible range and consistently retires input, content subscriptions and pinned header geometry.
- Read-only form queries guard custom field callbacks. Field identities are acquired once per update. Theme scope handles cannot silently redirect a component away from the owner's change notifications.
- Drawing a hyperlink shares its destination across a contiguous run. Text truncation retains the visible prefix. Dense Unicode searches advance through each row. The row encoder preserves the columns of cropped wide glyphs. Scroll detection handles long repeated row bands in linear row comparisons.
- Thematic breaks respect the visible clip and expose a blank logical row. LaTeX comments handle carriage returns. Mermaid and Markdown diagnostics quote terminal control characters. Expired example tool approvals retire their dialog and invalid plan updates report an error.
- The release workflow builds the exact published tag from a clean consumer. Manual proposals use the named module and version even when the workflow was launched on a tag.

- Nested flow groups measure the same fixed sizes, floors, bounds and gaps they allocate. Observations and focus traversals reuse the active modal for a synchronous scan. Frame geometry is indexed by attachment for routing and semantic bounds.
- Bracketed paste chunks fit the default input queue after UTF-8 decoding. An idle gap in an oversized terminal string keeps its payload out of the keyboard route. Numeric-leading notification text is prefixed with a bullet so it cannot select an OSC 9 terminal command. A title that cannot be restored during terminal handover returns `term.ErrPayloadTooLarge` before admission.
- List painters receive visible rows, and search highlights cover whole display graphemes. A delayed settings action cannot move to a later selection that happens to point to the same row.
- Markdown preserves list markers and quote rails in nesting order. Highlighting retains a trailing blank code row. LaTeX preserves word boundaries in text mode and accepts spaces before command arguments.
- Input EOF also ends SSH window intake. The streaming examples deliver accepted bytes before reporting a failed producer, including callbacks that panic or exit their goroutine.
- Release validation and the API migration ledger select their baseline from the same canonical module tags. The proposed version and its predecessor are checked together for pre-1.0 releases.

- Keyboard fallback uses the active modal even without a focusable child. Pointer preview, propagation, returned effects and direct commands check one route. Capture cancellation and stale focus gains cannot transfer authority to a replacement.
- A group owns a layout's rectangle result before nested layout callbacks can reuse its scratch buffer. A copied child view cannot bypass a painter's write guard, including in a read-only callback or after abnormal exit.
- Form validation reflects current evidence for each field and the checked draft; comparison, ranking, availability and virtual-source queries cannot mutate the controllers they project. Reentrant resolver cleanup cannot close a newly opened dialog.
- Background failures settle the owning task or I/O endpoint; terminal startup and handover keep the raw mode and output writer with the actual display owner. Scoped image placement checks the destination as well as the transmission's lifetime.
- PTY session cancellation and EOF settle output waiters even after the leader exits; the test oracle polls no unrelated write as proof of repaint and separately bounds unfinished display atoms. Mermaid checks its source budget before scanning invalid or excessive input.

- A retained Surface view cannot address removed cells after resize. A native painter's borrowed writer expires on callback exit. An old pointer report cannot act on another document with the same revision or resume after its geometry changed during preview.
- Scene write confirmations publish the latest eligible admitted layout. Standalone compositors report `Wrote` between pure phases; `RootConfig.MaxPendingFrames` bounds outstanding input maps and a full budget refuses `Prepare` before painting. Invalidated bounds are unavailable until a new layout commits.
- Cancelled, unclaimed dispatcher work no longer creates a model change. Stopped ingress cannot accept more data or EOF. Session shutdown settles publication and attachment cleanup even if another callback exits abnormally.
- Transcript rows, selection, search and document state now use the same prepared evidence. Appearance callbacks cannot change retained match offsets; committed edit, document and theme notifications reach subsequent subscribers on interrupted delivery.
- A decoder's open line cannot rewrite finished output. At EOF an incomplete UTF-8 character follows the malformed text policy; incomplete escapes remain discarded. Mermaid diagnostic retention applies equally to direct writes and subprocess pipe copies.

- Scene construction revokes provisional attachments on interruption; notification delivery preserves order after reentry or interruption. Modal reordering and out-of-order dismissal preserve the focus of surviving layers.
- Editor cursors and lists read actual scene focus. Tabs, collection controls and form field painters publish coherent relations; meaningful slider configuration changes wake observers.
- Terminal handover and failed startup respect the current owner. Startup probe boundaries, escape deadlines, mouse coordinates, cell dimensions and bracketed IPv6 links no longer inherit unrelated input or state. Decoding replaces each invalid UTF-8 byte consistently across reads.
- Publication delivers terminal receipts after listener reentry. The command example propagates backpressure without losing a final line. The reading example displays final preparation failures. Mermaid follows the selected CLI installation; release tooling uses Go's parsed module identity.

- The [ownership review](https://github.com/Tangerg/oolong/blob/d84aad8a0b4ebced3c9c14af0d0e45f56a268a6e/docs/report/oolong-ownership-review-24aabeb.md) records the reproduced failures, API migration and verification scope for this pass.
- Runtime publication settles confirmed writes before classifying remaining receipts on failure. Ordered repaint reports refusal; ended byte ingress releases its queue reservation. Wrapped or joined cancellation errors preserve their failure outcome, and stale example producers cannot settle another run.
- Shared editors map peer carets and undo/redo through the actual edit, including repeated text. Element metadata and clipboard-ring continuation settle before subscriber callbacks. History owns typing groups across all views.
- Settings, panel, viewport and dialog content queries use their real scene attachment. Virtual windows support measurement without a builder and preserve the requested viewport through refinement.
- Markdown layout caches belong to immutable block sequences. Replacing a document during measurement cannot install stale geometry; combined row coordinates are checked before publication. Truncation suffixes obey the same terminal-text policy as retained source.
- Release checks resolve tags using the module's canonical forward mapping. Workspace generation preserves unrelated directives, and API comparison isolates published dependencies from the development workspace and selects the migration section per module.

- Inline shutdown drains its last accepted frame before admitting cursor cleanup. A writer with one frame slot no longer rejects cleanup merely because the final frame still occupies its capacity; drain failures retain their original cause and leave cleanup available.
- `scene.Element.ReadOnly` owns synchronous projection phases for both mounted and detached compositions. Transcript capture and element measurement reuse this boundary, so capture callbacks cannot mutate reading controllers, alter appearance slots, change geometry through another root or move the composition to another phase owner. Snapshot staging and refinement respect the same phase. Nested calls, panic and goroutine exit release only their own borrow; pending candidates settle before a new borrow starts.
- Release contract tests assert the module declared by the directory actually inspected by `gorelease`, avoiding false failures from macOS temporary-directory aliases and Windows shell path spelling. The selected module and unique release tag remain checked.
- Restore direct regression assertions for reference destinations and styles, retired transcript row limits, unsupported native publication, abnormal capture exits, startup colour depth and wrapped cancellation diagnostics. The [v2 regression audit](https://github.com/Tangerg/oolong/blob/d84aad8a0b4ebced3c9c14af0d0e45f56a268a6e/docs/report/oolong-v2-regression-audit.md) traces every 0.25.0 Fixed item to its current contract and tests.
- Grapheme segmentation isolates malformed UTF-8 bytes before applying Unicode
  boundaries. Truncated multibyte sequences no longer discard adjacent valid text
  or make byte-to-column coordinates disagree with the ASCII fast path. Drawing,
  wrapping, truncation and cursor movement retain the original byte offsets.

## [extensions/markdown/v0.26.0] — 2026-11-01

### Breaking API migration

#### markdown

- Change imports from `github.com/Tangerg/oolong/markdown` to `github.com/Tangerg/oolong/extensions/markdown`. The extension consumes the new `ui` core contracts.
- Replace `markdown.Stream` and its Feed / Open / Flush prefix protocol with `content.StreamDocument` plus complete immutable snapshot preparation through `markdown.NewRenderer`. Append changes source; End records EOF; Accept verifies identity, revision and finality. Final Markdown is equivalent to whole-source rendering regardless of transport partition.

### Fixed

- Keep layout caches with immutable block sequences and reject stale preparation. Preserve reference destinations across transport chunks and document replacement.
- Preserve the surrounding destination for image links, nesting order for list markers and quote rails, and the visible clip for thematic breaks. Decorative glyphs stay out of copied text, and diagnostics render terminal controls as text.

## [extensions/highlight/v0.26.0] — 2026-11-01

### Breaking changes

- Change imports from `github.com/Tangerg/oolong/highlight` to `github.com/Tangerg/oolong/extensions/highlight`. Highlighted lines use the new `ui/core/text` types.

### Fixed

- Preserve the complete source when tokenization fails, including failures while iterating tokens. Retain a trailing blank code row and use the shared Unicode segmentation policy.

## [extensions/latex/v0.26.0] — 2026-11-01

### Breaking changes

- Change imports from `github.com/Tangerg/oolong/latex` to `github.com/Tangerg/oolong/extensions/latex`. Formulas use the new `ui` drawing and text contracts.

### Fixed

- Preserve explicit control spaces and word boundaries in text mode, accept spaces before command arguments, and end comments on carriage returns. Rendering diagnostics quote terminal control characters.

## [extensions/mermaid/v0.26.0] — 2026-11-01

### Breaking changes

- Change imports from `github.com/Tangerg/oolong/mermaid` to `github.com/Tangerg/oolong/extensions/mermaid`. The module remains independent of the UI module and prepares PNG data through an installed official Mermaid CLI.

### Fixed

- Resolve the selected CLI installation's own entry point. Check source limits before scanning input and enforce diagnostic retention for direct writes and subprocess pipe copies.
- Verify rendering with the official CLI 11.17.1, including themes, authored colors, cancellation and process ownership.

## [extensions/ssh/v0.26.0] — 2026-11-01

### Breaking API migration

#### ssh

- Change imports from `github.com/Tangerg/oolong/ssh` to `github.com/Tangerg/oolong/extensions/ssh`.
- Replace `ssh.Run` with `ssh.Open` and an explicitly closed host passed to program configuration. Optional session services report unsupported capabilities and delivery errors.

### Fixed

- End window intake when input reaches EOF and settle reader failures at the owning endpoint. Deliver accepted bytes before source failure, including abnormal reader exits.

## [0.25.0] — 2026-10-22

### Fixed

- Inline finishing refuses pending output before changing the terminal anchor.
  A pending continuation can no longer resume from the wrong row and overwrite
  delivered output; refusal preserves accepted cells and the open row for flushing.
- Inline reflow preserves blank columns inside accepted output when a narrower
  terminal splits a row. Encoding a physical chunk no longer trims its trailing
  blanks and leaves characters from an earlier frame visible in those columns.
- Inline publication retains immutable cells until Flush lays them out at the current
  width and color depth. Queued rows wrap without erasing their last character or
  shifting the live-frame anchor; zero width keeps them queued until output can resume.
  An atom wider than the whole terminal refuses the flush with errors.ErrUnsupported
  before writing, preserving all accepted content for a retry at a suitable width.
- Repository checks resolve one physical root before comparing workspace and package
  facts. Running a standalone checkout through a symlink no longer produces a false
  module-membership failure.
- Transcript rejects an absolute row range that cannot fit in int before publishing
  any placement. Append, remeasurement and reflow now share one checked coordinate
  rule; saturation cannot make block extents disagree with the live row range.
- Failed transcript staging retains the previous complete placement even when a
  component recovers a measurement panic and completes its root frame. An unfinished
  layout can no longer commit a zero transcript and discard retained blocks.
- Presenter records writer acceptance and completion as monotonic watermarks.
  Completion reported during drawing survives the callback's return, so already
  completed output cannot leave future frames waiting for a receipt that was lost.
- ANSI scanning preserves both an earlier oversized-sequence refusal and a later
  visitor failure. Stopping delivery cannot replace a framing error already found
  in the same input chunk.
- Presenter waits for accepted output even when drawing also returns an error.
  The incomplete repaint remains pending, and its retry waits for the writer's
  completion receipt instead of queuing another frame behind unfinished output.
- Agent and streaming examples classify only bare `context.Canceled` as a clean
  cancellation. Wrapped or joined errors keep their diagnostics; cancellation cannot
  hide a backend, rendering or publication failure in the final status.
- Byte ingress and local or SSH input normalize only bare `io.EOF` to successful
  completion. A wrapped or joined error remains a failure, so an EOF branch cannot
  hide another source or transport error. Already accepted bytes still arrive first.
- Canvas drawing views share their owner's lifetime, including copies and child views.
  Publication callbacks cannot mutate a retained frame through a view, and expired
  views cannot change a delivered front buffer or another Append row.
- Program construction installs the startup color depth and ground before invoking
  the application builder, so inline output produced there uses the same immutable
  environment as later frames.
- Transcript remeasurement prepares every affected height before changing placement.
  A measurement panic or goroutine exit leaves the previous complete row space intact.
- Select and MultiSelect prepare option identity and required binding reads before
  replacing options or selection. Preparation failure retains the previous field;
  controlled answers remain solely with their accessor.
- Streaming Markdown retains published reference definitions for later blocks, so
  transport chunking cannot discard earlier link destinations. Open-tail rendering
  cannot commit incomplete definitions, and Flush or Reset releases the document's
  definitions without retaining published source or parser trees.
- Inline scrollback refuses native paint regions with `errors.ErrUnsupported`
  instead of silently dropping them. Transcript publication keeps refused images.
  The grid owns one complete Append across rows: refusal or an abnormal callback exit
  cannot publish earlier rows from that call. An empty continuation returns
  `io.ErrNoProgress`, and temporary drawing storage releases its payloads on return.
- Inline publication reports acceptance explicitly. A zero, stopped or known failed
  runtime refuses new output without drawing it; transcript retention releases only
  the accepted prefix and keeps refused blocks. Publication settles the original
  content, scroll, selection and sticky models even if a printer replaces view fields
  or a later call exits abnormally; it does not swallow the abnormal exit.
- Transcript placement claims one live frame owner even when its width is unchanged.
  Invalid frames, duplicate staging and competing roots cannot bypass the transaction
  by reusing existing placement; an aborted frame leaves committed geometry intact.
- Module inventory resolves both its workspace path and working directory to the
  physical repository, so invoking it inside a symlinked module cannot make Go reject
  that module as outside its own workspace.
- The documentation lockfile resolves Vite 8.3.5 within VitePress's declared range,
  incorporating the upstream development-server and editor-launch security fixes.

### Breaking API migration

#### core

- `grid.(*Inline).Finish` returns an error while accepted output is still queued,
  including output accepted after an earlier Finish. Flush that output before
  retrying Finish; refusal writes nothing and preserves the existing anchor.
- `grid.(*Inline).Resize` closes the open append row when the width changes. Pending
  continuations begin below already delivered output, and subsequent Append calls
  receive a fresh row. Do not carry an old column position across a width change.
- `present.Presenter` follows one writer lifetime, with increasing accepted sequence
  values. Start a new presenter when replacing a writer whose sequence starts over;
  completion receipts remain cumulative for the presenter's lifetime.
- `program.(*ByteIngress).CloseWithError` and terminal input preserve errors that
  wrap or join `io.EOF`. Use Close, nil or bare io.EOF for normal source completion;
  report wrapped or joined errors only when the source failed.
- Views from `grid.(*Screen).Frame` and `grid.(*Inline).Frame` expire at the next
  Frame, a size change, or the start of Flush or Inline.Finish. Print and Append
  temporarily exclude writes through retained frame views. Their callback views
  expire on callback return, including abnormal exits; copies and child views share
  that lifetime. Retain content and draw it into the next supplied view instead of
  saving a drawing view. Writes outside its lifetime now panic.
- `grid.(*Inline).Print`, `grid.(*Inline).Append`, `program.(*InlineRuntime).Print`
  and `program.(*InlineRuntime).Append` now return an error. Handle refusal before
  releasing source content. Nil means buffer acceptance; Flush or Run still owns
  reporting subsequent delivery failures. Zero or stopped runtimes return ErrStopped.
- `grid.(*Inline).Append` now takes `func(grid.View) bool`, matching the runtime
  callback: return true to continue on another row and false to finish. The grid
  accepts every row from one call together. Both Append operations return
  `io.ErrNoProgress` for an empty continuation and `errors.ErrUnsupported` for native
  paint regions; neither error accepts any rows from that call. Print also refuses
  native paint regions. Retain images in live frames or provide explicit cell content
  before transferring them to scrollback.

#### components

- `headless.(*Transcript).Append`, `headless.(*Transcript).Changed` and
  `headless.(*Transcript).Stage` panic before replacing placement when the absolute
  row range exceeds int. Ensure measured ranges fit, including the published prefix;
  an exhausted row namespace requires a new transcript lifecycle. Silent coordinate
  saturation is no longer accepted.
- `kit.Printer.Print` now returns an error: nil accepts ownership and an error refuses
  content. Update printer implementations to report their actual acceptance result.
- `kit.(*Transcript).Commit` now returns `(int, error)`. The count includes only the
  accepted prefix; a refused block and its suffix remain retained. Handle the error
  without retrying output that was already accepted.

#### ssh

- `Run` preserves wrapped or joined input errors containing `io.EOF`. Session
  readers must return bare io.EOF for a clean end, as required by io.Reader.

## [0.24.0] — 2026-10-12

### Fixed

- Pointer routers read geometry after cancellation and invalidate borrowed routes
  when a callback commits another frame. Reentrant focus, hover or input cannot
  deliver old coordinates, dismiss a newly placed modal or continue an old decline
  through replacement content. Declined presses do not acquire capture; aborted
  frames retain the committed route. PointerRegion.Handle now reports a superseded
  route as handled even if not delivered: wrappers may try another target only when
  both results are false, as the kit tab strip now does.
- A removed pointer recipient receives MouseCancel before hover leave, ending its
  internal gesture even when release arrives during its absence. The cancelled
  receipt remains until release so replacement content cannot inherit the gesture.
  Every reentrant pointer event revokes an older route, while a declined press
  can withdraw only its own receipt and cannot clear a newer capture.
- Help now occupies no row when none of its requested actions are bound. Composer
  and Form use Help's measurement and rendering instead of maintaining separate
  hint availability rules. Callers needing a blank row should allocate it explicitly.

## [0.23.0] — 2026-10-12

### Fixed

- Binding transfers prepare required reads and identity comparisons before publishing
  ownership. An abnormal exit preserves the old owner, history and validation;
  replacing an idle accessor does not consult its abandoned answer.
- Paragraph prepares link detection before publishing text or link policy. Detection
  failure preserves the previous text, links and layout; detection callbacks may
  read the last complete state but cannot reenter SetText or SetLinks.
- History publishes additions and walk movement after copying and equality succeed.
  A callback's abnormal exit preserves retained entries, the cursor and saved draft.
- Controlled Text settles its draft, revision and history against the accessor's
  accepted value when a write panics or exits its goroutine. An unreadable accepted
  value retains the pending settlement until the next semantic operation can read
  it. Abnormal exits propagate; an old write cannot overwrite a newer edit or binding
  during unwind.
- Filter prepares matching before publishing its source, text projection and pattern.
  A projection panic preserves the previous matches and cursor; projection callbacks
  cannot reenter SetItems or SetPattern.
- Controlled Select navigation submits proposals without advancing a private
  answer cursor. Rejected unavailable values consistently project the first option,
  and external choices reveal their row even when returning to index zero. Binding
  transfers and option replacements cannot revive an old local cursor's scroll request.
- Controlled MultiSelect answers remain solely with their accessor. Toggle and
  Reply submit private proposals, and reads project the accepted answer without a
  writable selection mirror. Local answers retain their own independent lifetime.
- Table prepares rows, cursor and sorting metadata before publishing a complete
  order. A comparison panic preserves the previous rows, comparator and order;
  comparison callbacks cannot reenter SetItems, SetLess, SortBy or ClearSort.
- Transcript pointer input uses the visible cells and targets of its committed
  frame. Replacing the presented content or selection, including an away-and-back
  replacement, cannot continue an old drag or click run; release still settles its
  original selection. Wheel input waits for a replacement Scroll to be presented.

### Changed

- Completion derives its open state directly from its candidate collection.

### Breaking API migration

#### components

- `headless.(*Select[T]).Sync` is removed. Controlled choices read their accessor
  directly; remove cursor synchronization calls. Use Validate to settle an initial
  unavailable answer. Replacing options offers the first remaining option when the
  bound answer disappears; a local cursor still preserves its clamped position.

## [0.22.1] — 2026-10-09

### Fixed

- Release dependency resolution uses the repository's immutable tags for Oolong
  modules while retaining checksum verification for other dependencies and
  downloaded toolchains. Failed dependency updates preserve their original
  diagnostics. This completes the partial v0.22.0 release without moving its
  existing core and mermaid tags; upgrade all public modules to v0.22.1 together.

- Pinned lint, reachability, API comparison and vulnerability checkers understand
  Go 1.27.2 export data. CI keeps the language-floor and current-patch matrix
  and every existing check; release compatibility uses the same API toolchain.
- The asynchronous terminal Writer ends admission and accounts for every accepted
  frame when its destination exits the writing goroutine without returning.
  It releases queued payloads and reports the interruption through its existing
  failure and progress boundary, so Run returns the cause instead of waiting for input.
  The SSH reader similarly delivers accepted input before closing its event stream
  with an interruption error when the session Read exits without returning.
- Command-backed output keeps process waiting and pipe collection with `exec.Cmd`.
  The run example and API ledger stop collecting inherited output pipes one second
  after process exit or cancellation instead of waiting indefinitely for a descendant.
  Incomplete collection reports an error; the run example still delivers accepted
  bytes before final completion.
- The streaming example replaces its open Markdown projection even when it is
  empty, and source completion finishes an existing transcript tail even when
  Flush produces no visible blocks. Empty comments cannot leave stale text or
  block later scrollback publication. Streaming and agent examples use the open
  document itself as the sole record of that tail's lifetime.
- Field focus reception has its own lifetime, shared by Text, Select, MultiSelect
  and Confirm. Answer normalization or a newer edit cannot refuse a parent's focus
  notification. A later focus transfer revokes an old blur check before it starts,
  including an away-and-back transfer; repeating the same focus state does not
  create a new one. A started check still belongs to its checked answer.
- Architecture checks derive module membership from `scripts/modules.sh` for
  import attribution, manifest coverage and the shared language floor. Dependency
  grants govern imports only; they cannot declare a second module inventory.
- ANSI Scanner transfers buffered input to the active scan before visiting it.
  Completed pieces cannot remain pending or replay after a visitor panic. An active
  visitor cannot independently Feed or Reset the same scanner.
- Terminal title and native-progress restoration records advance only after writer
  admission. A refused title cannot create a stack pop or replace the accepted title;
  a refused progress clear cannot erase an existing cleanup obligation.
- Programtest Host input owns admission and its stopped transition. Close waits for
  one shared settlement and preserves writer delivery failures on repeated calls.
  Send routes resize events through Resize; size and ordered resize admission change
  together, and refused input cannot change reported geometry.
- Runtime capabilities share the program's task-queue lifetime. Run completion or
  builder failure revokes retained Clipboard, Session, Images and InlineRuntime
  operations, including when the supplied host remains open. Environment samples
  startup facts once before application construction; components and canvas use
  the same immutable record, which remains readable after Run.
- Screen and Inline keep composition and settlement exclusive through drawable,
  append, painter and writer callbacks. Reentrant canvas mutation cannot replace
  scratch rows, pending output, frame buffers or terminal anchors. Abnormal private
  composition is invalidated for retry; an abnormal destination write permanently
  ends publication because its externally written prefix is unknown.
- Host handover claims cover interface preparation before any child runs or modes
  change. A refused nested handover cannot draw an inline interface over the child
  that already owns the terminal.
- PTY Close preserves reader, process and teardown errors. Group termination never
  degrades to killing only the leader, and a failed termination does not wait
  indefinitely for that process. PTY EOF rules no longer suppress process errors.
- Child input that changes its routing attachment or outer focus consumes the old
  key or action, even after an away-and-back transition. Container, Tabs, Viewport,
  Stack and framed parts cannot apply that old decline to the replacement scope.
  Root uses the identity of its committed tree, preserving ordinary bubbling while
  a replacement is still pending.
- Markdown Stream owns unpublished source and cache throughout rendering. Renderer
  callbacks cannot replace either through reentrant stream operations; a renderer
  panic releases the active operation without discarding the unpublished source.
- Terminal Hand claims one handover lifetime before changing modes or parking input.
  Nested and concurrent calls cannot replace its reader latch or reacquire another
  child's terminal. A session closed by the child is not resumed afterwards.
- Search results carry their submission lifetime through delivery to the event
  owner. Repeated query text, corpus or mode changes, clearing, nil transcripts and
  Close invalidate old results, including ones already taken from Results.
- Writer admission is the sole authority for accepting output. Refused calls return
  zero without reserving a frame sequence; only the FIFO worker settles accepted
  frames. Terminal and SSH clipboard operations report actual admission, and a
  refused read cannot authorize a clipboard answer. Terminal directory reports,
  image transmission and release return the writer's cause instead of false success.
- Controlled field validation checks the state its binding actually accepted. A
  refused canonicalization cannot validate a one-line, available-choice or set
  projection while leaving a different invalid value in application storage.
- Field binding references are private. Construction supplies one accessor through
  Config; SetBinding is the sole ownership transfer, revoking old commands, key
  sequences and validation. Text also abandons the old selection and history, so a
  clipboard or normalization callback cannot apply an old edit to a new owner.
- Select and MultiSelect settle projections from the current owner after accessor
  callbacks, including transfers to local state. Select compares the live answer
  before writing instead of caching a second acceptance record. MultiSelect stops
  commands superseded during normalization and does not resubmit an unfinished
  normalization from a reentrant Sync.
- Field checks cannot publish a result for an answer changed by their callback,
  including a caller-written accessor change. They return ErrValidationSuperseded
  and retain the last published result.
- Form submission retains field-owned validation receipts through later field and
  form callbacks. An answer change or a newer validation invalidates its receipt;
  the interrupted submission cannot publish a cross-field result or call Done.
- Field validation and spoken replies share one publication owner. Reentrant checks
  or replies revoke the interrupted result, including parsing errors. Form collection
  replacement, additions, cancellation and newer submissions revoke the old submission before
  another check or completion callback can run.
- Controlled Text settles an offered edit before a reentrant operation can change
  its cursor, history or answer. The interrupted call cannot roll back a newer cursor,
  overwrite a newer edit or offer that edit a second time. Cut removes only the
  unchanged content and selected range accepted by its clipboard callback.
  Transferring Text to another accessor discards the old owner's undo history and
  cannot settle a newer edit using the previous accessor's result.
- Completion acceptance stops if resolver cancellation installs a newer offer while
  closing the old one. The new candidate and token cannot inherit old acceptance.
- Pointer routing publishes the proposed recipient before invoking child input.
  Reentrant presses and releases revoke the interrupted proposal; a new press sends
  cancellation to the previous control, including a pending recipient. Root,
  Container, PointerRegion and Stack share one capture transition. Stack base and
  modal routing no longer keep separate competing capture state.
- Root, Container, PointerRegion and Stack reject new input in clipped parts of
  their committed frames while preserving an accepted gesture outside those bounds.
- Filter and Table cancel old key resolvers after the complete derived collection
  and cursor replacement. Filter reads no longer rebuild its match projection;
  the source and pattern setters are its sole rebuilding boundary.
- Settings and Stack stop interrupted key dispatch when a context reset starts newer
  matching. Cancellation cannot consume that newer sequence with the older key.
- Agent review screenshot tests use virtual time, so scheduler load cannot change
  their animation frame or elapsed-time label.
- Field wrappers forward pointer lifetime events to their inner editor or list.
  Outside releases, new presses and blur end the accepted gesture. Presses and
  wheels use the control's committed visible area, including horizontal clipping.
- Aliased attachments to one pane do not issue competing focus notifications in
  Container, Tabs or Stack, including a base shared with the top modal.
- Focus loss and collection replacement revoke matching before mutation and invoke
  the old resolver cancellation after the coherent change. A reentrant cancellation
  cannot restore an older focus or overwrite a newer collection. Stack keyboard
  routing reads its focus holder and admits keys only after that holder is presented.
- Keymap callbacks that cancel, replace or reenter a matcher revoke the interrupted
  dispatch. A resolver cancellation cannot erase its newly installed sequence.
- Presenter consumes only the requests present before drawing. Callback requests
  remain pending for the next frame, including full repaints and failed draws.
  Throttled callback requests pace from the frame being composed; a failed draw
  retains the earlier request's deadline rather than waiting behind a newer one.
- Transcript retires each accepted block before publishing another, so later
  callback failure cannot restore already accepted output. Storage compaction
  follows the complete commit and releases every retired payload reference.
- Focus transfers publish their holder before child callbacks. A replacement or
  outer focus change during notification cannot revive an interrupted child; a
  click cannot activate an attachment removed by its focus callback.
- List dragging requires an accepted primary-button press. Routers invalidate the
  previous child's hover when the route changes, preserving an accepted capture.
- Markdown streams retain parsed list and quote containers across blank lines, so
  transport chunks do not change loose ordered-list numbering.
- Terminal and SSH input preserve read-completion timestamps through backpressure
  and end-of-input draining. Stream deadlines settle ambiguity by arrival time.
  Expiring an oversized control string also settles its trailing escape.
- Quoted HTTP, HTTPS and www destinations retain URL classification and bypass file
  existence checks. Formula fallback rows use the same printable text as drawing;
  escape scanning advances once through each source byte.
- Dependabot discovers Go manifests instead of maintaining a separate module list.
  Documentation lint uses the markdownlint API and native Node globbing, removing
  the CLI's vulnerable dependency chain and its package overrides. The math
  extension's KaTeX resolution uses the upstream security release 0.18.2 until the
  extension accepts that fixed series itself; remove the scoped version constraint
  when its dependency range does so. No advisory findings remain, and the audit
  threshold is unchanged.
- `headless.Pointer` declines a release that explicitly names another button and
  keeps the current capture. Root, Container, Stack and PointerRegion retain that
  same button association when routing the rest of a gesture. `ButtonNone` on release
  ends the current capture. Dragging outside and back keeps its existing click contract.
- Editor and Transcript text selection keep a left-button drag active when another
  button is released. They end the drag only for a left or unspecified release.
- List pointer selection uses its committed visible rectangle as well as its row
  projection. Points beyond either horizontal edge or a frame's clip cannot select
  hidden rows.
- The composer example retains complete drafts in History. Two paste chips with the
  same displayed label keep their own payloads; a text-keyed attachment map no longer
  overwrites the older entry.

### Added

- `term.ErrHandoverActive` identifies a refused nested or concurrent Hand call.
- `headless.Result.Current` is a pure receipt for Search's latest submission. Check
  it on the transcript owner immediately before applying an asynchronous result.
- `headless.ErrInvalidBinding` reports an owner that rejects normalization and retains
  a value outside the field's domain. Validate and Reply cannot approve that projection.
- `headless.NewText`, `headless.NewSelect`, `headless.NewMultiSelect` and
  `headless.NewConfirm` accept the corresponding Config structs. SetBinding transfers
  an existing field to an accessor or retains its accepted answer locally with nil.
- `headless.Field.Validation` returns a pure receipt for the last successful field
  check. It becomes invalid when another check begins or its answer is no longer current.
- `headless.ErrValidationSuperseded` distinguishes an interrupted Validate or Reply
  from a published validation failure. The field retains its last published result.
- `input.MouseCancel` ends a routed pointer gesture without a release or click.
  Built-in controls end dragging or capture when they receive it.
- `keymap.Matcher.Reset` scopes a consumer transition between abandoning matching
  and canceling the old resolver. Cancellation cannot erase new matching installed
  during the transition. Stateful focus and collection owners use this boundary.

- `input.MouseLeave` is a router-generated hover invalidation event. Pointer retains
  its accepted gesture and completed click when it receives that event.
- `input.Mouse.Drags` matches drag reports to the captured button, including an
  unspecified button. Pointer, List, Editor and Transcript share the same rule.
- `input.Mouse.Releases` owns matching a release to a captured button, including an
  unspecified release. Pointer, routing and text selection share that event query.
- `headless.List.Hit` and `headless.Filter.Hit` query the last committed frame without
  moving the selection or scroll position. Filter returns a matched-result index.
  Replacing a collection invalidates its old hits until the next committed draw.
- `program.Dispatcher.Invoke` gives workers completion and error acknowledgement on
  the existing owner queue. Cancellation can withdraw unclaimed work; claimed work
  finishes before the caller returns. Callback panic still unwinds the program while
  releasing the waiter with `program.ErrInvocationAborted`. Invoke is worker-only and
  does not acknowledge terminal frame delivery. `Post` remains non-blocking.

### Changed

- Renderer callbacks may read Stream.Look, but calling Feed, Open, Flush, Reset or
  SetLook on the same Stream during rendering now panics. Render a separate stream
  or schedule source changes after the current rendering returns.
- History stores generic values with explicit clone and equality policies. Capacity,
  traversal, draft restoration and search share one implementation. Applications own
  empty-message rules, persistence and the meaning of attachment identity.
- Repository examples and the English and Chinese guides use the new contracts.
  Downstream applications must migrate their own history and completion-wait code;
  their operation, session and activation policies remain application-owned.

### Breaking API migration

#### components

- `headless.Result` includes private submission ownership. Use keyed literals for
  manually constructed values; they are never current. Results received from Search
  must pass Current on the event owner before application. Query is display text,
  not request identity; a nil transcript now cancels earlier work.
- `headless.Field.Validation` adds the required `Validation() func() bool` method.
  Custom fields return nil
  without a current successful check; otherwise return a pure receipt bound to that
  check and answer. A later Validate or Reply must invalidate older receipts. Form
  uses the receipts to reject answers changed after their individual checks.
- `headless.Text.Value`, `headless.Select.Value`, `headless.MultiSelect.Value` and
  `headless.Confirm.Value` are removed. Construct controlled fields with NewText,
  NewSelect, NewMultiSelect or NewConfirm and their Config.Value. Replace bindings
  through SetBinding. A transfer cancels old key sequences and validation; Text
  starts a new history and clears its selection. Accessors need no identity or
  comparability requirement because the transfer boundary owns their lifetime.
- `headless.(*MultiSelect[T]).Sync` now returns bool, reporting whether normalization
  retained ownership through accessor callbacks. Update method values and interfaces;
  false revokes any further dispatch belonging to the interrupted operation.
- `headless.(*Completion).Dismiss` now returns bool. A newer Offer or Dismiss during
  resolver cancellation returns false; consumers must then stop operations tied to
  the dismissed offer. Update method values and interfaces to the result-bearing
  signature. Validate and Reply may return `headless.ErrValidationSuperseded`, and
  Form Submit returns false after collection replacement, cancellation or reentry.
- Field checks also return `headless.ErrValidationSuperseded` when their callback
  changes the checked answer. MultiSelect Do and Toggle return false if Sync starts
  a newer semantic operation before dispatch; Handle consumes that interrupted event.
- Custom pointer controls must handle `input.MouseCancel` by ending their current
  gesture without activation. Routers send it before a replacement press, including
  when the previous press's handler is still running. `Pointer.Handle` handles it
  directly; `MouseLeave` continues to invalidate hover while retaining capture.
- Filter's text projection must be pure and stable until the next SetItems. SetItems
  and SetPattern publish the complete matches; reads and drawing only observe them.
- Stack key and paste events are admitted only when the current focus holder is
  presented. After Push or SetBase, input cannot mutate the blurred old child or
  dismiss an unseen replacement before the next draw. Pointer input uses committed
  geometry.

- `headless.(*Transcript).Commit` callbacks may only read the transcript; Append,
  Changed, Finish, Stage and nested Commit panic during publication. If a callback
  exits abnormally, its output result is unknown and this transcript cannot be
  reused for mutation or publication. Each earlier accepted block remains retired.

- `headless.Stack.Push` rejects `DialogContent`, including embedding wrappers, with
  a panic before insertion. Use the owning Dialog's Show, Dismiss and Sync methods;
  independent insertion would create a second owner of dialog membership.
- Custom pointer controls receive `input.MouseLeave` when routing moves away. Clear
  hover on that event without canceling accepted capture. List drag handlers now
  decline a drag without an accepted primary-button press.
- `headless.History` is now `History[T]`. Use `NewHistory(HistoryConfig[T]{...})` to
  configure `Clone`, `Equal` and `Limit`. `Clone: nil` uses assignment and is suitable
  only when sharing referenced data is safe; mutable payloads need a deep clone.
  `Equal: nil` retains consecutive duplicates. For strings, select
  `Equal: headless.Equal[string]`; use `Clone: strings.Clone` when retained substrings
  must release their backing storage. Empty values are recorded: filter application
  empty submissions before calling Add.
- `headless.(*History).Add`, `headless.(*History).At`, `headless.(*History).Back`,
  `headless.(*History).Forward` and `headless.(*History).Cancel` now accept or return
  the retained value type. A returned draft transfers ownership back to the caller;
  retained entry reads use the configured clone.
- `headless.(*History).Recall` now takes a read-only text projection and returns
  `Recalled[T]`. String callers pass `func(s string) string { return s }`.
  `headless.Recalled` and `headless.Recalled.Entry` carry the original value type;
  `At` offsets refer to the projected search text. Remove text-keyed payload maps
  and duplicate history cursors when adopting the typed history.

#### core

- `ansi.Scanner.Feed` and `ansi.Scanner.Reset` now panic if called by that scanner's
  active visitor. Feed consumes its buffered input before invoking visitors, and an
  abnormal visitor exit discards the remaining input just as a returned error does.
  Schedule further input or reset after Feed returns; Pending remains a pure read.
- `programtest.Host.Send` applies Resize events through the validated Host.Resize
  transition. Inject malformed transport geometry with a custom program.EventSource;
  the normal test host refuses it. Host.Close now reports delivery failures as well
  as teardown failures, including on repeated or concurrent calls.
- `program.HandoverHost.Hand` and `term.(*Terminal).Hand` now take
  `(prepare, run func() error)`. Implementations claim exclusive ownership before
  prepare, retain interface modes through preparation, and restore before releasing
  the claim. Return preparation errors without running the child. Direct terminal
  callers with no preparation pass nil; `program.Session.Hand` keeps its signature.
- `program.Runtime` owner operations and retained `program.Clipboard`,
  `program.Session` and `program.Images` become inert after Run or builder failure.
  `program.Environment` and Runtime.Environment retain immutable startup facts
  rather than querying a live host. Cleanup
  that must outlive Run uses the explicitly owned Host or Terminal. The Mermaid
  example releases its images through that host before closing the terminal.
- Screen and Inline mutations during publication callbacks panic. Callbacks may
  read the canvas and draw into the supplied view; defer new canvas operations
  until the enclosing publication returns.
- `clipboard.(*Channel).Request` now takes `(sel Selection, send func(string) bool)`
  and returns bool. The callback synchronously admits the encoded sequence without
  waiting for delivery or reentering Channel. Only true creates a live request;
  callers no longer arm ownership separately from transport admission.
- `term.(*Writer).Queue` returns zero on refused admission; the caller retains its
  bytes and Err reports the cause. Queued counts accepted frames only. Custom
  `program.FrameWriter` implementations must expose a non-nil Err before returning zero.
  Terminal ReportDirectory, Transmit and ReleaseImage return that cause, and a
  refused Transmit returns no image handle. Success means queued, not delivered.
- `keymap.(*Matcher).Reset` returns whether matching remained current through the
  transition and cancellation. Input dispatch must stop when it returns false;
  setters may ignore the result after their complete state replacement.
- `clipboard.(*Channel).Answer` now takes `(params string, at time.Time)`;
  `input.OSC.Paste` takes `(channel *clipboard.Channel, at time.Time)`. Pass the
  transport read-completion time rather than the time of decoding. Request
  eligibility is the half-open interval from its issue time to its deadline.
- `present.(*Presenter).Present` panics on reentry during its draw callback.
  Requests from that callback belong to a subsequent frame.

- `grid.(*Screen).Flush`, `grid.(*Inline).Flush` and `grid.(*Inline).Finish` preserve
  the first destination write failure and reject later publication with that error.
  Invalidate cannot recover an unknown partial terminal write. End the session and
  let the host decide how to start a new one. Failures while composing private bytes
  before writing remain retryable. Frames establish a closed OSC 8 hyperlink baseline.
- `term.(*Writer).Err` reports `term.ErrClosed` on refused admission after a clean
  Close, preserving any earlier destination error. A program with undelivered
  accepted output returns the failure.
- Custom `input.Stream` drivers must record Feed's timestamp when the read completes,
  before queueing it, and pass the final read time to Flush. Data and end-of-input
  must preserve read order. Arrival at or after a pending deadline settles the old ambiguity
  first; Expire before DueAt leaves it pending.

## [0.22.0] — 2026-10-09

### Release status

Only core and mermaid were tagged before dependency resolution stopped: the
release script globally disabled checksum verification, which prevented the
Go 1.27.2 toolchain from starting. These immutable tags remain available; no
complete v0.22.0 release train was published. The full changes and API migration
ledger are included in v0.22.1 above.

## [0.21.0] — 2026-09-24

A second, third and fourth repair pass over the same audit. A review of v0.20.0 found
18 of its 55 defects still open, plus six the repairs themselves introduced or left
behind; a review of the repairs for those found two of them closed only halfway, and
five further things they had left; a review of those found two more. Every one is
fixed here, each with a test that fails against the behaviour it replaced.

The recurring shape is the same one as before, one level further in each time: a fix
that answered the case it was shown rather than the question it was asked. A bound
that refused a sequence and then forgot where the sequence ended — and then forgot
how far into its own syntax it had got. A transfer that could be interrupted but not
superseded. A configuration copied at the operations somebody thought of. A line
scanner that stopped deciding where a cut was allowed but went on deciding where one
would be offered. And, at the end, the same mistake at two different seams: a rule
applied where it was convenient rather than where the fact it decides lives — which
characters a line has, settled one span at a time, and a frame a session will not
carry, said in the one way that also means the session is gone.

### Changed

- `text.Wrapped` carries the `Gap` a break consumed. A copy of wrapped text is its
  rows and the gaps between them put back together, and the gap used to be read out
  of the line — between one row's end and the next row's start, which is exactly
  where laying it out puts everything it decided not to lay out. A control character
  dropped from a row landed in the space beside it, so copying a rendered answer
  reassembled the escape sequence the terminal was never shown.
- `text.Line.Wrap` and `text.Line.Truncate` return text that could be drawn in the
  cases they used to return the line itself: no width to break at, nothing to lay
  out, and nothing cut. A block that does not wrap hands its rows back through the
  last of those. Which characters a line has is settled for the whole line, so a
  style boundary falling inside one — which a reader cannot see and a caller is free
  to write — cannot decide that it is two broken ones instead.
- `term.Writer` tells a destination that refused a frame from one that went away. A
  destination returns the new `term.ErrFrameRefused` to say it wrote none of the frame
  and can still take the next; anything else abandons everything queued behind it,
  which is what a half-written stream deserves and what the sequences giving the
  terminal back do not. `term.Writer.Written` accordingly stops at the last frame that
  arrived rather than the last one that went out.
- `ssh.Run` takes the session a server hands it by default and refuses one whose PTY
  the server allocated, which is the opposite of what v0.20.0 did. `AllocatePty`
  starts copying the channel into that terminal, and draining its window changes,
  before the handler runs; the default handling starts nothing and only rewrites a
  line feed on the way out, which a frame drawn on the alternate screen does not
  contain. v0.20.0 refused the mode that works — see the migration note.
- `input.Stream` owns its parser and is handed over whole. A startup probe used to
  hand on a bare parser, which carries half a sequence but not the moment its
  ambiguity runs out, so an Escape pressed during startup was still ambiguous when
  the next keystroke arrived.
- `ansi.Scanner` consumes a sequence it refused for its length to the end of that
  sequence, over as many chunks as that takes, and delivers none of it. Forgetting it
  instead put the scanner back in ordinary text at whatever byte the next read began
  with.
- `markdown.Stream` asks the parser whether a cut is allowed and no longer has an
  opinion of its own. Its line scan proposes a cut at a blank line and nothing more:
  tracking fences approximately meant three lines that only looked like one — an info
  string with a backtick in it, a run of backticks inside an HTML comment, a closing
  fence indented under a list item — left it believing it was inside a block of code
  that nothing in the document could close, and from there it offered no cuts at all.
- `headless.Editor` refuses a label that cannot offer a boundary at either end. Only
  the front was checked, so a label ending in a prepended mark took the separator
  after it into its own cluster.
- `headless.Editor` drops an element whose boundary an edit has put inside a grapheme
  cluster. Such an element cannot be stepped over or taken whole, which is the
  fragment the type exists to prevent: the text stays exactly as the edit left it, the
  element is gone from `Elements`, and undo restores both. `headless.Element` says so.
- `latex` refuses a control sequence it does not implement in every glyph
  repertoire, `Glyphs.Plain` included. Plain says how a symbol this package has is
  spelled and not that every control sequence is one.
- `ptytest.Session.Close` ends the whole process group whether or not the program is
  still running. A child that exited having left something of its own behind left it
  in the same group and holding the same terminal.

### Fixed

Terminal and protocol:

- `grid.Inline.Flush` keeps the anchor it was written from when the write does not
  reach the terminal. Adopting it while composing made a retry climb out of the block
  and rewrite finished output above it.
- The startup probe settles an Escape by time, exactly as the pump does afterwards.
  The probe's own wait and the escape grace are separate deadlines and it now wakes
  for both.
- A sequence too long to carry no longer reads differently for having arrived in
  pieces. Refusing one used to forget where it ended, so its body was delivered as
  text; keeping only its introducer then forgot how far into its own syntax it had
  got, so the byte that proved a control sequence malformed was read as an ordinary
  parameter and what followed it was swallowed.
- A control sequence becomes a keystroke only when its whole parameter section is
  readable. Checking each group where it is read left the groups a key form does not
  read unexamined: an extra group, a colon-separated field, and the bracketed-paste opener all
  passed unreadable numbers through.

Components:

- A focus transfer interrupted by a synchronous `Focus` callback abandons what it had
  left to say, in all four owners that make one. Its last words were the ones the
  widgets kept, so a tab selected from inside the transfer ended up beside a pane
  that held the keyboard, and two children believed they had it at once.
- A controlled `Text` whose owner normalizes its own write no longer reads the
  difference as somebody else having replaced the value. One keystroke became an
  adoption: the cursor at the end of the line, the undo history gone, and the
  revision counted twice.
- `headless.Table` carries its configuration into its list at every forwarded
  operation. Cursor movement was the one that was missed, so a table told to wrap did
  not wrap until something had drawn it.
- Ordinary editing beside an atomic element can no longer leave its boundary inside a
  grapheme cluster.

Content:

- A stream's cut no longer splits a fenced block the top-level syntax cannot see:
  a fence opened on a list item's own line, and backticks indented inside a block of
  code, both ended it four lines early and turned a code literal into emphasis.
- A quotation's bar stands in the quotation's columns on every row. A quoted list
  item that wrapped drew its bar underneath its own second line.
- A table's rule fills its column exactly. A divider glyph two columns wide left a
  remainder, and every separator after it stood left of the one on the rows it
  separates.
- The guard on LaTeX rendering's growth measures bytes rather than allocation count,
  which is the only form in which the defect it was written for was ever visible.

Transports, harness and examples:

- An Oolong program runs over SSH again, and the three facts it needs — sole reader,
  sole window consumer, exact bytes — are shown against a real server and a real
  client, by comparing what the transport was handed with what the client received.
  A frame carrying a line feed of its own, which only a `grid.Painter` can produce,
  is refused with the new `ssh.ErrLineFeed` rather than carried with a carriage
  return added to it.
- Closing a `ptytest` session ends what the program left behind after it exited.
- The dashboard's slider answers the press that landed on it, and the agent's review
  pane scrolls the change under the pointer and leaves the change a row on a short
  terminal. All three staged a pointer region from a child frame's own bounds, which
  begin at zero.
- The composer keeps an unsent draft's attachments through a walk of the history,
  binds a recalled entry's attachments by where they were rather than by looking for
  text that reads like one, and gives the draft back with the words it had — the
  separator an inserted chip writes is not one the draft never contained.
- More of the same answer does not take a reader who scrolled up back to the end of
  it; an answer whose last piece renders to nothing still ends, which is what lets
  everything after it reach the terminal's own scrollback; and text that turned out
  to be the beginning of an HTML comment stops being on the screen once the comment
  closes.
- The gate in `CONTRIBUTING.md` fails when a module fails or when `go work sync`
  itself does, and watches everything that command writes rather than the one file
  whose name matches it.

### Breaking API migration

#### core

- `input.StreamConfig.Parser` and `input.(*Stream).Arm` are removed. They existed so a
  startup probe could read the terminal before its stream existed and hand the parser
  on afterwards, and that seam is what made a probe decode without any of the
  decisions a stream owns. A transport that read before its stream existed should
  make the stream first and read through it; there is no longer a way to build a
  `Stream` around a parser that is already holding bytes, and therefore no longer a
  way to be handed one whose waiting nobody is doing.

#### ssh

- `ssh.ErrLineFeed` is new. A frame containing a line feed that is not the second half
  of a carriage-return pair is refused, because the session would carry something else
  instead. Only a `grid.Painter` can put one in a frame; one that moves the cursor by
  asking the terminal to, rather than by writing the byte that means it, is unaffected.
  The refusal costs the frame and nothing else: the channel still carries everything
  after it, so what `Run` turned on in the client's terminal is still turned off before
  it returns.
- `ssh.ErrEmulatedPTY` is removed and `ssh.ErrAllocatedPTY` takes its place, refusing
  the opposite mode. v0.20.0 refused a session whose PTY the server emulates, which is
  what `charm.land/ssh` does by default — so `Run` refused every ordinary session and
  accepted the one the library was already reading. A server configured with
  `charm.land/ssh.AllocatePty` must stop doing so; nothing else changes.

### Internal

- The comments were cut back to what a reader cannot get from the code. Comments that
  restated the signature above them are gone, and the multi-paragraph package and type
  documentation is the contract and the constraint behind it, without the retelling.
- The complexity gate was set at a bound nothing reached, so it recorded one rather
  than holding one. `gocognit` is 20 and `gocyclo` 15, and the twenty-three functions
  over the new line were each doing more than one job; each is now split along a seam
  that was already there.
- A type's methods live in the file that declares it. Twenty-three types had theirs
  scattered across their package; the three still split are `Terminal`'s resize
  watcher, `terminalOutput` and `waker`, which have one implementation per platform.

## [0.20.0] — 2026-09-24

A repair release. An external audit of v0.19.0 reported 55 defects; this release
addressed 54 of them. A later review of the released code found 18 still open — see
the section above, which fixes them.

### Changed

- `ansi.Limit` is the whole 21-bit space a Unicode code point fits in. The previous
  bound stopped below U+10FFFF, so a Kitty key report from the top plane was refused
  as malformed.
- `ansi.ErrSequenceTooLong` bounds the sequence and not what a scanner happens to be
  holding. The bound used to be measured against the retained suffix, so the same
  bytes were refused when they arrived in pieces and accepted when they arrived
  whole — a scanner's answer must not depend on where the read split.
- `headless.Table` holds its list instead of embedding it. An embedded list gave
  every caller a second way to replace the rows, and a caller who took it left the
  header saying they were sorted by a column they were no longer in the order of.
- `ssh.Run` refuses a session whose PTY the server emulates, with the new
  `ssh.ErrEmulatedPTY`. Such a session rewrites every newline written through it,
  and a frame is exact bytes.
- `ptytest.Session.Close` ends the whole session it started, not only its leader.
  Anything the child left running held the terminal open, which is also what left
  the transcript reader's own read with nothing to end it.
- `Editor.SetMask` requires a mask that is still itself when written twice in a row.
  A mask judged on its own could join a copy of itself — two regional indicators are
  a flag — and draw fewer clusters than the text had characters.
- `Block.BlankBefore` documents what it is: the block's own spacing. Whether
  anything precedes a block is the composer's to know, and a stream settles that one
  piece at a time.
- `ptytest.Config.Env` documents os/exec's rule rather than contradicting it: nil
  inherits, and any other value replaces — an empty non-nil slice included.

### Fixed

Terminal and protocol:

- A startup probe spends one budget on asking and being answered. The write had no
  deadline of its own, so a terminal that never drained could hold the exchange open
  while no owner existed to give raw mode back.
- The probe stamps what it decodes with when it arrived. A key pressed before the
  terminal answered reached the session with no time on it, and a double-click, a
  trackpad's run of wheel reports and a two-chord binding are all decided by time.
- The resize subscription is taken out before the opening size is measured. Anything
  that happened in between — which is the whole of the probe — went to the default
  signal handler and was ignored.
- The terminal's last known size has one owner. Taking the terminal back from a
  child measured it again without telling the watcher, so a change back to the size
  the watcher still remembered read as no change at all.
- An inline block records that it has been finished only once that reached the
  terminal. A failed write made the failure permanent: the retry had nothing left to
  send, and the cursor stayed hidden.
- Cursor-key and shift-tab reports are decoded from the whole report. Reading the
  modifier group alone let a sequence this package cannot read fire a key nobody
  pressed.
- `Parser.Pending` counts an open paste and a string still being read. Their bytes
  are consumed into the payload rather than left in the buffer.
- A clipboard answer is judged empty after decoding. Base64 ignores line breaks, so
  a payload of one newline became a paste that cleared the selection the user had.
- The graphics protocol reads `i=0` and `p=0` as "not given", and every operation
  used to accept them: a transmission nothing can name, a placement nothing can remove, and
  a deletion aimed at whatever the terminal took an unnamed image to be.
- "No frame after the transport is known unusable" is enforced at the publication
  edge rather than at some of the places that publish one.
- Flex floors are minimums rather than shares. Applying them after the weights made
  a slot's minimum depend on where it sat in the row.
- SGR dispatch reads the private marker, so XTerm's `CSI > Ps m` no longer arrives
  as style.

Components:

- Focus is settled in one place. Three owners shared the rule and three kept their
  own; the part every copy got wrong or right by accident was the first report,
  which is never empty — a widget with nothing above it assumes it has the keyboard.
- A transcript's press that supersedes a release the terminal never sent ends the
  gesture it supersedes instead of forgetting it.
- A field answers the release that ends a selection dragged out of it. Dropping it
  left the editor believing a selection was still being made, so the next drag
  across the field went on extending it.
- An atomic element begins where a cell begins. It could start inside a grapheme
  cluster, so its first cell was shared with a character it did not own and removing
  it left a mark behind.
- A paragraph's row cap keeps what the wrap swallowed at the break above the row it
  ends with. Copying a capped paragraph ran its last two words together.
- A pinned transcript header shows the selection it can take.
- A tree indents by the width it was given. The default was written as a floor, so a
  caller asking for one column got two.

Content:

- A quotation keeps its bar through a list, and a list its mark inside a quotation.
  The mark replaced the bar, so every item of a quoted list lost it and the list
  drifted left by its width.
- Streaming commits again after a block of code opens. A fence following a blank
  line cleared the pending cut instead of taking it, so every feed re-parsed the
  answer from the top. Fences indented past three spaces — which is every fence
  inside a list item — are recognised, so a blank line inside one can no longer
  produce a cut that splits a code literal.
- An ordered list keeps the number it starts from, zero included.
- A list item with nothing in it keeps its mark.
- A table's rule is as wide as its column: the divider is filled by column rather
  than repeated by count.
- An autolink shows what was written and points where it goes. It showed its
  destination, and used an email address as one, which is not one without a scheme.
- A text-mode argument keeps the spaces it was written with. The whole expression
  reached a math-mode parser, which drops them.
- An unimplemented control sequence is refused rather than rendered as the letters
  it happens to spell. Only TeX's log-like operators are spelled with their own.
- Rendering a formula grows with the formula. A row was assembled by appending to
  the last span's string, which copies everything written so far on every cell: 56
  KiB of `a+a+a+…` allocated 3.4 GiB, and now allocates 51 MiB.

Transports, harness and examples:

- A pty's primary descriptor is in the runtime's poller, so closing it ends a
  pending read instead of waiting for one.
- An SSH session's reader stops taking bytes when the source closes. Offering a
  chunk in a select beside the stop signal let a closed source go on consuming the
  caller's channel for as long as its buffer had room.
- A tab with no further stop stays in its row.
- Streaming views follow the end only while the reader is already there.
- An agent's open block is finished even when the answer ends with nothing left to
  add. It stayed open for good, and retention stops at the first unfinished block.
- A review pane keeps room for the change it is asking about, and the change
  scrolls.
- Recalling a composer entry restores what was attached to it, not only its words.
- A directory that cannot be read says so instead of drawing as an empty one.
- A finished run stops its spinner.
- Pointer events reach the widget they were aimed at in the dashboard and the
  composer's completion popup.

### Breaking API migration

#### core

- `ansi.Limit` is now `1 << 21` rather than `1 << 20`. A parameter between the two
  used to read as malformed and now reads as itself. Nothing to change unless a
  decoder relied on the old bound to refuse a value; the values it refuses now are
  the ones no protocol in this family carries.
- `ansi.ErrSequenceTooLong` is reported for any escape sequence past the bound,
  finished or not. Its message no longer says "unfinished". A caller that matched on
  the text should match on the error.

#### components

- `headless.Table` no longer embeds `headless.List`. Every operation a table needs is
  forwarded under the same name, so `table.Select`, `table.Items`, `table.Handle` and
  the rest are unchanged; what is gone is the embedded field
  `headless.Table.List`, which was a second way to replace the rows and therefore a
  second owner of their order. `List.Row`, `List.Keys`
  and `List.Wrap` are now `Table.Row`, `Table.Keys` and `Table.Wrap` — set them on the
  table.
- `Editor.SetMask` panics for a mask that joins a copy of itself, which no longer
  includes only tabs, controls and zero-width text. A mask of ordinary visible
  characters is unaffected.

#### ssh

- `ssh.Run` reports the new `ssh.ErrEmulatedPTY` for a session whose PTY the server
  emulates. A server configured with `ssh.EmulatePty` previously drew a torn
  interface; it now refuses before taking the session, so its handler can offer
  something else.

#### ptytest

- `Session.Close` and cancelling the context passed to `Start` kill the child's whole
  process group rather than the child alone. A test that relied on a descendant
  outliving its session must start that descendant outside the session.

### Internal

- The documentation-direction rule reads the packages off the tree instead of a list
  beside the derived ring prefixes; the list had already gone stale on two of them.
- The workspace-sync check watches the files `go work sync` writes.
- The release order loop's termination test answers its own question.
- Repository checks that passed for the wrong reason are repaired: a pty input test
  the line discipline satisfied by itself, a colour assertion that accepted the word
  "red", and `ssh.Run`'s contract tests running inside the package they test.

## [0.19.0] — 2026-09-23

### Added

- `program.TerminalHost` adapts a local terminal to `program.Host`. `Run` uses it for
  the terminal it opens itself, so an application whose host must outlive `Run` — to
  keep image release ordered on the same writer, say — shares that one adaptation
  instead of deriving a second copy of it. The `mermaid` example now does.
- `input.Stream` decodes one transport's byte stream: it settles an ambiguous escape
  by time, stamps events with when they arrived, and turns an answered OSC 52 into a
  `Paste`. Like `present.Presenter` it is state rather than machinery — no goroutine,
  no reads, `Stream.DueAt` for a driver that parks. The local terminal and the SSH
  session both drive it instead of each deciding those three things again.
- `program.ErrDisplayFailed` is what `Session.Hand` refuses with once a frame or the
  transport has failed.
- `core/deadline` wakes a driver that parks. Three loops had grown their own copy of
  the same timer — the runtime's frame deadline, the local terminal's escape timeout,
  and the SSH session's — each arming it from the same `(moment, waiting)` pair that
  `present.Presenter` and `input.Stream` report, and each repeating the one decision
  in it: a deadline already past arms for zero rather than for a negative duration.
  Written once, it is checked once.

### Fixed

- `Session.Hand` no longer rebuilds a frame already known to have failed. The rule
  lived in teardown, which skips a construction that failed, but not in handover,
  which performed the same construction: an application's painter — a side effect on
  the terminal — ran a second time to reach the same failure. Both now go through one
  operation that owns the rule, and a handover asked for after the display has failed
  is refused rather than attempted.
- Finishing an inline block that is already finished writes nothing. Both an exit and
  a handover leave the block, and on a path where the handover fails the exit leaves
  it again; the terminal was sent a second frame carrying only the sequences it had
  just been given. Whether the block has been given back is now `grid.Inline`'s own
  fact rather than something each caller has to remember.
- `Session.Suspend` no longer repeats the capability check `Session.Hand` performs,
  which could never have answered differently, and documents the failure modes it
  inherits instead of none of them.
- `\stackrel{above}{relation}` puts its annotation over the relation. It was built
  as a superscript, which placed it beside the relation and read as a power.
- `\sqrt[n]{x}` puts its index above and to the left of the radical. It was placed
  after the sign, where a power goes, so a cube root read as a cube. Both were
  reachable, documented, and had no test; `latex` coverage rose from 74.6% to 86.6%.
- A fatal frame failure recorded by `Session.Hand` reaches `Run`'s result even when
  the component stops the program in the same turn. The record was read only by the
  next draw, so the ordinary reaction to a failed handover — quitting — left no turn
  to read it in and `Run` returned success. It is now taken by whichever of the two
  exits reaches it first, and taken exactly once.

### Breaking API migration

#### core

- `grid.Rect` is now `grid.Area`, unchanged in signature and meaning. It took four
  integers as an origin and a size and returned an `image.Rectangle`, which is the
  same four integers, the same return type and a different meaning from
  [`image.Rect`](https://pkg.go.dev/image#Rect), where they are two corners. A caller
  reaching for the familiar name got a rectangle that compiled, drew, and was the
  wrong shape. `Area` is the word this repository already used for the concept —
  `kit.Overlay.Area`, `headless.Stack.Area`. Rename every call; nothing else changes.
- `anim.Shimmer` and `anim.Wave` were removed. Both returned a brightness inside a
  range they chose — `[0.35, 1]` and `[0.2, 1]` — from a sweep whose speed, spread
  and direction no caller could adjust, which made them one designer's effect rather
  than the arithmetic this package promises. Build the effect from what remains:
  `Transition` and `Timeline` step a value, `Spring` settles one, and `EaseOutCubic`
  shapes it, so a sweep is a phase of the caller's own choosing mapped onto the range
  the caller wants to fade by.

#### latex

- A `$` in the source is refused alongside `\(`, `\[`, `\]` and `\)`. The expression
  is wrapped in math delimiters before it reaches the parser, so one of the caller's
  would make every position the parser reports ambiguous between their source and the
  wrapper around it. Pass the body of a formula, not a math-mode document.

### Changed

- `fuzzy.FilterFunc` ranks items that are not strings, taking the text to rank each
  one by. Callers with their own items were building a parallel slice of strings and
  mapping the answers back through it; `Ranked.Index` already addressed the items, so
  only the projection was missing. `Filter` is that function over strings, in the
  shape the standard library uses for the pair.
- Every module's dependencies are at their latest released versions: `uax29` 2.7.0,
  `go-runewidth` 0.0.30, `regexp2` 2.8.0, `goldmark` 1.8.6, `go-proxyproto` 0.15.0,
  and the `golang.org/x` set through `crypto` 0.57.0, `net` 0.59.0, `sys` 0.48.0,
  `term` 0.46.0, `text` 0.42.0, `image` 0.46.0. No API of Oolong's own changed with
  them. `golang.org/x/crypto/openpgp` remains flagged as unmaintained in `ssh`'s
  module graph through `charm.land/ssh`; no Oolong code path reaches it and upstream
  offers no fixed version.
- `mermaid` matches installed CLI metadata against the exact member names
  `package.json` uses. The repository moved to `encoding/json/v2` and
  `math/rand/v2`, and v2 does not match field names case-insensitively; the names
  are now written down rather than inferred.
- An operation is reachable under one name. `Modes.Enter`, `Modes.Leave`,
  `Decoder.Open`, `Editor.DrawWith` and `MultiSelect.Sync` each had an unexported
  method of their own that did the same thing, and callers inside the repository
  reached for whichever they found. `internal/arch` now refuses a method whose body
  is one call to another method of the same type passing its own parameters through,
  so a second name for one fact cannot come back. Exported signatures are unchanged.
- The zero `input.Stream` is a decoder of its own — a fresh parser, the default escape
  timeout, no clipboard — rather than a value that panics on first use. What an absent
  setting means is answered where the setting is read, not once more in the
  constructor.
- Whether a form has the keyboard is the state of the container holding its fields.
  `Form` kept a second copy of it and short-circuited on the strength of that copy,
  which also left a write to the container's key map that nothing could read.
- `DESIGN.md` said `components/headless` must never touch a goroutine. One widget
  does — `headless.Search` scans off the interface goroutine and says why — and the
  guard behind the claim was always narrower: drawing may reach no goroutine, which
  the render-effects gate checks. The table now states the rule that is enforced.

## [0.18.2] — 2026-09-22

Supersedes the v0.18.1 release attempt and includes its focus restoration and
individual module-tag push fixes. The published v0.18.1 tags remain unchanged.

### Fixed

- Wait for Unix browser process groups to disappear after termination. macOS can
  report a temporary permission error while only zombie members remain; shutdown
  now confirms group removal before returning, without hiding persistent errors.
- Deliver Mermaid backend fixture readiness over loopback HTTP instead of reading
  a file during a Windows rename. The browser fixture confirms its signal handler
  is installed before reporting its endpoint. Cancellation, deadlines, backend
  failures and process cleanup retain their existing assertions.
- Separate module-tag release contracts from full workspace CI. A tag validates
  its own published dependency graph; branch CI still checks every module, including
  examples after the final dependency phase. Unfinished higher phases no longer
  make a valid module tag fail unrelated workspace checks. API comparison runs
  before publication; tag checks no longer request a next-version suggestion after
  the version is already published.

## [0.18.1] — 2026-09-22

### Fixed

- Compound focus notifications read the current owner's state after synchronous
  callbacks, so closing a modal cannot overwrite restored editor focus and hide
  its cursor. The same rule covers controlled tab selection.
- Coordinated releases push prepared module tags individually so every tag can
  trigger GitHub CI, including dependency phases with more than three modules.
- Correct the contribution guide's `ptytest` boundary: the test harness may reuse
  core's terminal-neutral primitives; product production packages cannot depend on it.

## [0.18.0] — 2026-09-22

### Changed

- Dialog membership is committed before focus callbacks. Removed layers finish
  `Closed` before focus restoration, and a superseded focus transfer stops issuing
  notifications. Synchronous callbacks can reopen or dismiss a dialog without
  duplicating layers or leaving stale semantic focus.
- Mermaid selects the official CLI's headless shell for both browser resolution
  and launch arguments, reports failed resource URLs, and preserves browser spawn
  errors. Backend tests share a readiness deadline with their render context and
  cancel and join calls before cleaning fixture files. Windows Job tests receive
  child PIDs through standard output instead of racing with file publication.
- Upgrade `x/image` to v0.45.0 and `x/crypto` to v0.56.0 for the reported image and
  SSH fixes; their required Go versions remain below the repository's Go 1.27 floor.

- Parsing and streaming share comment, line-ending and HTML source boundaries.
  Text output rejects invalid byte fragments before rebuilding lines. Complete
  replacements destroy mark identities; modal removal revalidates identity after
  synchronous owner notifications, and clipped sliders retain their full track.
- Stable text blocks reuse a bounded width projection; drawing styled lines streams
  graphemes without building wrapping arrays. Native progress remembers published
  state through handover; frame timers park during output backpressure. PTY final
  assertions wait for output collection with `Session.Drain`.
- Mermaid owns browser launch through the official package rendering API. Unix
  browsers share the launcher's process group; Windows completion waits on process
  handles. Cancellation wins over completed PNG validation, and special output
  files are rejected before opening. Release ledger selection uses the tagged
  release's own module inventory. The examples use the new module's resolvable
  commit version until its first coordinated tag, with no workspace replacement.

- Mermaid uses Windows Job Objects to own the CLI and browser process tree from
  process creation through shutdown. npm command shims resolve to Node.js entry
  points without shell evaluation. macOS retains native process-group cleanup.
- The Mermaid example checks terminal image capabilities before upload and keeps
  source readable on text-only terminals. Open-image, copy-path and copy-source
  actions are available by keyboard and mouse. Explicitly exported image paths
  remain usable after replacement and exit.

- Add instance-local `core/content.Registry` and immutable `text.Block`. Markdown
  composes passive content without flattening child layout. Embedded diagnostics
  remain observable during finished and streaming rendering.
- Add the independent `mermaid` PNG preparation module using an installed official
  CLI on macOS, Linux and Windows 10+, with cancellation and resource limits; the Mermaid example owns
  background preparation, generation acceptance, image upload and release.

- Terminal shutdown restores raw mode independently of output backpressure, cancels
  pending writes within its drain deadline, and joins the writer before returning.
  Handover restores current title and progress state in output order.
- Input expiry preserves partial UTF-8; paste limits cover every byte and preserve
  rune boundaries. Kitty associated text, legacy Alt controls, modifier rejection,
  mouse button validation and default wheel classification follow their contracts.
  Incremental ANSI and CSI scanning retain progress across chunks.
- Image placements own their cleanup across resize; image-only updates restore the
  cursor and disable cell-only hardware scrolling. Text segmentation spans style
  boundaries, and terminal text and link targets reject raw control bytes.
- Editor replacement ranges, normalized edits, wrapped tabs and masked spans share
  their actual text geometry. Form traversal and key sequences have one dispatcher.
  Cross-field validation errors reserve and render their own row.
- Dialog state controls dismissal; table and tree replacement invalidate stale
  input. Pointer capture respects clipping and consumes cancelled gestures.
  Transcript retention accounts for removed prefixes; gap-only search matches remain visible.
- Markdown normalizes escaped text, entities and code spans; streaming handles CRLF
  and raw HTML boundaries without retaining released fence buffers. LaTeX bounds
  nesting, consumes one unbraced script atom, and rejects unsupported accents.
- Charts handle finite extrema and fractional automatic domains. PTY screen output
  is independent of grapheme chunk boundaries. Configured truncation glyphs are used
  by fields, boxes, tables, palettes, settings and image alternatives.
- Composer retains attachment payloads while undo or redo can reach them. File
  previews run outside drawing and read bounded regular files. The run example
  accepts the documented `--` separator. Release comparison failures stop the
  release, and post-bump tests use the published dependency graph with `GOWORK=off`.
- Program test text assertions request and await an ordered full repaint. Panic
  cleanup does not invoke a failing component's draw method again.

### Breaking API migration

#### mermaid

- `Config.Arguments` was removed. `Config.Executable` now locates an installed
  official npm package, not an arbitrary command. Use `Config.Node` to select the
  Node.js runtime and `Config.Browser` for Chromium. Browser launch and its process
  ownership are fixed by the renderer rather than delegated to a CLI wrapper.

#### core

- `program.ImageHost.ReleaseImage` is now required with signature
  `ReleaseImage(graphics.Image) error`. Image hosts
  own both transmission and release; applications call `runtime.Images().Release`
  after removing the image from their view.
- `graphics.Image.Paint` was removed. Create `image.Placement(nonzeroID)` and use
  its `Paint` method. Placement IDs distinguish simultaneous uses of one image.
- `graphics.Image.Erase` was removed. Use the placement's `Erase` to hide it while
  retaining image data; call `Image.Release` when the image data is no longer needed.

#### components

- `headless.Closer.Closed` now runs after removal and before focus restoration.
  Put work that requires restored focus in `Focus(true)`. Both callbacks may
  synchronously reopen the dialog; each close notification settles only the removed insertion.
- `kit.Image` accepts a `Placement` ID (zero selects 1). Use distinct IDs when
  displaying the same image in multiple places.
- `headless.Look.Ellipsis` controls truncation (empty means clip). Theme-generated
  looks inherit the configured glyphs; custom looks must choose their marker.
- Controlled dialogs may reject `Stack.Pop`, `Remove`, or `Clear`; the accessor is
  authoritative and a rejected dismissal leaves its layer mounted.
- Attachment owners can use `Editor.RetainedElementIDs` to retain payloads reachable
  through current text, undo and redo. Call `ForgetHistory` when committing a draft.

#### markdown

- `markdown.Render` now returns `([]Block, error)`. Consume readable blocks even
  when diagnostics are returned, and handle the error explicitly.
- `markdown.Renderer` now returns `(grid.Drawable, error)`. Return a stable passive
  child, optionally exposing `Rows(width) []text.Row`. Wrap highlighter lines with
  `text.NewBlock`; return LaTeX formulas directly with `formula.Err()`.
- `(*Stream).Feed`, `(*Stream).Open`, and `(*Stream).Flush` now
  return `([]Block, error)`. Consume both values. `nil, nil` from an extension is an
  error; return `markdown.ErrUnhandled` to explicitly display source, or an empty
  drawable for zero rows. Pending asynchronous images must not be marked finished.

## [0.17.0] — 2026-09-13

### Changed

- Input always requests a coalesced logical frame. Event consumption controls
  propagation independently of changes made while handling an event.
- Container pointer routing and focus resolve the same presented attachment.
  Reordering retains a concrete child; removal or replacement cancels its gesture.
  Non-comparable value widgets are replaced on Set; use pointers for retained identity.
- Selection navigation and explicit scroll reveals are consumed by a complete frame.
  Ordinary redraws preserve manual scrolling. Transcript search navigation uses
  `RevealMatch`; setting `Current` only changes highlighting.
- Choice identity requires `Same`, with `Equal[T]` for comparable values. Labels only
  control display. Internal lists exclusively own option collections. `Chosen`,
  `Taken`, and `Ask` are projections; `Sync`, validation and editing settle values.
- Text owns all controlled edits and shares a read-only single-line renderer with
  Editor. Rejected edits and accepted normalization retain their undo semantics.
- Completion exposes paired row drawing and width measurement through Renderer;
  choice fields expose Row, and external fields can receive Form looks via ThemedField.
- Token lookup continues left past invalid occurrences of the same trigger.
  Completion snapshots copy mutable match offsets without recopying owned strings.
- Session.Hand requires a live HandoverHost and returns errors.ErrUnsupported without
  running the callback when that capability is missing. Frame timers use current Go
  channel semantics. Nil Snapshot, List and MultiSelect owners no longer discard calls.

- Pointer owns one control's committed hit region. Stage replaces draw-time Claim;
  buttons process press and release without an intervening draw, and sliders share
  this gesture owner. Capture ends at a presentation gap, a new press or focus loss.
  PointerRegion gives tabs and viewports the same child-lifetime rule.
- Lists decline row hits after SetItems until the new collection is drawn. Tab strips
  use SelectPresented for the same guarantee. Filter resets reveal the first result.
- Editor navigation is a cancellable, single-use scroll request resolved at the next
  wrap width. Resizing refines reveals from their original offset. Releasing a drag
  retains text selection without keeping the gesture active.
- Key sequences cannot cross binding versions, replaced choice collections or modal
  owners. Deferred setting edits stay with the original row.
- Streaming Markdown holds incomplete UTF-8 runes until the next chunk. Finished
  Markdown replaces malformed UTF-8 before parsing, including an incomplete final rune.
- The API ledger command-error test handles native Windows paths. Documentation
  tooling pins the fixed TOML parser and passes the full dependency audit.
- CI checks the prepared version's migration ledger until every public module has
  its release tag, then resumes checking Unreleased.

### Breaking API migration

#### components

- `github.com/Tangerg/oolong/core/grid.Drawable.HeightForWidth` is the required height-at-width capability; implement it on custom content and fields.
- `headless.(*Completion).Measure` was replaced by `HeightForWidth(width)`.
- `headless.(*Confirm).Measure` was replaced by `HeightForWidth(width)`.
- `headless.(*Container).Give` was replaced by `FocusIndex(index)` on the current collection.
- `headless.(*Container).Measure` now takes `(axis, across)`. Use `HeightForWidth` or `WidthForHeight` for one dimension.
- `headless.(*DialogTrigger).Measure` was replaced by `HeightForWidth(width)`.
- `headless.(*Editor).Measure` was replaced by `HeightForWidth(width)`.
- `headless.(*Filter[T]).Measure` was replaced by `HeightForWidth(width)`.
- `headless.(*Form).Measure` was replaced by `HeightForWidth(width)`.
- `headless.(*List[T]).Measure` was replaced by `HeightForWidth(width)`.
- `headless.(*List[T]).Measure, method set of *Settings` was replaced by `HeightForWidth(width)`.
- `headless.(*List[T]).Measure, method set of *Table` was replaced by `HeightForWidth(width)`.
- `headless.(*MultiSelect[T]).Measure` was replaced by `HeightForWidth(width)`.
- `headless.(*Pointer).Claim` was removed. Each control owns a Pointer and calls `Stage(frame, area)` from Draw; Handle owns capture.
- `headless.(*Pointer).Clicked` now takes only the button; consume it from the event handler after Handle.
- `headless.(*Pointer).Over` now takes no rectangle and observes the committed region.
- `headless.(*Pointer).Pressing` now takes no rectangle and observes the control's live gesture.
- `headless.(*Scroll).AtBottom` was renamed to `FollowingEnd()`; it reports policy, not geometric position.
- `headless.(*Select[T]).Measure` was replaced by `HeightForWidth(width)`.
- `headless.(*Tabs).Measure` was replaced by `HeightForWidth(width)`.
- `headless.(*Text).Editor` was removed. Configure the field directly and use its `SetText`, `SetCursor`, `Handle` and `Do` entry points.
- `headless.(*Text).Measure` was replaced by `HeightForWidth(width)`.
- `headless.(*Tree[T]).Measure` was replaced by `HeightForWidth(width)`.
- `headless.(*Viewport).Measure` was replaced by `HeightForWidth(width)`.
- `headless.Field.HeightForWidth` is the required height-at-width capability; implement it on custom content and fields.
- `headless.Sized.HeightForWidth` is the required height-at-width capability; implement it on custom content and fields.
- `headless.Static.Measure` was replaced by `HeightForWidth(width)`.
- `kit.(*Code).Measure` was replaced by `HeightForWidth(width)`.
- `kit.(*Composer).Measure` was replaced by `HeightForWidth(width)`.
- `kit.(*Diff).Measure` was replaced by `HeightForWidth(width)`.
- `kit.(*Entry).Measure` was replaced by `HeightForWidth(width)`.
- `kit.(*Form).Measure` was replaced by `HeightForWidth(width)`.
- `kit.(*Panel).Measure` was replaced by `HeightForWidth(width)`.
- `kit.(*Paragraph).Measure` was replaced by `HeightForWidth(width)`.
- `kit.(*Settings[T]).Measure` was replaced by `HeightForWidth(width)`.
- `kit.(*Slider).Measure` was replaced by `HeightForWidth(width)`.
- `kit.(*Spinner).Measure` was replaced by `HeightForWidth(width)`.
- `kit.(*Status).Measure` was replaced by `HeightForWidth(width)`.
- `kit.(*Tabs).Measure` was replaced by `HeightForWidth(width)`.
- `kit.(*Tree[T]).Measure` was replaced by `HeightForWidth(width)`.
- `kit.BarChart.Measure` was replaced by `HeightForWidth(width)`.
- `kit.Cell.Measure` was replaced by `HeightForWidth(width)`.
- `kit.Help.Measure` was replaced by `HeightForWidth(width)`.
- `kit.Image.Measure` was replaced by `HeightForWidth(width)`.
- `kit.Label.Measure` was replaced by `HeightForWidth(width)`.
- `kit.Palette.Measure` was replaced by `HeightForWidth(width)`.
- `kit.Progress.Measure` was replaced by `HeightForWidth(width)`.
- `kit.Sparkline.Measure` was replaced by `HeightForWidth(width)`.
- `kit.Table.Measure` was replaced by `HeightForWidth(width)`.

#### core

- `grid.Drawable.HeightForWidth` is the required height-at-width capability; implement it on custom content and fields.
- `layout.MeasureFunc` now receives the requested `Axis` before the cross extent.
- `layout.MeasureFunc.Measure` now receives the requested `Axis` before the cross extent.
- `layout.Measurer.Measure` now receives the requested `Axis` before the cross extent.

#### latex

- `(*Formula).Measure` was replaced by `HeightForWidth(width)`.

#### markdown

- `(*Doc).Measure` was replaced by `HeightForWidth(width)`.
- `Block.Measure` was replaced by `HeightForWidth(width)`.

## [0.16.0] — 2026-08-25

Something can be true and still be invisible. This release is about that gap, which
turns out to be where a surprising number of defects live.

A style is the clearest case. Frames were built from `Style` values and compared as
`Style` values, but a terminal below truecolor never receives one: several collapse
into a single palette entry, and without colour they collapse into nothing at all. The
comparison was true about the program and wrong about the wire, so a row of forty
near-identical reds restated sequences the terminal already held — 404 bytes at
sixteen colours and 284 with none, against 120 bytes of text. Painting now compares the
state a terminal actually receives, and an attribute this renderer has no code for
stops being a difference at all.

The same gap made a test lie. `Shows` and `Hides` matched a substring of the escape
stream, so a phrase crossing a style boundary was on screen and absent from the
assertion. `Hides` was the dangerous half: a secret split by a highlight was reported
hidden while it was being displayed, which is a test going green for exactly the thing
it was written to catch. Both now read the visible text of a repaint, while anything
that changes which cells are adjacent still keeps unrelated text apart.

A rule can be invisible too. Twenty-one preconditions on exported API ended a program
when a caller violated them, and seventeen said so nowhere the caller could read before
running — the rule existed only in the message the crash printed, which is the one
place it is too late to be useful. Each is now named in `go doc` alongside what
continuing would have cost instead, and a gate keeps it that way by separating a
precondition a caller can violate from an assertion no argument can reach.

What is left is the documentation that was true and unseen. Three packages a reader
meets first had no examples, so the answers to their first questions existed only in
prose; they now have examples the compiler checks and `go test` runs. The architecture
guide stated its boundaries and never showed them; it opens with a generated map that
cites the file behind each component. Drawing that map immediately caught one of its
own claims, which is the argument for generating it from evidence rather than memory.

One rule here has no gate, and says so. A comment inside a function body must explain
why a line is the way it is, because the line already says what it does. Two mechanical
checks were built for it and both failed — lexical overlap catches nothing, since a
comment restating Go does it in English the identifiers never contained, and requiring
a causal marker flagged thirteen good comments and no bad ones. It is kept by reading,
which is why it is now written down.

### Changed

- Grid painting now compares the SGR state a terminal actually receives after colour
  depth is applied. Distinct truecolor styles that collapse to one palette style no
  longer restate identical SGR, and NoColor no longer emits colour-only transitions.
- `programtest.Host.Shows` and `Hides` now inspect appearance-free visible text runs.
  Style and hyperlink boundaries no longer split a content assertion, while cursor
  movement and erasure still prevent unrelated cells from being joined.

### Documentation

- Every panicking precondition on exported API now names itself in `go doc`, together
  with what continuing would have cost instead. A caller who cannot see the rule
  before running learns it from a crash, which is the outcome the panic exists to
  prevent. `internal/arch` fails when a new precondition appears undocumented, when an
  unexported panic has no recorded guard, and when a recorded guard outlives its code.
- The architecture principles now state the panic policy and what a comment is for.
  Nothing a terminal sends, a user types, a file holds or a network returns may reach
  a panic; and a comment inside a function body earns its place by saying why a line
  is the way it is, because the line already says what it does.
- `core/grid`, `core/input` and `core/program` gained runnable examples, which
  `pkg.go.dev` shows beside the API and `go test` keeps true. They cover the questions
  a reader arrives with: how to get text out of the grid without a terminal, how a
  clipped view addresses itself, how to match a keystroke, and where work done on
  another goroutine comes back.
- The architecture guide opens with a generated map of every public module, the
  packages `core` is built from, and the seam each boundary is drawn at. It is rendered
  from a specification that cites the file behind each component, so a node that stops
  matching its source is a correction anyone can make. `internal/arch` now resolves
  site-absolute documentation links from the documentation root, which is where the
  site serves them from, so a published asset can be linked and a broken one is caught.

## [0.15.0] — 2026-08-25

Half of something is not a smaller something. This release walks the places where the
framework was still handing out partial values and makes each of them travel whole.

A number is the clearest case. A percentage clipped to the room available reads as a
different, valid percentage: seven thousand becomes seven hundred and nothing on
screen says otherwise. A truncated label announces itself with an ellipsis; a
truncated number does not. Progress, Slider and BarChart now treat their value column
as atomic — when the complete value cannot fit, the column yields to the visual track
instead — and because that rule lives in the one geometry all three already shared,
no caller can obtain a partial value column at all.

A ranked source is the same shape of fact. The values and the projection that says how
they read were two setters, which left a reachable state in which new items were
ranked by an old projection, or the reverse. They travel together now, and replacing a
source returns the selection to its first match rather than keeping an index that
points at a different item.

Charts arrive, and deliberately as passive blocks. Sparkline and BarChart own no
selection, clock or history; the application keeps its sampling policy and its labels.
They are not a second widget family: one scale owns NaN, infinity, constant-series and
clamp policy for every shape rather than each drawing loop repeating it, a
caller-fixed domain falls back to the derived one by the same rule BarChart already
used for its maximum, and Progress lends the cell-precise bar it already had. There
are no axes, no canvas and no constraint solver, because a dashboard comparison does
not need one.

The last change needed saying rather than building. Dividing a region is one operation
with two axes, and nothing said so where a reader arrives; the package comment now
spells both spellings out, which is cheaper than a second entry point for the same
allocator.

Breaking. `headless.Filter.SetItems` takes the matching-text projection alongside the
values it belongs to, and `SetText` is gone. Go 1.27 remains the floor for every
module.

### Added

- `kit.Sparkline` and `kit.BarChart` add passive, themeable dashboard charts without
  inventing a second widget tree or headless state owner. Sparkline shows the newest
  visible finite samples with an automatic or caller-fixed domain; BarChart compares
  labelled non-negative categories. Both reuse the kit glyph and theme vocabulary,
  while BarChart and `kit.Progress` share one cell-precise bar renderer. An empty
  Sparkline still measures one row, so its first sample cannot move surrounding
  content.

### Changed

- `headless.Filter.SetItems` now replaces values and their matching-text projection
  atomically. Ranked rows can no longer pass through an intermediate state in which
  new items are interpreted by an old projection or vice versa, and a new source
  consistently returns selection to its first match.
- Progress, Slider, and BarChart now treat their right-aligned value as an atomic
  field. When the complete value cannot fit, its column yields to the visual track
  instead of silently clipping into a different, plausible number.

### Breaking API migration

#### components

- `headless.(*Filter[T]).SetItems` now accepts `items` and the matching-text function
  together. Pass both facts in the same call.
- `headless.(*Filter[T]).SetText` was removed. Replace the source through
  `filter.SetItems(items, text)`; there is no independent text-projection state.

## [0.14.0] — 2026-08-25

A rule that cannot fail is not a rule, and a check that cannot report failure is not
a check. The last release made every boundary say what it owns; this one goes back
over those claims and gives each of them a way to come out false.

Terminal geometry led. A grapheme is not one or two columns: a halfwidth katakana
sound mark is a Unicode extender that terminals still give a column of its own, so
segmentation and geometry disagree and a head/trail pair stops being a sufficient
storage model. Grid storage now holds an arbitrary-width display atom with one
locator, and appearance belongs to the head column the painter actually emits — which
is what makes adjacent regions partition even a non-idempotent blend exactly once,
stated as a law a fuzz target checks directly rather than as an intention. Encoding
applies the same indivisibility to a caller's slice instead of printing past its end,
because the rule the drawing code already followed was that part of a glyph is worse
than a gap.

Repository policy got the same treatment. The migration ledger decided whether a
release could proceed and had never been shown to refuse anything; it is now a tested
program that can be made to fail on demand. Public module membership had four
hand-maintained copies claiming in their own comments to be one, and is now derived
once from whether a module exposes an externally importable package. Derivation can
fail where a list could not, so it fails closed: every source set must be readable, an
empty answer is invalid, and results publish only after the complete pass succeeds.

Where evidence runs out, the documentation now says so. `ptytest.Screen` shares the
one width estimator and independently models the terminal's storage state machine; it
is not a second width oracle. `grid.ClusterWidth` states that it is a deterministic
estimate and names the boundary where no general rule is safe for both spacing scripts
and emoji ligatures. Truncation says what it returns and not only how wide it is.

Breaking. `grid.Cell.Content` is now a read-only method: content and its private
display span are one invariant, and `grid.View` is the only way to construct a legal
atom. Go 1.27 remains the floor for every module.

### Added

- `examples/state` places local text, exact `headless.Bind`, a normalizing
  `headless.Accessor`, and a rejecting accessor beside one another. The executable
  comparison demonstrates four ownership outcomes through one field API rather than
  introducing controlled-widget variants.

### Changed

- Grid storage now represents an arbitrary-width display atom instead of assuming a
  grapheme occupies at most two terminal columns. Halfwidth katakana sound marks,
  including a spacing mark attached to a wide base, now measure, clip, overwrite,
  diff, scroll, and encode through one geometry. `ptytest.Screen` shares that width
  estimator and independently models how the terminal applies the resulting atom to
  storage. `grid.Cell.Width` can consequently report widths
  greater than two. `grid.ClusterWidth` now states that this is a deterministic
  terminal-width estimate and pins the known spacing-mark boundary where no general
  rule is safe for both spacing scripts and emoji ligatures. Clipping no longer
  shortens the complete advance returned by `grid.View.Text`. A view now treats each
  display atom as one appearance fact as well as one content fact. Appearance belongs
  to the head column that the painter emits: `MergeStyle`, `Blend`, `Fade`, and `Link`
  affect the complete atom only when their range contains its head, so adjacent
  regions partition even non-idempotent blends exactly once. Content replacement
  remains intersection-based: it clears the complete intersected old atom and
  preserves styles outside the clip. `grid.View.MergeStyle` consequently reports
  false when its coordinate names only a continuation column. `grid.EncodeRow`
  now applies the same indivisibility rule to caller-provided cell slices: a slice
  ending inside an atom emits styled blanks for its visible columns instead of
  printing content beyond the slice and desynchronizing terminal advance.
- `grid.View.Paint` now treats identity zero as the documented absence of a stable
  identity, repainting the region on every frame instead of accidentally considering
  two zero-identity frames equal.
- Plain and styled text truncation now share the styled-line implementation and the
  same tab-aware column advance. A tab in source text or in the ellipsis can no longer
  make a result wider than the requested limit. When a cut occurs, a retained source
  tab is returned as the spaces it occupied; an uncut value remains byte-for-byte
  unchanged.

### Breaking API migration

#### core

- `grid.Cell.Content` is now the read-only method `grid.Cell.Content()`. Cell content
  and its private display span form one invariant and can only be created by drawing
  through `grid.View`; callers may still change `Style` and `Link` on row copies
  before passing them to `grid.EncodeRow`.

### Tooling

- The breaking-API migration ledger is now the tested Go command
  `internal/cmd/apiledger`. It consumes the canonical public set from
  `scripts/modules.sh`, reports a public module that has no released baseline,
  compares the latest immutable tag on Linux, macOS, and Windows, and owns
  release-section and module-ledger parsing. The old Shell implementation was
  removed. CI tag validation, dispatch input, and the language-floor job consume the
  same inventory instead of maintaining parallel module lists; `internal/arch`
  proves that the complete inventory covers every declared workspace module and that
  the public subset equals the modules exposing externally importable production
  packages. No module-name exclusion list remains. Inventory inference now fails
  closed: every supported source set must be readable, an empty answer is invalid,
  results are published only after the complete pass succeeds, and consumers capture
  that result before iterating it. Command diagnostics remain on standard error and
  can no longer be parsed as module names. Physical repository paths keep copied or
  symlinked checkouts attached to the `go.work` they actually contain.
- CI and the release gate now vet and build every module for `wasip1/wasm` and
  `js/wasm`. This proves target source and dependencies remain buildable; it is not
  a claim that the runtime is I/O-free or that the repository supplies a WebAssembly
  terminal adapter.
- The pinned documentation toolchain now runs CSpell over human-written Markdown and
  NOTICE prose before linting and building the site.

### Documentation

- The Ratatui source audit records which repository-policy, portability, terminal
  geometry, and concept-example ideas were adopted, and why independent module
  versions, a speculative experiment namespace, coverage targets, and a forced-width
  cell escape hatch were declined.

## [0.13.0] — 2026-08-24

A boundary is only real if it says what it owns. This release walks every one in the
framework and makes the answer singular. A command registry owns names and ranking
while the caller owns what a command means. A terminal accepts feature requests while
the root kind decides screen ownership. An accessor's postcondition is the value, not
the request a component made of it. An appearance composes a controller instead of
mirroring selected pieces of it back. Pixel, cell and limit geometry travels as one
point rather than four loose integers that a caller can pair wrongly.

The naming is mechanical wherever a comment would otherwise be the only evidence.
Every exported type that promises not to be copied carries a `copylocks` marker, and
every type carrying one states the promise — checked in both directions and
transitively, because `go vet` follows value fields into nested owners whether or not
the outer type ever mentioned it. A package that accepts caller-owned state must prove
it observes writes from that owner as well as sending them, and each kit `Config` on
the same seam must demonstrate it with a compiled example. A time bound must declare
whether it is a deadline or an interaction window, and one predicate must decide each.

Controlled text is where those rules had the furthest to travel. An owner that
normalizes or rejects an edit now settles inside the transaction that produced it:
the caret, selection, undo history and revision all belong to the one keystroke,
whatever bytes come back from the accessor.

Breaking. Go 1.27 is the floor for every module, and the workspace directive is the
single source of that fact.

The command registry now owns only reusable command mechanics: canonical names,
aliases, descriptions, fuzzy ranking and recency. `headless.Commands[T]` carries an
opaque caller value beside that metadata, so an application keeps behavior and
registration in one place without teaching the framework its argument shape or
execution callback. Slash-prefixed parsing has moved into the agent example that owns
that product grammar.

Command search now uses one ranking path for empty, canonical-name and alias queries.
Fuzzy score leads within name and alias matches, recent use breaks equal scores, and a
name match remains ahead of every alias match because the canonical name is what the
result presents.

Clipboard read ownership now expires at its deadline, not one clock tick after it.
Issuing a replacement and accepting an answer share one live-request predicate, so
they cannot disagree about who owns an unidentified OSC 52 response at the boundary.

`program.(*Runtime).After` now schedules a non-positive delay for the next owner turn
instead of silently discarding its callback. It still never calls application code
inline. `Runtime.Every` continues to schedule nothing for a non-positive interval,
because a repeating clock with no positive period has no stable cadence.

Controlled scalar operations now report whether the caller-owned accessor actually
accepted a different value, rather than reporting that the component merely requested
one. Accessor validation and normalization therefore remain the single source of truth
for `Slider.Set`, `Slider.Sync`, and tab synchronization results.

The same accessor postcondition now governs every controlled field. Text settles a
normalized edit inside the editing transaction that produced it, preserving caret,
selection, undo/redo and one revision; a rejected edit restores the prior content and
history while closing the attempted typing run. Reconciled offsets now settle on a
UTF-8 rune boundary before becoming line positions, so a changed representation cannot
send its consumers into the middle of an encoding. Externally supplied text remains a
distinct owner transition onto one-line storage. Single and multiple choice fields
likewise reconcile their cursor or chosen set to what the owner accepted, and
`MultiSelect.Toggle` no longer reports a change rejected by its accessor.

Every exported mutable owner now states and mechanically enforces its no-copy contract
directly, including headless controllers, frame-local scroll refinement and kit
appearances that own committed routing state. The architecture gate follows value
containment transitively across repository packages, so a future wrapper cannot become
copylocked through a nested owner without documenting and marking its own identity.

Breaking. `headless.Command.Takes` and `headless.Command.Run` were removed. Store that
application policy in the value passed to `headless.(*Commands[T]).Add`; retrieve both
the command description and value from `headless.(*Commands[T]).Lookup`.
`headless.Parse` was removed; parse the application's command syntax at its input
boundary.

Every module now requires Go 1.27. The repository has one language floor rather than
letting workspace builds hide a newer dependency from modules that claimed an older
one. CI exercises every module independently with `GOWORK=off` on the initial Go 1.27
release as well as the current patch release.

Generic methods are used where the receiver owns a boundary but an individual
operation introduces its own result type. The runtime test owner now observes typed
results from its goroutine through one `running.fromLoop[T]` method instead of a
package function that repeated the test owner beside its dispatch target. The production
generic audit found no erased-value API to repair: generic component state already
lives on generic receiver types, while `Bind`, `Options`, and generic constructors are
package-level creation operations and remain functions rather than acquiring
artificial namespace receivers.

Breaking. Go 1.27 is the minimum supported toolchain for every module.

The pinned formatter, linter, reachability, API-diff and vulnerability toolchain is
updated to revisions that understand the Go 1.27 syntax. In particular, gofumpt is
pinned to the first upstream revision with method-type-parameter support rather than
silently dropping formatting enforcement until its next tagged release.

Terminal feature requests and terminal screen ownership are now different types.
`program.Config.Root` or `Inline` is the sole rendering-model decision; its
`Terminal` field can request mouse, focus, keyboard and capability probing but can no
longer express a contradictory alternate-screen choice that validation must reject or
the runtime must overwrite. `program.Config.TerminalConfig` is the one adapter
projection used by local and SSH transports, combining those shared `term.Features`
with the screen selected by the program root.

Breaking. `program.Config.Terminal` now accepts `term.Features`. Direct terminal
owners put the same feature value in `term.Config.Features`; `term.Config.AltScreen`
remains only on that lower-level session configuration.

`kit.NewForm` no longer materializes a default key map into its caller-owned
`headless.Form`. The appearance resolves the same public defaults read-only for help
text, so constructing a view cannot mutate controller behavior and a later explicit
key map still drives both input and hints.

Lower-layer documentation now rejects unqualified references to uniquely owned upper
types as well as package-qualified links. The same dependency direction therefore
governs API vocabulary even when a concrete type was written as `Runtime.After`
without its package name.

`term.LogTo` has been removed. Opening and configuring a diagnostic file is ordinary
application logging policy; the terminal neither owns that file nor adds semantics to
`os.OpenFile`, so keeping a wrapper in infrastructure created a second entry point for
an operation outside its responsibility.

Construction APIs now name complete state with explicit Config values. Diff
appearance, hunks and initial line-number policy are one `kit.DiffConfig`; a panel's
box and focusable content are one `kit.PanelConfig`; and bounded ingress ownership is
one `program.ByteIngressConfig`. Runtime setters remain the one path for later state
changes. The invariant-free `kit.NewCell` spelling was removed because `kit.Cell`
already exposes the same two fields and normalizes its preferred width when measured.

`headless.Root` now owns root replacement through `SetContent` and exposes the next
tree through `Content`. The transaction boundary, committed input target and held
pointer gesture can no longer be bypassed by assigning a semantic owner field.

Clearing a `headless.Selection` now resets only its selected range and in-progress
click run. It preserves the caller's configured `Clicks.Within` policy instead of
silently replacing configuration while removing transient state.

Terminal image geometry now has one representation. Pixel sizes, cell sizes and
cell limits travel as `image.Point`, matching the rectangles and points already used
by the grid instead of splitting every two-dimensional fact into swappable integer
parameters. PNG configuration is read by the standard `image/png` decoder; graphics
owns terminal transport and no longer publishes a second partial PNG parser.

Kit appearances no longer mirror selected operations from their headless behavior
owners. A composer exposes its complete editor through `Editor`, while dialogs,
settings and trees expose their complete headless state through `Controller`.
The appearance still implements the capability methods required for composition,
but state has one discoverable API rather than an arbitrary façade subset that can
drift from the owner below. A source-derived gate rejects future one-call state
forwarders from kit to its controller or editor.

Component ownership changes are now idempotent. Reinstalling a demonstrably identical
viewport content, stack base, dialog appearance or body, or panel child no longer
fabricates a focus loss and gain. Containers, tabs and stacks likewise notify the
current holder only when either the holder or the outer focus state changes. Field
validation now consumes one actual focus-loss transition instead of treating every
later `Focus(false)` as another departure. The safe identity rule for open interface
implementations lives once in a module-private package shared by headless routing and
kit ownership boundaries.

The permanent lint gate now also enforces bounded public interfaces, unambiguous iota
blocks, production maintainability and the modern syntax available at the repository's
declared Go floor. All four analyzers were first run across every module with zero
production findings; maintainability deliberately excludes table-driven tests and
architecture registries whose job is to keep a complete contract together.

Mutable stream, key-map and rendering owners now make their no-copy contract visible
to `go vet` instead of relying on prose. In particular, copying a populated
`keymap.Map` can no longer silently create one binding slice and one stale lookup tree
that disagree. A source-derived architecture gate requires every exported type that
states this contract to carry a direct `copylocks` marker, and verifies that a private
marker still implements the methods the analyzer recognizes. The runtime reachability
gate excludes exactly those two static-only marker methods through a self-tested
filter instead of inventing calls that can never be part of the program.

That ownership contract is now checked in both directions. Every exported struct
with a direct `copylocks` marker must also tell its caller that it must not be copied,
so search workers, byte ingress, terminal sessions and writers, and both testing
harnesses no longer hide pointer-identity requirements in private synchronization
fields.

The polished passive transcript block is now `kit.Entry`: generic labelled text whose
label role is supplied explicitly by the application. The shared component no longer
names a speaker or decides whether content is a user's own rather than an answer;
conversation roles, process roles and their visual emphasis are product grammar.

Boolean inverses and degenerate range wrappers were removed from headless state.
Selection has one presence query, modal stacks have one cardinality query, and both
committed and frame-local scrolling reveal one inclusive range through the same
method. A single row is that range with equal endpoints rather than a second API.

Terminal directory reports now construct file URLs with `net/url`, preserving path
separators while escaping URL syntax, control bytes and platform separators through
one standard-library path. The handwritten partial percent encoder was removed.

The OSC 52 payload bound is now the constant `clipboard.MaxPayload`. A fixed protocol
fact no longer has a function-shaped accessor, so compile-time and runtime consumers
use the same one representation.

### Breaking API migration

#### core

- `clipboard.Limit` was removed. Use the byte constant `clipboard.MaxPayload`.

- `program.Config.Terminal` changed from `term.Config` to `term.Features`. Supply
  only optional feature requests there; `Root` and `Inline` now decide screen
  ownership exclusively.
- `term.Config.Mouse`, `term.Config.Focus`, `term.Config.Keyboard`, and
  `term.Config.Probe` moved together to `term.Config.Features`. A direct terminal
  owner uses `term.Config{Features: term.Features{...}, AltScreen: ...}`.
- `term.LogTo` was removed. Applications open and configure their diagnostic sink
  directly with the standard library or their logging package.
- `program.NewByteIngress` now accepts one `program.ByteIngressConfig`. Name the
  dispatcher, byte limit and owner-side consumer in that value.
- `programtest.New` now accepts `programtest.Config` beside the owning `testing.TB`.
  Name the test terminal's positive `Width` and `Height` there.
- `graphics.Image.Width` and `graphics.Image.Height` were replaced by
  `graphics.Image.Size`. Read `Size.X` and `Size.Y`; the point is in pixels.
- `graphics.Fit` now accepts three `image.Point` values for pixel size, cell size and
  cell limit and returns the fitted cell size as one point.
- `graphics.Image.Paint` and `grid.Painter.Paint` now accept the painted cell size as
  one `image.Point` instead of separate column and row parameters.
- `graphics.Inline` now accepts its cell box as one `image.Point`.
- `graphics.PNGSize` and `graphics.ErrNotPNG` were removed. Call
  `png.DecodeConfig` when an application independently needs PNG dimensions or format
  validation; terminal transmission still validates its own input and returns the
  standard decoder error with graphics context.

#### components

- `headless.Commands` now has a caller-value type parameter. Declare, for example,
  `headless.Commands[Action]`, pass the value beside its description to `Add`, and
  receive the description, value, and presence result from `Lookup`.
- `headless.Command.Takes` was removed. Keep argument policy in the value registered
  with `headless.Commands[T]`.
- `headless.Command.Run` was removed. Keep execution behavior in that same opaque
  caller value; the registry never invokes it.
- `headless.Parse` was removed. Parse slash commands or any other product input
  grammar in the application before searching the registry.
- `kit.Message` was replaced by `kit.Entry`. Put the generic source name in `Label`,
  and put application-owned emphasis such as `theme.Accent` in `LabelStyle`; there is
  no replacement for the product-specific `Speaker` and `Own` decisions.
- `headless.Copyable` was renamed to `headless.TextProjector`. Its `Rows(width)`
  method projects meaningful text for selection, search and copying; the name no
  longer implies that a mutable Go value is safe to copy.
- `headless.(*Selection).Empty` was removed. Use `!selection.Active()` so selection
  presence has one query.
- `headless.(*Stack).Empty` was removed. Use `stack.Depth() == 0` so layer count has
  one query.
- `headless.(*Scroll).Reveal` and `headless.(*ScrollLayout).Reveal` now accept the
  inclusive `first, last` row range. Pass the same row twice for one row.
- `headless.(*Scroll).RevealRange` and `headless.(*ScrollLayout).RevealRange` were
  removed; use the corresponding `Reveal(first, last)` method.
- `headless.Root.Of` was removed. Use `root.SetContent(widget)` to replace the next
  tree and `root.Content()` to observe it; `headless.NewRoot` remains the sole
  construction entry.
- `headless.(*Table[T]).Unsorted` was renamed to `headless.(*Table[T]).ClearSort`. The
  name now describes a state-changing operation rather than reading like a bool query.
- `kit.NewDiff` now accepts one `kit.DiffConfig`. Put `Theme`, `Glyphs`, `Hunks`, and
  the optional initial `Numbers` policy in that value.
- `kit.(*Diff).ShowNumbers` was renamed to `kit.(*Diff).SetNumbers`, matching the
  other explicit lifetime mutations on Diff.
- `kit.NewPanel` now accepts one `kit.PanelConfig`. Put the complete `Box` and
  focusable `Content` in that value.
- `kit.NewCell` was removed. Construct `kit.Cell{Preferred: ..., Paint: ...}` directly;
  `kit.LabelCell` remains the one adapter for plain labels.
- `kit.(*Composer).Text`, `kit.(*Composer).SetText`, `kit.(*Composer).Empty`, and
  `kit.(*Composer).Reset` were removed. Use `composer.Editor().Text`, `SetText`,
  `Empty`, and `Clear`; the editor is the sole owner of content and history.
- `kit.(*Dialog).Show`, `kit.(*Dialog).Dismiss`, `kit.(*Dialog).Open`, and
  `kit.(*Dialog).Trigger` were removed. Use the same operations on
  `dialog.Controller()` so every dialog behavior remains discoverable on one owner.
- `kit.(*Settings[T]).SetItems`, `kit.(*Settings[T]).Items`,
  `kit.(*Settings[T]).Current`, `kit.(*Settings[T]).Selected`, and
  `kit.(*Settings[T]).Scroll` were removed. Use the settings `Controller()` for all
  list state and navigation.
- `kit.(*Tree[T]).Focused` was removed. Use `tree.Controller().Focused()` beside the
  tree's other hierarchy and selection operations.

## [0.12.0] — 2026-08-14

Every value here has one owner and one boundary where ownership changes hands, and
each of those boundaries now fails a test when it stops being one. An editor's text
has a single canonical storage rule, a single replacement operation and a single
grapheme-and-element settlement. A render projection owns its storage rather than
sharing slices with the editor it reflects, so drawing cannot reach into undo history
that belongs to someone else. A caller's accessor is the current value rather than a
seed that a component then shadows and lets drift.

The gates came with them. The draw purity comparison now includes complete undo, redo
and kill histories rather than only the text and cursor a reader would think to check;
a source-derived contract test requires every exported accessor owner to prove both
directions of ownership, so a new controlled component cannot inherit only the
convenient half; and `go vet` refuses to copy the mutable owner at all.

Consolidating the boundaries is what made them cheap. Once each question had exactly
one place to ask it, that place could be made to inspect only what its answer depends
on: ASCII cursor stepping, ordinary typing and byte-to-column projection no longer
rescan a logical line to prove something about a part of it they never read.

Editor text now has one canonical storage boundary. `text.Printable` replaces invalid
UTF-8 and removes control characters while retaining tabs; setting,
inserting, replacing, pasting and atomic-element insertion all pass through that same
rule. CRLF and carriage returns become logical line breaks in a multi-line editor and
spaces in a one-line editor, so byte offsets, cursor positions, element ranges and
drawn cells cannot disagree about invisible input.

Handled no-op edit actions, vertical movement and loss of focus now close the current
typing run. The next insertion therefore owns an undo snapshot even when it follows an
empty kill, yank, yank-pop, redo, cut or paste, a rejected control character, a move to
another visual row, or a focus round trip.

Drawing a `headless.Text` now builds an independently owned render projection instead
of applying semantic setters to a shallow copy of its editor. Draw therefore cannot
clear shared undo storage or mutate another slice-backed editor subsystem. The draw
purity gate now includes complete undo, redo and kill histories rather than observing
only current text and cursor state. `Editor` also carries the standard `go vet`
no-copy marker, turning future copies of the mutable owner into build-time findings.
The controlled and initialized branches now fill one explicit projection shape and
share the same one-line normalization boundary, so appearance and sanitization cannot
drift according to whether an event happened before the first frame.

ASCII cursor stepping and ordinary typing no longer rescan the complete logical line.
Shared immutable line-ending replacers remove per-keystroke construction, grapheme
settlement has a constant-time ASCII path, known cursor boundaries skip redundant
validation, and word movement walks each cluster once. Arbitrary external byte offsets
retain the complete Unicode validation path. Printable ASCII also has one shared
byte-to-column fast path for width, offset and column projection; Unicode, tabs and
controls continue through the complete grapheme and terminal-width authority. Offset
and column queries inspect only the prefix their answer depends on, so a cursor near
the start of a long line does not scan an unrelated suffix merely to prove it is
ASCII.

Editor cursor placement now has one grapheme-and-element settlement path. Public byte
ranges expand to whole grapheme clusters, `text.NextCluster` and `text.PrevCluster`
handle offsets inside UTF-8 and grapheme clusters symmetrically, vertical movement
maps terminal columns rather than copying byte offsets, and word movement cannot land
inside adjacent atomic elements. Insertion also settles segmentation that reforms
across its boundary, so subsequent edits cannot split the resulting cluster.

Transcript row windows now consistently mean the documented absolute half-open
interval. Drawing, visible-block lookup and copied rows share one saturating interval
intersection, including negative starts and counts that would otherwise overflow.

Breaking. `headless.Editor.SingleLine` and `headless.Editor.Mask` are now observed and
changed through methods. `Editor.SetSingleLine` and `Editor.SetMask` own the semantic
transition instead of allowing public fields to hide existing multi-line content from
the one-line renderer. Enabling either mode flattens existing line breaks once and,
when that changes content, preserves cursor and element offsets and advances
`Editor.Revision`. It always clears history that could restore content invalid in the
new mode. A mask must have stable, visible cell geometry.

An empty `text.Edit` now leaves every `text.Mark` unchanged. `Edit.Shift` recognizes
the identity edit after clamping, before atomic-mark reachability is considered, so a
zero-width no-op inside an atomic mark cannot delete it while a real insertion still
does.

Atomic editor elements now canonicalize every line break before insertion, independent
of the editor's own single-line mode. The stored text, mark range and returned
`headless.Element` therefore describe the same one-line body, and the ordinary
separator after an element cannot be swallowed by a range measured from the
pre-normalized input.

`headless.Editor.Revision` now exposes one monotonic, process-local observation token
for semantic content. Text input, programmatic editing, atomic elements, undo and redo
advance it once; cursor, selection, scrolling, focus, clipboard requests and handled
no-ops do not. Consumers can therefore drive persistence, validation and dirty state
from the editor's result instead of coupling those policies to today's keys and action
names. All range edits now pass through one internal replacement operation, which also
makes empty replacement inside an atomic element a true no-op rather than silently
dropping the element. Controlled `headless.Text` fields use the same revision boundary,
so handled cursor and no-op editing actions no longer write unchanged values through
their accessor. Real content replacements also settle the selection at that boundary,
so whole-text programmatic changes cannot leave an anchor outside the new content;
equivalent typing does not open an unsnapshotted undo run.

Caller-owned component state now has one meaning: the accessor is the current value,
not an initialization seed plus an eventually drifting private copy. Confirm uses the
same scalar ownership path as tabs, sliders and dialogs. Text, single-choice and
multiple-choice fields project later caller writes during drawing and reconcile their
derived editor, cursor or taken-set state at the next semantic operation. A
source-derived contract test requires every exported accessor owner to prove both
directions, so adding a controlled component cannot silently test only component-to-
owner writes. Re-selecting a tab or confirmation, navigating at a boundary, repeating
an unchanged spoken answer and opening or dismissing a dialog twice remain handled
operations where appropriate without becoming false persistence events. Multi-choice
limit changes settle directly against the final limit and cannot publish an
intermediate canonical value. Tabs, sliders and dialogs now consistently report from
`Sync` whether reconciliation changed their correlated state.

Newline insertion uses the editor's sole replacement path, so it replaces a selection
and a rejected single-line newline closes rather than corrupting the surrounding undo
run. Atomic-element cursor settlement is total for the zero editor, and its storage
boundary documentation now names the intentionally separate one-line element path.

### Breaking API migration

#### components

- `headless.Editor.SingleLine` changed from a public field to a getter. Assign with
  `headless.Editor.SetSingleLine` and observe with `headless.Editor.SingleLine()`.
- `headless.Editor.Mask` changed from a public field to a getter. Assign with
  `headless.Editor.SetMask` and observe with `headless.Editor.Mask()`.
- `headless.Text.Mask` was removed. Configure and observe the field's sole editor with
  `headless.Text.Editor().SetMask` and `headless.Text.Editor().Mask()`. Invalid masks
  now panic at that setter rather than later during `Draw`.
- `headless.(*Dialog).Sync` now returns whether stack membership changed. Existing
  statement calls remain valid; callers that schedule work from reconciliation should
  use the result instead of comparing open state around the call.
- `headless.(*Tabs).Sync` now returns whether focus or the stored selection changed,
  matching `headless.(*Slider).Sync` and giving all controlled scalar controllers one
  transition result.

## [0.11.0] — 2026-08-11

One semantic operation per entry point, and every rule about that now fails a test
when it stops being true. Section 4.2's six render prohibitions are all executable:
three by a type-resolved call-graph analysis over every `Measure` and `Draw*` entry,
one by a callback-phase registry, one by staging state that a second producer cannot
overwrite, and one by the projection comparison that was already there.

This is also the largest source break in the project's history. The migration ledger
below is derived from the published tags by `apidiff` on every push; an incompatible
change cannot ship unless its exact name appears there.

Breaking. Tabs, sliders, and dialogs now have one constructor per concrete type.
Their explicit `Config` values select local or caller-owned state through an optional
typed accessor, so ownership no longer creates parallel `New` and `NewControlled`
APIs. Kit configurations include behavior, content, and appearance in one value and
construct exactly one headless controller internally; callers that need behavior
without the kit appearance construct the headless type directly.

Long positional kit constructors for forms, trees, and settings now take named
`Config` values. A dressed form reads help bindings from its headless controller
instead of carrying a second key map, so displayed shortcuts and accepted shortcuts
cannot drift. Trees keep an explicitly supplied headless controller because dressing
must not replace its caller-owned hierarchy, while settings construct their sole
controller from one complete value.

Exact semantic aliases are removed. Emptying a clipboard is the protocol's existing
`Channel.Copy(selection, "")` operation, reported through the same success result as
every other copy. `KeyboardFlags.Features.Has` is the one feature-set query, and a PTY
session uses its standard `io.Writer` contract with `io.WriteString` instead of a
second text-writing method. A directly owned terminal suspends through
`Terminal.Hand(term.Suspend)` instead of a forwarding method. Architecture tests now
reject undeclared multiple exported `New...` or `Open...` entries returning the same
concrete type, turning the one-construction-language rule into a repository invariant.
The process-terminal `term.Open` and caller-owned-PTY `term.OpenOn` entries are an
explicit, live ownership-boundary declaration rather than an invisible naming-rule
exception. The pinned `apidiff` gate now requires an exact migration entry for every
source-incompatible API change, including signature changes and interface growth,
instead of guarding removals alone.

Breaking. `kit.Tree` now has pointer receivers throughout, matching its constructor
and every other controller-backed kit component instead of allowing copied
controller values to masquerade as independent widgets.

Controlled tabs now normalize an out-of-range bound selection through the binding
itself before settling focus, so caller state, active content, and keyboard routing
cannot disagree. PTY session and transcript waits preserve `context.Cause`, allowing
test harnesses to distinguish an ordinary cancellation from the failure that caused
their surrounding operation to stop.

LaTeX symbol resolution retains only successful terminal mappings. Arbitrary invalid
macro names therefore cannot grow process-global state, while measured repeated
formula rendering keeps the bounded cache's lower latency and allocation cost.
Wheel gesture evolution and transcript viewport geometry now live with their state
objects, and inline and screen painters share one numeric CSI encoder.

Inline publication no longer emits erase-to-end after a row fills the terminal's
right margin, preserving its final cell across ASCII, wide text, styled text and
hyperlinks. The PTY assertion screen now models a terminal's pending-wrap state, so
the original failure and future right-margin regressions are observable in tests.
Input transports stamp parser batches through one `input.Stamp` operation instead of
maintaining local key and mouse type switches. `highlight.Styles` now returns the
same `highlight.Style` values accepted by `highlight.New`. `text.Line.Wrap` keeps
per-cluster presentation by reference and reserves its bounded working sets up front,
substantially reducing allocation without adding mutable cache state. Every method on
a nil `*clipboard.Channel` is now uniformly inert; the useful zero value remains the
direct OSC 52 path.

Repository gates now reject unreachable private implementation and public operations
without executable contract coverage across Linux, macOS, and Windows with a pinned
`deadcode` analyzer. Repository usage is explicitly not an API-retention criterion:
downstream capabilities survive unless an independent design review finds their
responsibility or abstraction unsound. White-box tests must use the explicit
`_internals_test.go` suffix; ordinary tests remain caller-side, making private
coupling and public evidence mechanically reviewable.

Public APIs now enforce one semantic operation per entry point. Terminal and PTY
construction use explicit `term.Config` and `ptytest.Config` values; the former
`Options` types are removed. `ptytest.Start` accepts its configuration directly and
transcript waiting is context-only; `headless`
constructs both row and column containers through `NewContainer`; the useful zero
`Editor` replaces its redundant constructor; `kit.Transcript.Commit` takes one
explicit limit instead of splitting bounded and unbounded publication across two
methods; and `Box.InnerRect` is the sole geometry-only interior query. Highlighting
now uses one reusable concrete `highlight.Renderer` for standalone and Markdown
composition, LaTeX composition calls the same rich `latex.Render` entry directly,
and image-protocol detection has one explicit `graphics.Detect` function. Link
detection now takes its optional filesystem predicate on the sole `link.Detect`
entry; wheel report conversion uses one timestamp-aware `Advance.Rows` method; and
ANSI parameters use indexed `Params.At` without a first-element alias. Layout now
has one `Flow` entry for rectangle placement, size allocation, and wanted extent;
the no-gap case is an explicit zero-gap flow rather than parallel `Axis` and
package-level convenience APIs.

Automatic colour is now a fact of the driven host rather than the process running
the framework. `term.DetectDepth` takes one explicit environment lookup, local and
SSH terminals freeze the result as `ColorHost`, and `program.Environment.Color`
exposes the same resolved fact. A custom host that omits the capability safely draws
without colour instead of accidentally consulting the server process environment.

Rendering purity now has executable coverage for intrinsic effects as well as state.
Architecture tests derive every production `Measure` and `Draw*` entry, follow its
type-resolved package-local call graph, and reject goroutines, I/O, clocks, randomness,
logging, publication, and callbacks assigned to a non-projection phase. Every retained
callback has one exact, anti-stale phase declaration, while component suites execute
every render receiver twice and keep event-callback counts in the observed state.
Filter matching and paragraph path discovery now happen at semantic update boundaries,
never lazily from `Measure` or `Draw`.

Presentation state now has one producer in each root frame. Snapshots, scrolls, and
transcript placement reject duplicate staging instead of letting sibling order choose
the last pending value; rich frame-local layouts expose explicit refinement behavior,
and frame generations prevent a saved frame from becoming valid during a later draw.
`ScrollLayout.Resize` refines the one staged scroll layout used by sticky transcripts.

### Breaking API migration

This is the complete source-breaking ledger relative to v0.10.0. CI derives it again
from the immutable module tags with the pinned `apidiff`; an incompatible exported API
change cannot ship unless its exact API name appears in this section.

#### components

- `headless.NewControlledDialog`, `headless.NewControlledSlider`, and
  `headless.NewControlledTabs` are folded into `headless.NewDialog`,
  `headless.NewSlider`, and `headless.NewTabs`; set the accessor field on their
  explicit `Config` values for caller-owned state.
- `kit.NewControlledDialog`, `kit.NewControlledSlider`, and `kit.NewControlledTabs`
  are folded into the corresponding `kit.New...` constructor. Each kit `Config`
  now carries both ownership and appearance and exposes its constructed controller
  through `Controller`.
- `kit.NewDialog`, `kit.NewSlider`, and `kit.NewTabs` now take their corresponding
  explicit `Config` value. Set `Open`, `Value`, or `Selection` there when state is
  caller-owned; the same constructor handles locally owned state when it is nil.
- `kit.NewSettings` now takes `kit.SettingsConfig`, replacing five positional values
  with named item, projection, action, key-map, wrapping, and width settings.
- `kit.NewTree` now takes `kit.TreeConfig`; its required controller and text projection
  are named alongside appearance and indentation.
- `kit.Form.Keys` is removed. Set `kit.Form.Controller().Keys` (normally through the
  controller supplied to `kit.NewForm`) and the hint row reads that same map.
- `headless.(*PointerRegion).Clear` is removed. Stage an empty rectangle and nil target
  through `headless.(*PointerRegion).Stage`, the sole operation for replacing its
  frame-local region.
- `kit.Paragraph.Links` and `kit.Paragraph.Exists` are removed. Call
  `kit.(*Paragraph).SetLinks` with `kit.LinkConfig`; detection then runs when link
  configuration or text changes rather than during frame projection.
- `headless.Columns` and `headless.Rows` are replaced by
  `headless.NewContainer`, whose axis makes the variant explicit.
- `headless.NewEditor` is removed; the useful zero `headless.Editor` is the sole
  construction path.
- `kit.(*Transcript).CommitN` is folded into `kit.(*Transcript).Commit`, whose limit
  is explicit at the one publication entry point.
- `kit.Box.Inner` is replaced by the geometry-only `kit.Box.InnerRect`.
- The value method set `kit.Tree[T].Controller`, `kit.Tree[T].Draw`,
  `kit.Tree[T].Focus`, `kit.Tree[T].Focused`, `kit.Tree[T].Handle`, and
  `kit.Tree[T].Measure` is removed. Keep the `*kit.Tree[T]` returned by its
  constructor; copying a controller-backed tree never made an independent widget.

#### core

- `clipboard.(*Channel).Clear` is replaced by
  `clipboard.(*Channel).Copy(selection, "")`, the protocol's single spelling for
  emptying a selection.
- `input.KeyboardFlags.Has` is replaced by
  `input.KeyboardFlags.Features.Has`, keeping membership on the feature-set type.
- `ansi.Params.First` is replaced by `ansi.Params.At(0)`.
- `graphics.Place` and `graphics.Delete` are folded into `graphics.Image.Paint` and
  `graphics.Image.Erase`; the image now owns operations that require its identity.
- `graphics.DetectIn` is replaced by the sole `graphics.Detect` entry.
- `input.(*Advance).At` and `input.(*Advance).By` are replaced by
  `input.(*Advance).Rows`, which owns timestamped gesture evolution.
- `layout.Axis.Rects`, `layout.Divide`, and `layout.Wanted` are replaced by methods
  on one explicit `layout.Flow` value.
- `link.DetectIn` is folded into `link.Detect`, whose optional filesystem predicate
  is explicit.
- `term.DetectDepthIn` and `term.DetectLocaleIn` are replaced by `term.DetectDepth`
  and `term.DetectLocale`, both of which require the driven terminal's environment
  lookup.
- `term.Options` is replaced by `term.Config`.
- `program.Config.Terminal` now has type `term.Config` rather than the removed
  `term.Options`; its field name and zero-value behavior are unchanged.
- `term.DetectGraphics` has no process-global replacement. An opened terminal owns
  the answer through `term.(*Terminal).Graphics`; an adapter that owns terminal facts
  calls `graphics.Detect` directly.
- `term.(*Terminal).Suspend` is replaced by `term.(*Terminal).Hand(term.Suspend)`.
  `program.Session.Suspend` remains a distinct host-capability operation: unlike a
  generic handover, it must not stop a process when a custom host has no handover.

#### highlight

- `Background`, `Lines`, and `Of` are replaced by the reusable `Renderer` returned
  by `New`; standalone and Markdown rendering now use the same object.
- `Styles` now returns `[]Style`, the values accepted directly by `New`, instead of
  requiring every caller to convert names from `[]string`.

#### latex

- `Of` is removed. Call `Render` inside the consumer-owned Markdown adapter so the
  same rich `Formula` result remains observable in every composition.

#### ptytest

- `(*Session).Type` is replaced by `io.WriteString(session, text)`; `Session` already
  implements `io.Writer`.
- `(*Transcript).WaitWithin` is replaced by `(*Transcript).WaitFor` with a caller-owned
  context.
- `Options` is replaced by `Config`.
- `StartWith` is folded into `Start`, which accepts that `Config` directly.

## [0.10.0] — 2026-08-10

Optional content is a fork rather than a chain, and the claims this repository makes
about itself now have guards that fail when they stop being true.

0.9.0 was prepared but never tagged: its gate refused a half-finished documentation
move, and a version nobody can fetch does not belong in this file as one. Its notes
are part of this release.

The polished kit now proves all three caller-owned controller paths end to end.
Executable package examples cover controlled dialogs, sliders, and tabs; the
dashboard coordinates tab shortcuts and settings through bound application values,
and the streaming example observes its bound modal state without a shadow copy.

The program package is organized around its existing responsibilities — public
runtime contract, configuration, host boundary, event loop, output settlement,
inline publication, and clocks — without adding an interface or changing an exported
signature. GitHub Actions now hashes every module `go.sum` through one recursive
cache path, so the workspace root no longer disables setup-go caching and a new
module does not require another cache list entry.

Committed fuzz crashers can no longer become silent orphans when a target is renamed
or removed. The architecture gate matches every `testdata/fuzz/<Name>` directory to
an actual `func <Name>(*testing.F)`, and the parser's invalid-UTF-8 paste regression
now follows the broader valid-text property that owns it. Fuzz corpus files and
visual goldens both have repository-level LF contracts on every checkout platform.

The bilingual documentation now builds as a searchable VitePress site with stable
English and Chinese routes, task-oriented navigation, module selection, symptom-led
troubleshooting, and a fourteen-command learning catalog. CI compiles the site and
GitHub Pages deploys the exact checked artifact from `main`; generated files are not
committed.

Documentation tests now require every page to declare its purpose, keep one matching
Chinese route, preserve heading structure, and link every executable example exactly
once in both catalogs.

Same-repository GitHub links are now checked against the current checkout instead of
being mistaken for uncheckable web links. Missing source files, directories and
Markdown anchors therefore fail the architecture gate whichever link form a page
needs for VitePress.

`grid.Screen` and `grid.Inline` now compose one private frame buffer that owns their
front and back surfaces, dimensions, terminal ground, and colour depth. Resize,
frame start and buffer exchange consequently have one implementation, and colour
depth no longer has two candidate sources of truth.

Brand exploration batches are ignored by path, so only the two approved marks enter
the documentation site and a future batch is excluded by default. Documentation
audit, lint, route validation, and static compilation are now one locked
`npm run docs:check` gate shared by CI, Pages, contributors, and releases.
Visual golden files now declare LF as repository data, so Windows and Unix runners
compare the same bytes instead of inheriting each checkout's line-ending policy.
Documentation checks normalize CRLF at their input boundary, preserving Markdown's
platform-neutral semantics while still validating frontmatter and anchors on Windows.

Optional content is a fork rather than a chain. Markdown, highlighting and
mathematics are peers that terminate at `core/text`; none imports another, any subset
composes, and each is usable on its own. A program that shows no mathematics never
acquires a TeX parser, and one that shows no code never acquires a lexer.

Added the optional `latex` module. It parses a deliberately bounded mathematical
LaTeX subset into immutable, copyable terminal rows with fractions, roots, scripts,
symbols, Unicode/ASCII furniture, source-preserving errors, and no external process
or image-only path. `Formula` shares the repository's `grid.Drawable`, measurement,
and row-selection contracts; parser panics and hostile input do not cross its API.

Breaking. Markdown code highlighting and display mathematics now use one
`Look.SetRenderer` registry keyed by stable semantic blocks. `Look.Highlight` is
removed rather than kept beside a second extension API. `$$` blocks and fenced
`math` blocks both publish `DisplayMath`; fenced code publishes `FencedCode`. Parser
nodes remain private, sibling modules return only `core/text` lines, and missing
renderers preserve source.

Breaking. `core/text.UTF8Locale` and the unused `WrapAll` convenience function are
removed. `core/text.PrefersUnicode` is the single locale policy shared by component
and formula glyph selection, including the modern default for an absent locale.

The `read` example exercises the complete composition while arbitrary chunk
boundaries cross code and `$$` blocks: Markdown retains each open fence,
`highlight.Of` and `latex.Of` render their semantic bodies, and only finished blocks
are published to scrollback. Both optional modules retain their independent entry
points: highlighting returns styled lines and a formula is a measured, selectable
drawable without involving Markdown.

Fixed extension renderers now preserve the documented distinction between declining
with nil and intentionally producing no rows. LaTeX scripts allocate only the bands
they occupy, and unbraced numeric superscripts and subscripts compose in either order
despite the external parser's Go-number tokenization. CI derives local module
replacements from the workspace module list instead of maintaining two more lists.

Three focused commands now show the content layers before the streaming example adds
lifetime management: `examples/markdown` renders a finished document,
`examples/latex` draws a formula directly, and `examples/content` composes Markdown,
Highlight, and LaTeX through the consumer-owned semantic registry.

Documentation now provides one bilingual learning path from a core-only component,
through headless composition and optional content, to bounded streaming and a full
agent interface. Every step names one tested example, and the architecture gate
keeps the order, translations, root entry points, links, and executable slices from
drifting apart.

## [0.8.0] — 2026-08-10

One thing should exist once. A measured-drawing contract, a module list, a piece of
transcript geometry, a width memo, a documentation link: each of these had two copies
somewhere in this repository, and every pair could disagree without anything noticing.

Breaking. `kit.Diff` is now constructed with `kit.NewDiff`; its hunks and appearance
are changed through methods rather than exported fields. `kit.GlyphsFor` accepts an
already-resolved locale, and `program.Environment.Locale` obtains that fact from the
new optional `LocaleHost` capability. Clipboard read requests now report admission:
`PasteHost.Paste`, `program.Clipboard.Paste`, `headless.Clipboard.Paste`, and
`headless.Editor.Paste` return `bool`. There are no compatibility aliases.
`headless.MultiSelect.Limit` is replaced by `SetLimit` and `Limit`, so every change
settles the selected set through the controller instead of bypassing its invariant.

This round is also deliberately breaking. Frame-derived transcript and scroll
geometry now has one public path: `Scroll.Layout`, `Transcript.Resize`,
`Transcript.Layout`, and `Transcript.Draw` are removed in favour of `Stage` and the
layout value it returns. Permanent inline output likewise has one path:
`program.Printable` and `InlineRuntime.PrintRows` are removed; passive content shares
the lower `grid.Drawable` contract, and both `grid.Inline.Print` and
`InlineRuntime.Print` accept that object directly.
`kit.Message` now implements passive content through a pointer so it can own its
private wrap cache.

### Changed

- **The reader path now grows from the actual minimum.** `examples/hello` uses only
  `core` and states the complete two-method component contract. The README, first
  interface tutorial, streaming guide, testing guide, and example catalog then add
  layout, headless behavior, appearance, publication, and real-PTY proof in that
  order. English and Chinese task guides carry the same compilable starter program.

- **Module membership has one executable source.** CI and the coordinated release
  script both consume `scripts/modules.sh`, which derives the complete and public
  module sets from `go.work`. A module can no longer be added to the workspace while
  remaining absent from one of those gates.

- **Passive content pays for visible work.** Paragraphs, code gutters, messages,
  palettes, diffs, tables, line numbers, and Markdown all consume the clip already
  carried by `grid.View` instead of walking hidden rows. On an M4 with 10,000 retained
  rows and a 40-row viewport, steady-state code drawing falls from about 11 ms and
  799 kB to 0.12 ms and 5 kB; a message falls from about 12 ms and 34 MB to 35 µs and
  1.2 kB; and a 10,000-item palette falls from roughly 90–112 ms to 0.24 ms.

- **Measurement and publication have one vocabulary.** `grid.Drawable` is the
  lowest common measured-drawing contract. Headless blocks add lifetime meaning by
  embedding it, while the runtime and kit printer consume it directly. Callers no
  longer choose between a measured object and a separate row-count callback.

- **Search closure settles ownership synchronously.** `Search.Close` now waits for
  its worker to exit and for `Results` to close; it returns with no live corpus or
  unread result retained. Joining rows and matching them are separate cancellation
  phases, so a close or newer query arriving during the join does not also wait for
  a now-unobservable regular-expression pass.

- **A diff owns and memoises its physical layout.** Hunks are copied on entry and all
  mutations invalidate one private width cache, so measurement and drawing consume
  the same rows without exposing stale-cache states. In the committed frame benchmark,
  a 1,000-line diff at 100 columns and a 60-row viewport falls from about 23.2 ms,
  107 MB and 73,000 allocations per frame to about 0.65 ms, 1.4 kB and 60 allocations
  on an M4. Stale diff, paragraph, markdown document and stream caches release their
  references as soon as their source is replaced.

- **Clipboard backpressure is observable.** OSC 52 can correlate only one read at a
  time. A caller now receives false when a host cannot read or an unidentified request
  is still live, while accepted answers continue to arrive as ordinary paste events.
  The consumer-side editor interface and the runtime capability use the same shape.

- **Character locale follows the driven terminal.** Local terminals freeze the
  environment passed to `OpenOn`; SSH hosts expose the accepted client's locale; the
  kit interprets only that stable value. A server process's locale can no longer choose
  ASCII or Unicode furniture for a remote client.

- **Wrapped links are detected once per logical line.** Drawing and hit testing now
  share one row projection, so a long linked paragraph no longer rescans its complete
  source for every visible wrapped row. In the 40-row M4 benchmark this falls from
  about 28 ms and 281 allocations to 0.86 ms and 46 allocations.

### Added

- Documentation links and GitHub heading anchors are checked from the repository
  architecture module. The getting-started programs are extracted from both
  languages and compiled against the current local `core`; the example catalog
  similarly discovers every command and requires one entry, package comment, and
  test.
- Release and community facilities now include a maintainer release guide, private
  security policy, structured bug and capability reports, and a pull-request
  checklist tied to ownership, dependency direction, tests, and documentation.
- CI and the release gate pin `shfmt` for the scripts that derive module membership
  and execute coordinated releases; shell formatting is no longer a review-only rule.
- Example visual goldens can be deliberately regenerated with `go test -update`.
- Regression gates cover diff layout reuse and retention, locale precedence and SSH
  propagation, clipboard request admission, and a thematic break used as list content.
- Clipped-drawing benchmarks and tests cover large paragraphs, code, messages,
  palettes, and table callbacks, keeping viewport cost tied to visible work.

### Fixed

- Paragraph measurement now uses the same one-column floor as messages, diffs, and
  Markdown. A parent asking before it has assigned width no longer receives a false
  zero height, including when the paragraph's indent consumes the available width.

- The Go reference badge now points to the published `core` module rather than the
  intentionally empty repository root. Contributor commands include `ssh`,
  Dependabot scans every dependency-bearing `go.mod`, and stale documentation anchors now fail
  locally instead of becoming dead links after merge.

- `clipboard.Channel.Answer` now documents and tests its actual ownership rule:
  malformed or unrelated parameters leave the live request intact, while a matching
  selection with an unreadable payload settles it as a failed answer.

- Width memos are immutable snapshots. Copying a paragraph, code block, message,
  diff, or Markdown document after layout and then changing the copy can no longer
  clear or rewrite rows the original still considers valid. Markdown documents also
  detach their block storage before appending, so independently grown copies cannot
  overwrite one another through spare slice capacity.

- Shrinking a command history while its current entry is removed now leaves the walk
  immediately before the oldest retained entry; moving forward no longer yields
  successful empty entries. Multi-select limits also constrain initial bindings,
  option replacement, interactive toggles, and runtime limit changes through one
  enforcement path.

## [0.7.0] — 2026-08-10

An environment fact belongs to the terminal being driven, not to the process doing
the driving. Following that one sentence through the library is most of this release.

Breaking, and the widest set so far. Every function that reads the environment now
takes `func(string) (string, bool)` rather than `func(string) string`, because the
difference between unset and empty is a fact a remote session has and a `getenv`
shape throws away: `graphics.DetectIn`, `input.WheelFor`, `kit.GlyphsFor`.
`term.OpenOn` and `term.Options.Modes` take that lookup as an argument.
`term.Options.Keyboard` is an `input.KeyboardFeatures` set rather than a bool, and
the five `input.Kitty*` constants are `input.Keyboard*` of that type;
`input.KeyboardFlags.Flags` is `.Features`. The `clipboard` package's `Copy`,
`Clear`, `Request` and `Parse` are methods on `*clipboard.Channel`, `Parse` is
unexported, and `Selection`'s values are ordinals rather than their wire bytes.
`markdown.Block`'s six exported fields are gone; a block is measured and drawn
instead. There are no compatibility aliases.

### Changed

- **Terminal facts follow the terminal, not the process.** `term.Terminal` resolved
  its wheel profile and image protocol from `os.Getenv` on every call, so a process
  driving two terminals had one answer for both and a test could pin neither. They
  are now resolved once, from the lookup `OpenOn` was given, and frozen for the
  session. `os.LookupEnv` survives at exactly three entry points — `term.Open`,
  `DetectDepth`, `DetectGraphics` — where the terminal really is this process's own.

  Over SSH this is not a tidiness argument. The `ssh` host now reports the client's
  wheel profile, negotiates keyboard features against the client's PTY environment,
  and reaches the clipboard beside the user rather than one attached to the server
  process. It had none of those before, and what it did read was the server's `TERM`.

- **Keyboard enhancement is a feature set that is negotiated.** Asking for the whole
  Kitty protocol was one bool and one hardcoded `\x1b[>31u`. It is now a set the
  caller states, `term.KeyboardCompatible` is the portable subset — unambiguous codes
  and alternate keycodes, without releases or text — and `Options.Modes` derives the
  exact request from the driven terminal's environment. Two known-bad combinations are
  refused there rather than by a package global: VS Code's bridge under WSL, which
  acknowledges the mode and then loses what it carries, and iTerm2, which can leak a
  release into the parent shell.

- **The clipboard is a channel with one live request.** OSC 52 has no request
  identity, so a boolean "a paste is outstanding" could hand an unrelated future
  answer to whoever asked last. `clipboard.Channel` owns encoding, tmux DCS
  passthrough, one outstanding read, selection correlation and a ten-second expiry;
  `term` and `ssh` consume the same channel through one `input.OSC.Paste`, so neither
  adapter has its own copy of the rule. The carried size is 100 kB rather than 1 MiB:
  the far end's limit is silent, and a copy that reports success and vanishes is worse
  than one that is refused.

- **A markdown table keeps its cells until its width is known.** It used to be padded
  to its widest cell at parse time, which left drawing a choice between wrapping a
  pre-joined grid and cutting the last column off. A `Block` now retains cells,
  alignments and styles; column room is water-filled at the width it is given, and a
  table that cannot afford a readable column each becomes labeled records instead of a
  grid of vertical fragments.

- **A diff wraps rather than losing its tail.** `kit.Diff` had one ellipsis path that
  silently removed the right-hand end of every long line — in a review pane, the part
  of a proposed change nobody saw. Measurement and drawing now share one width-aware
  layout, continuation rows keep the sign, colour and gutter, and line numbers yield
  before they starve the content.

  This has a cost worth stating: the layout is a value rather than cached state, so a
  measured slot builds it twice per frame and pays for every line, not the visible
  ones. A 300-line diff at 100 columns is about 5.5 ms and 17 MB per frame on an M4.
  `markdown.Doc` caches by width behind a pointer; `Diff` does not yet.

- **`Suited` fits a theme to the terminal instead of picking one.** Body text stays on
  the terminal's own foreground, and neutral structure — subtle, muted, borders,
  surfaces, selection, scrim — is mixed from the reported foreground and background, so
  a pane reads as part of the user's terminal. Accent and outcome colours still come
  from `Dark` or `Light`. If either ground colour is unknown the built-in theme is
  returned unchanged, because guessing a missing colour can erase text.

- **`Divide` and `Wanted` answer from the same code.** They agreed by inspection and
  drifted in one case. Both now ask `Slot.wanted`, and the allocation itself is a
  `division` value that cannot have its remaining room updated without its weight sum.

- **Opening a terminal acquires in one direction and rolls back through one edge.**
  Each failure path used to assemble its own list of what to undo, which is a shape
  where adding a resource creates a path that forgets an older one. Acquisition,
  activation and rollback are now three functions, and goroutines start only after
  nothing left can fail. `program.Run` is split the same way, so a host that validates
  badly cannot partly construct an interface before the component builder runs.

### Added

- **Representative screens are guarded at more than one width and colour depth.**
  `examples/internal/visualtest` composes `programtest`'s in-process host with
  `ptytest`'s screen model, so an example asserts what a terminal would actually show.
  The agent review is checked at 44 and 90 columns. This is deliberately not a blanket
  snapshot policy: state transitions stay behavioural, and goldens guard the few
  layouts whose relationships are the behaviour.

### Fixed

- `Flex(0).AtLeast(n)` was counted as wanting `n` by `Wanted` and given nothing by
  `Divide`. A weight of zero asks for no proportional share; an explicit floor is
  still a real constraint.
- A thematic break as the only content of a list item kept its bullet's column and
  dropped the bullet. It now draws.
- An empty markdown table cell no longer depends on the parser having produced a line
  for it.

## [0.6.0] — 2026-08-10

The purity invariant grows a second half and a sharper instrument, and it immediately
finds something.

Breaking. `Writer.Progress` and `FrameWriter.Progress` are `Changes`, because progress
now means the terminal's own progress indicator and one word cannot be both.
`Accessor.Get` is `Value`, so a bound value is read and written through the same pair
everywhere. `Scroll.Rows` is gone: a scroll offset is committed state and the row loop
belonged to whoever draws. There are no compatibility aliases.

### Changed

- **Measurement is held to the same purity as drawing.** Section 4.2 has always said
  "measurement and drawing are observationally pure", and only drawing had a guard.
  The classifier now walks `Measure` receivers as well, and every stateful case
  measures twice: the same answer, and no change to its semantic projection. A
  container asks every child to measure on every frame, so this is the hotter of the
  two paths and was the unguarded one.

- **A drawn field no longer chooses on the application's behalf.** The new guard found
  it. Measuring or drawing a controlled select used to seed the bound value the caller
  had not set yet, which is a rendering pass making a product decision. Initial
  presentation may read a bound value to place a cursor; only an input action or
  semantic validation writes one back.

  The instrument is what makes that observable: a counting accessor reports reads,
  writes and whether it was seeded, so a write that stores the value it already held
  is caught too. Comparing projections before and after could only ever see a value
  that ended up different.

- **An editor is drawn through a look without adopting it.** `Editor.DrawWith` lets an
  appearance component paint one projection in its own theme while the editor stays
  the single owner of its text, cursor and input configuration.

### Fixed

- A non-comparable value used as a child keeps its gesture from press to release. The
  conservative identity comparison existed and was documented; it had no test built on
  a type that would panic under interface equality, and now it does.

## [0.5.0] — 2026-08-10

Three capabilities the terminal-UI audit named, and one limitation this repository had
written into its own documentation and can now delete.

Breaking. `keymap.Pending` and `Map.Lookup` are replaced by `Map.Resolve` and
`Matcher`; `grid.View.PlaceCursor` takes the style the cursor should have. There are no
compatibility aliases.

### Added

- **A binding that is also a prefix is reachable.** `core/keymap` used to say so in its
  own documentation: without a clock, `g` could never run while `gg` might still
  arrive, so the longer sequence always won. The clock was the problem, and no layer
  inside the library is allowed to own one — the dependency graph keeps `runtime` away
  from `interaction` and `keymap` away from `program`. So the decision is a value the
  caller supplies. `Map.Resolve` is a `Resolver`: it schedules a callback and returns a
  cancel, `Runtime.After` has exactly that shape, and `keymap` still imports no clock.

  Nil resolves with the next key instead of a timer, which needs no clock at all: a
  key that can continue the sequence takes the longer binding, and a key that cannot
  settles the exact one first. A field that loses focus cancels whatever it was
  holding, so a late callback cannot move a cursor the user has already left.

  `Matcher` replaces the `Pending` value and the lookup-then-dispatch procedure every
  component had written out separately.

- **Cursor appearance is frame state.** A shape and a blink travel with the frame that
  placed the cursor, are diffed like anything else, and are set through
  `View.PlaceCursor`. `Editor.CursorStyle` is the field an application sets.

- **Native task progress is a session capability.** `term.Progress` and
  `Session.SetProgress` drive the terminal's own progress indicator through
  `ProgressHost`. It is keepalive-aware, restored across a handover, and cleared when
  the session closes, so a program that hands the terminal to an editor and comes back
  does not leave a stale bar behind on a host that shows one.

### Changed

- **The prior-art survey records outcomes, not intentions.** Six of its eight
  candidates are closed, each with the shape it took and what it deliberately did not
  become: the settings component routes actions without introducing a scope system, the
  kill ring stayed private to `Editor` rather than becoming a package, and the
  paste-into-chip recipe lives in `examples/composer` where the threshold and the label
  are the application's.

## [0.4.1] — 2026-08-09

Additive. Nothing exported changed shape, so an application on 0.4.0 compiles
unchanged; what arrived is evidence for claims that were already written down, and one
worked interface that exercises them together.

The performance model had six product questions and mostly micro-benchmarks. It now
has an executable observation per question, and the numbers argue the architecture
rather than the speed: raising the ingress limit from 4 KiB to 64 KiB cuts owner
batches from 257 to 24 at the same throughput, transferring a committed block costs the
same at any session age, resize is linear in retained blocks and not in blocks ever
seen, and a 256-fold larger open markdown tail costs fifteen times more with a constant
allocation count.

### Added

- Six named benchmark families now make the architecture's performance questions
  measurable: unchanged frames, bounded producer bursts, committed transcript age,
  retained resize cost, open-markdown tail size, and unchanged complex frames.
- The examples module now includes a composable prompt and a complete deterministic
  coding-agent mock. Together they demonstrate application-owned paste attachments,
  fuzzy completion, history, bounded streaming output, committed transcript history,
  live plans, explicit tool review, cancellation, and failure settlement without
  introducing product vocabulary into framework packages.

## [0.4.0] — 2026-08-09

This is a repository-wide correctness and ownership pass over the foundations added
in 0.3.0. It removes representational escape hatches, gives repeated low-level
operations one implementation, and turns the failure cases found by the audit into
permanent tests or lint gates.

Breaking. `layout.Sizing` is now opaque and is constructed with `Fixed`, `Part`,
`Flex`, `Measured`, and `AtLeast`; combinations that could not carry one coherent
meaning are no longer representable. `ansi.Params.Private`, `Groups`, `Empty`, and
`Count` are replaced by the immutable `Marker`, `Len`, `At`, and `Group` API, whose
`Parameter` values expose read-only access and iteration. `headless.BlockID` is now an
architecture-independent `uint64` identity. There are no compatibility aliases.

### Added

- **One bounded streaming ANSI scanner.** `ansi.Scanner` is the shared framing state
  machine wherever a terminal byte stream arrives in arbitrary chunks: styled-text
  decoding and the pty screen model. It preserves incomplete UTF-8 and escape syntax
  across chunk boundaries, bounds unfinished sequences, documents borrowed pieces, and
  has chunk-invariance fuzz coverage. The input parser keeps its own framing, because
  it consumes bytes against a reusable buffer and carries drop state that a chunk
  visitor cannot express; what it shares is `ansi.Escape`, `Body` and `Final`, so the
  two cannot disagree about where a sequence ends.
- **Structural duplication is a failing lint rule.** CI now rejects independently
  reintroduced copies of the extent, coordinate, writer, identity and ANSI framing
  primitives this pass centralized. It runs per module, so it catches a second copy
  beside the first and not one in another module; the module boundary is still read
  by people.
- **The prior-art survey has a complete Chinese edition.** The README links the
  English and Chinese architecture, brand, and prior-art documents as parallel entry
  points.

### Changed

- **Layout owns one safe integer algebra.** `Sum`, `Remaining`, `Translate`,
  `Relative`, and `Scale` are the shared operations for non-negative extents, signed
  coordinates, and proportional placement. Layout sizing is a real sum type rather
  than six public fields whose precedence callers had to infer; every component now
  uses the same saturating boundary semantics.
- **Retained values cross explicit ownership cuts.** Styled lines, highlights,
  markdown blocks, diff hunks, key bindings, terminal titles, editor kill entries,
  and text-edit metadata detach from larger caller buffers before they are retained.
  `Decoder.Open` and `headless.Snapshot` now state their borrowed/reference-bearing
  contracts precisely.
- **Long-lived collections have one amortized storage model.** A generic FIFO private
  to `core` backs dispatch, program tests and terminal frames; removal clears
  references and periodically sheds oversized backing arrays. An editor's kills and a
  prompt history keep their own small bounded slices, because `core/internal` is not
  reachable from `components` and a sixteen-entry ring does not earn a boundary
  crossing a module. Text
  decoding, markdown ingress, inline assembly, and markdown rendering grow
  iteratively instead of rebuilding per chunk or recursing with document depth.
- **Stable identities are monotonic and architecture independent.** Transcript
  blocks, modal layers, tree nodes, and editor elements use non-recycled `uint64`
  namespaces and refuse exhaustion before wraparound. Arbitrary interface values are
  compared conservatively, so non-comparable application values cannot panic routing
  or selection.
- **Transport settlement releases the whole boundary.** Completed byte ingresses and
  frame writers release callbacks, dispatchers, payloads, errors, and destination
  writers once no future work can use them. Frame sequence progress is an unbroken
  publication watermark rather than the largest completion observed.
- **Tables, trees, and inline rendering compute once through their owning models.**
  Column sizing has one scan, deep trees and markdown use explicit stacks, and inline
  composition separates measurement, frame assembly, and publication instead of
  mixing phases.

### Fixed

- `io.Writer` implementations and every rendering/protocol output path now preserve
  short-write counts and errors, returning `io.ErrShortWrite` when a writer reports
  incomplete success instead of silently losing output.
- Bracketed paste remains in paste mode after a bounded chunk is emitted and until
  the actual closing sequence arrives; escape-shaped bytes across that boundary stay
  pasted text. Malformed ANSI parameters remain malformed instead of becoming valid
  defaults.
- Fuzzy matching applies Unicode simple folding, diff context arithmetic cannot
  overflow at `math.MaxInt`, and select/multiselect option replacement distinguishes
  choice identity from a possibly non-comparable bound value.
- Unknown graphics protocols and placements are unsupported rather than inheriting a
  known capability. Extreme shimmer periods, zero-span looping timelines, and clocks
  that move backwards retain monotonic, bounded state.
- Grid projection, viewport movement, transcript ranges, editor motion, scrolling,
  pointer capture, and click proximity no longer wrap at integer boundaries. Negative
  table measurements and zero-sized box interiors remain empty instead of becoming
  valid geometry elsewhere.
- Terminal and frame identity sequences cannot reuse a live identifier; ambiguous
  partial writes invalidate presentation state, and a later frame cannot make an
  older unfinished frame appear published.

## [0.3.0] — 2026-08-08

A seventh module, five components that could not be built here before, and a pass over
what a component is allowed to own.

`ssh` is the first host this repository ships that is not the terminal it is running
on, and it is one exported function: an application that has already accepted and
authenticated a session hands it over, and `core` learns nothing about servers. It is
also the first evidence that `program.Host` at three methods is a seam somebody else
can reach.

The rest of the additions are the components the
[prior-art survey](https://github.com/Tangerg/oolong/blob/042eaa1c6b13bd863f157b48f715386e8e6b61f3/docs/prior-art.md#a-general-behaviour-now-implemented) found
missing outright: a bounded numeric value, line numbers, an assembled code block,
columns sized from their content, and a settings list. Each is behaviour in `headless`
and appearance in `kit`, and the two sliders in the dashboard example drive the same
controller.

The changed half is one idea applied everywhere it was still missing: **a component
owns what it derives from.** Forms, trees, tables, timelines, histories, registries and
searches took their collections through exported mutable fields, which meant nobody
could release the storage behind them, settle focus when they changed, or promise that
drawing saw a finished state. They take them through methods now.

Breaking. `Form.Fields`, `Tree.Nodes`, `Stack.Base`, `Viewport.Content`,
`DialogTrigger.Of`, `Panel.Of`, `Spinner.Frames`, `Scrollbar.Thumb`, `kit.Braille` and
`DefaultFrameRate` are replaced by constructors and methods; `Container.Give`,
`Stack.Push`, `Stack.Contains`, `Stack.Remove` and `History.Limit` change shape because
identity is an index or a `LayerID` rather than an interface value that could panic on
comparison. There are no deprecated aliases: see the
[breaking-change policy](https://github.com/Tangerg/oolong/blob/042eaa1c6b13bd863f157b48f715386e8e6b61f3/docs/architecture.md#13-breaking-change-and-release-policy).

### Added

- **An SSH PTY is now a first-class optional host.** The separate `ssh` module
  adapts an already accepted `charm.land/ssh` session into the ordinary program
  transport without teaching `core` about servers or authentication. It owns byte
  decoding, terminal modes, causal failures and coalesced window changes for the
  call, resolves colour from the client environment, bounds peer-controlled cell
  allocation, and leaves channel closure and exit status with the application.

- **A renderer-sized screen assertion for tests.** `ptytest.Screen` incrementally
  applies the text, movement, erasure, bounded scrolling, SGR, OSC and mode syntax
  emitted by Oolong's cell and inline renderers. It exposes fixed cell text while
  explicitly rejecting device-control painters and declining terminal queries,
  input and alternate-buffer ownership.
- **A bounded editor kill ring.** Consecutive backward and forward kills accumulate
  in reading order, `Yank` restores the newest entry, and `YankPop` cycles older
  entries only while the yank remains the immediately preceding edit. The ring owns
  its strings and retains at most sixteen entries.
- **A bounded numeric control now has one behavior model and any number of
  appearances.** `headless.Slider` owns inclusive bounds, controlled or local value,
  keyboard steps, pointer dragging, committed track geometry, focus, and typed
  semantics. `kit.Slider` supplies the polished labelled track without duplicating
  those rules, and the dashboard uses the same control to change its live work rate.
- **Source gutters and code blocks share visual-row provenance.** `text.Row` can name
  its logical source line, `headless.RowGutter` is the appearance seam used by the
  editor and passive code blocks, and `kit.LineNumbers` is its reusable line-number
  implementation. `kit.Code` assembles styled `text.Line` values without making the
  component graph depend on a syntax highlighter.
- **Tables can fit columns to the content they actually draw.** A `kit.Cell` carries
  its preferred width with its painter, `Column.Fit` delegates allocation to the
  existing measured-layout path, and `TableLayout` computes the scan once and reuses
  it for every row drawn and for committed heading hit tests.
- **Settings are a real two-layer component.** `headless.Settings` composes list
  selection and scrolling with actions for the selected value; `kit.Settings`
  projects application-owned labels and values into a fitted two-column appearance.
  The dashboard uses it to edit the same live rate controller shown in another pane.

### Changed

- **Forms own their field collection and its focus transitions.** `NewForm`, `Set`,
  `Add`, and `Fields` replace the mutable `Form.Fields` slice. Replacing the field at
  a focused position now releases the old controller and transfers keyboard input to
  the new one through `Container`'s single settlement path; drawing no longer rebuilds
  children behind that owner's API.

- **Trees own hierarchy changes instead of discovering them during drawing.**
  `NewTree`, `SetNodes`, and `Nodes` replace the mutable `Tree.Nodes` slice, recursively
  copy nested node collections, rebuild the visible list only at semantic transitions,
  and release expansion paths that no longer name a branch. Drawing and measurement
  now read one already-settled selection state.

- **A table layout is an actual snapshot.** `Table.Layout` owns the column
  definitions it measured, so later edits to the table configuration cannot pair old
  boxes with new titles, alignment, or sort furniture.

- **Stateful value sequences own and validate their configuration.** `Timeline`
  keyframes now enter through `NewTimeline` or `SetFrames`, are copied, and must be
  strictly ordered; `Frames` returns a snapshot. History capacity now has the
  conventional `SetLimit`/`Limit` pair, a clearly named `DefaultHistoryLimit`, and
  rejects negative limits instead of silently treating them as defaults.

- **Every host now shares one bounded geometry contract.** `program.ValidateSize`
  guards both opening geometry and later resize events before they reach a grid
  allocation; non-positive, overflowing, and excessive peer-controlled surfaces
  return `ErrInvalidSize` instead of drawing blank, panicking, or allocating without
  a bound. `programtest` and the optional SSH adapter consume the same rule.

- **Program configuration has one side-effect-free validator.** `Config.Validate`
  owns the same Root/Inline contradictions enforced by `Run`, so a transport adapter
  can reject an impossible program before it acquires input or writes terminal
  modes instead of copying runtime rules. `FrameInterval` names its duration by what
  it is (rather than calling it a rate) and rejects a negative value instead of
  silently interpreting an invalid duration as the default.

- **Composed controls have one configuration path.** `kit.Composer` now projects
  its settings into the enclosed editor once per public entry point, and its private
  default key map is the same map used for both editing and help. Measurement,
  drawing and input can no longer observe different editor configurations.
- **Drawing a select no longer chooses for the application.** Initial presentation
  may read a bound value to position the cursor, but only an input action or semantic
  validation writes the selected option back. Rendering is therefore observationally
  pure even when the caller's current value is not among the options.

- **Retained component identity is explicit and total.** `Container` addresses focus
  by item index, optional `Item.Key` carries it across reordering, and `Stack.Push`
  returns a `LayerID` used by `Contains` and `Remove`; replacing the stack base goes
  through `SetBase`. Containers, tabs, pointer regions and modal stacks no longer
  compare open `Widget` or `Modal` interface values, so valid value implementations
  containing slices or maps cannot panic routing or become impossible to remove.

- **Search has one explicit latest-question state machine.** A mutex-owned mailbox,
  rather than a channel used as both storage and notification, now defines replacement,
  cancellation, result publication and close. Clearing a query invalidates running and
  unread work, close releases every retained snapshot, and the standard regexp engine
  remains the sole definition of matching semantics.

- **A table has one geometry API.** `Table.Layout` is now the sole operation that
  measures columns; drawing headings and cells, reading widths, and hit-testing all
  go through the resulting `TableLayout`. The convenience methods that silently
  recomputed fitted columns are removed, preventing a composed table from turning a
  linear content scan into one scan per row.
- **Built-in themes share one semantic mapping.** Dark and light themes now differ
  only in their raw palettes; the translation from palette colours to interface roles
  is defined once, so adding or changing a role cannot leave one built-in theme with
  different semantics.
- **Long-lived registries and editor histories own their storage completely.**
  Commands and completion candidates deep-copy nested values at their boundaries,
  command history detaches retained strings, editor line mutations use the standard
  slice operations that clear removed elements, and undo/redo stacks clear popped and
  evicted snapshots instead of retaining text behind spare capacity. Component keys,
  tab and option labels, dialog semantics, filter patterns, slider labels, and editor
  text likewise detach from caller backing strings at their ownership cuts.
- **Coverage-sensitive furniture has one source.** `Spinner`, `Status`, and
  `Scrollbar` now consume `Glyphs` like every other kit component; the parallel
  `Frames`, `Track`, `Thumb`, and `Braille` paths are removed. Scrollbar geometry also
  uses the same overflow-safe proportional operation as layout and sliders.

- **Proportional integer coordinates use one overflow-safe operation.**
  `layout.Scale` is now shared by layout allocation and slider value-to-track mapping;
  progress and slider rows likewise share one private label/track/value layout instead
  of maintaining two narrow-width policies.
- **Editor gutters participate in measurement, scrolling, pointer routing and
  selection geometry.** Decoration is outside copied text, clicks in the gutter are
  not mistaken for text clicks, and a masked field exposes only its mask to an
  appearance callback.
- **A table cell has one definition for measurement and drawing.** `Table.Cell` now
  returns a behaviour-rich `kit.Cell` instead of accepting a paint-only callback;
  custom cells use `NewCell` and text cells use `LabelCell`.
- **Lists can accept a frame-local row renderer.** `List.DrawRows` preserves the
  list's selection, scrolling and committed routing while a composed appearance
  reuses geometry it computed once for the frame.
- **Composed row appearances no longer rewrite their controllers.** `Tree.DrawRows`
  mirrors the list contract, and trees and filters now supply a renderer for one
  frame instead of assigning through a retained `Row` field during drawing.
- **Styled-text ownership has one primitive.** `text.Line.Clone` deep-copies spans
  and detaches their text and links; kit paragraphs, code blocks, and markdown
  documents use it at their long-lived ownership boundaries.
- **Command aliases resolve to one canonical identity.** Exact names outrank aliases,
  and recording use through an alias moves the command itself rather than adding a
  duplicate recent row.
- **Detection and image sizing close their extreme-input paths.** Link targets detach
  from source documents at the result boundary and overlapping shapes are filtered
  once instead of rescanning URLs per path; image fitting uses overflow-safe ceiling
  and nearest-ratio arithmetic for every positive `int` input.

## [0.2.0] — 2026-08-08

Ownership, everywhere it was still implicit: of a gesture handed through a boundary,
of the storage behind a value that outlived the chunk it came from, of a failure that
used to arrive as a boolean. Exported mutable fields became accessors because a
collection a caller can write to is one whose storage nobody can release, which is
what made the retention work possible rather than merely tidy.

Breaking. `Editor.HandleMouse`, `Doc.Blocks`, `Stream.Look`, `Paragraph.Lines`,
`kit.Dots` and the exported slice fields on lists, filters, containers, sticky headers
and choices are replaced by methods; `Drain` and `Present` return errors instead of
booleans. There are no deprecated aliases: see the
[breaking-change policy](https://github.com/Tangerg/oolong/blob/042eaa1c6b13bd863f157b48f715386e8e6b61f3/docs/architecture.md#13-breaking-change-and-release-policy).

### Changed

- **One boundary owns a gesture handed to a child, and it lives with the behaviour.**
  `headless.PointerRegion` replaces the private copy each appearance wrapper had:
  composer, dialog, form, tabs and panel now compose the same object, and so can an
  appearance layer this repository never ships. It keeps the rule `Container` and
  `Stack` already keep — a press decides the owner, the drag and release follow it —
  and it keeps it the same way they do, by remembering *which child* rather than
  *which rectangle*. That is the substantive change: a held gesture is now translated
  by where this frame drew its child, so a selection no longer jumps by the distance
  a resize moved the pane under it, and a child that has stopped being presented has
  its remainder dropped rather than measured against a rectangle it has left.

- **An editor routes a pointer against the frame it drew.** `Editor.HandleMouse` is
  gone; `Editor.Handle` answers a mouse event using the width from its own committed
  presentation. The width was never the caller's to choose — a press is aimed at what
  is on the screen — and asking for it was the reason wrappers needed a second way to
  reach a child at all. `Editor.At` remains for geometry queries at an explicit width.

- **A box with no room has no interior.** `Box.InnerRect` and `Box.Inner` now agree
  with `Box.Draw` at degenerate sizes instead of reporting an origin inside a region
  that does not exist. A collapsing layout produces those sizes, and a caller that
  measured with one and drew with the other was laying out against a rectangle the
  frame did not have.

- **Transcript highlighting now scales with the visible window.** Match collections
  are explicitly ordered and non-overlapping, the shape already returned by
  `headless.Search`, so a frame locates visible matches without walking session-old
  results. A fixed viewport with 100,000 earlier matches fell from roughly 174 µs to
  18 ns in the repository benchmark, with zero allocations in both cases.

- **Presentation and frame-drain failures are explicit API results.**
  `present.Presenter.Present` now preserves an owed request when frame construction
  fails, and `term.Writer.Drain` returns an error with `ErrDrainTimeout` rather than
  collapsing transport state into a boolean. `program.FrameWriter` follows the same
  contract, so custom hosts cannot silently turn a failed logical frame into an
  accepted one.

- **Cached component models now own every input that controls their derivations.**
  Documents, paragraphs, lists, filters, containers, sticky headers and form choices
  accept content through mutation methods and return snapshots; multi-choice
  selection migrates by value rather than stale position. Filter text projections,
  table ordering and streaming-markdown looks now change through
  invariant-preserving methods. The exported mutable spinner slices are gone:
  `kit.Braille()` returns an owned set and `Unicode().Spinner` is the coverage-aware
  fallback set.

### Fixed

- **Presented identity and pointer ownership are now transactional at every
  composition boundary.** `headless.Root` publishes its target with the complete
  frame and retains accepted gestures across root replacement. Kit wrappers share one
  committed child-region model, so a drag or release cannot be lost to chrome,
  collapsed layout, or a replacement child. Transcript selection settles its original
  owner even outside the viewport, and container, stack, and pointer cancellation now
  clear stale gestures before they can resume.

- **Search result streams now have a complete lifetime.** The worker closes
  `Search.Results` when `Search.Close` stops it, allowing consumers to range over the
  channel without leaking a goroutine or coordinating a second private stop signal.

- **Released content no longer survives in reusable backing storage.** Shrunk
  surfaces, paint regions, inline publication queues, component child caches,
  filtered links, document wraps, and tree rows clear discarded pointer-bearing
  slots. Streaming markdown, terminal input, and ANSI text decoders clone only their
  small undecided tails at ownership cuts, so published or consumed prefixes cannot
  remain alive through a substring or subslice.

- **Frame output is transactional through the writer boundary.** Screen and inline
  canvases include paint-region identity in their frame diff, propagate painter
  failures, complete short writes before settling, and leave failed frames pending
  instead of diffing from terminal state that never existed. Programs preserve those
  causes, stop queuing after a known output failure, and never retry a failed painter
  during teardown or handover.

- **Transport and display ownership now close as one causal lifecycle.** Programs
  capture each event and progress stream exactly once, reject missing or prematurely
  closed protocol channels, and preserve asynchronous writer failures during
  cancellation. Terminal open rolls back every acquired mode on partial failure;
  handover refuses undrained output, restores ownership even when a child panics, and
  never runs the child after a failed release.

- **Long-lived collection storage follows live state rather than peak state.**
  Owned component slices clear removed references and release disproportionate
  backing arrays after large contractions. A final byte-ingress consumer that panics
  can no longer leave producers waiting forever for its `Done` signal.

## [0.1.1] — 2026-08-07

Additive. Nothing exported was removed or changed shape, so an application on 0.1.0
compiles unchanged; the two additions are the supported way to test a program and the
live counterpart to `Box`.

### Added

- **A public in-process program harness.** `core/programtest.Host` replaces the
  examples-only fake with a supported application testing boundary. Its base type
  implements only the three required `program.Host` transport methods, so tests can
  still prove capability absence and can add individual optional capabilities by
  embedding it. Frame-driven assertions avoid polling sleeps, and all examples now
  test through this public path.

- **A live framed panel composition.** `kit.Panel` owns one focusable child, measures
  through its `Box` overhead, commits its inner routing rectangle with the root frame,
  translates pointer coordinates, and forwards keyboard ownership. A press its child
  takes owns the gesture until release, wherever the pointer then goes, which is the
  rule `headless.Container` and `headless.Stack` already keep and which a panel has to
  keep again because it is another place a gesture is handed through. `Box` remains the
  passive chrome for strings, blocks, widgets, or empty regions. The file-browser
  example proves the new composition with two framed, independently focusable panes.

## [0.1.0] — 2026-08-07

The first three architecture slices are complete and every invariant this document
can enforce now has a named executable guard. The minor version says that the shape
of a streaming program has settled; it is still pre-1.0, so [the breaking-change
policy](https://github.com/Tangerg/oolong/blob/042eaa1c6b13bd863f157b48f715386e8e6b61f3/docs/architecture.md#13-breaking-change-and-release-policy) still applies and
the modules are still one coordinated release train.

### Added

- **Architecture invariants now have complete executable gates.** Every production
  `Draw` receiver in `headless`, `kit` and `markdown` is classified as a stateful
  contract or an immutable presentation value; stateful cases draw twice, preserve
  their semantic projection, and emit identical styled cells and cursor state. The
  classification is derived from the package's own source, so a new `Draw` fails until
  its ownership class is named. The release workflow now pins `gorelease`, compares a
  proposed public module with its preceding immutable tag, reports pre-1.0 changes,
  and rejects incompatible v1+ proposals.

- **Bounded lossless byte ingress.** `program.ByteIngress` batches adjacent writes
  behind at most one owner task, bounds pending producer data, applies backpressure,
  orders a final error after accepted bytes, and cancels with its dispatcher. The
  subprocess example now uses it instead of posting one unbounded closure per read.

- **The canonical streaming interface now closes the first architecture slice.**
  `examples/streaming` combines approval, focus restoration, bounded background
  ingress, an open markdown tail, stable publication, a selectable recent window,
  cancellation, failure, resize and real-PTY coverage in one path. The new
  `kit.Transcript.CommitN` transfers only an excess finished prefix, and transcript
  input now routes wheel and configurable scrolling actions to its owned scroll state.

### Changed

- **Copyable rows are now lower-level text values.** The old
  `headless.Row` leaked component vocabulary into any document that wanted to
  support transcript selection or search. `text.Row` now carries meaningful text,
  its rendered column offset, and reversible wrap metadata. Paragraphs, messages
  and markdown documents implement the same copyable shape without markdown
  depending upward on components; gutters and markers stay out of copied text while
  hit testing and search still report screen columns.

- **Dialog and tabs are controller-owned compound controls.** `headless.Dialog`
  now owns open state, stack membership and focus restoration through distinct
  content and trigger parts; `headless.Tabs` owns an encapsulated set of tab parts
  and selection. Both have explicit controlled and uncontrolled constructors and
  expose typed structural semantics. `kit.NewDialog` and `kit.NewTabs` provide the
  polished, themeable short path while leaving their headless controller and
  appearance parts reachable. The old direct `kit.Dialog` modal and public
  `headless.Tabs.Items` mutation paths are removed.

- **Live components now commit presentation state atomically.** `headless.Widget`
  draws into a transactional `Frame`, and `headless.Root` is the program boundary
  that commits every nested `Snapshot` only after a complete logical draw. Containers,
  stacks, fields, lists, editors, viewports and dressed controls route input against
  that committed frame; scroll bounds and transcript reflow use the same transaction.
  Finished drawable content is now the separate passive `headless.Block` contract and
  enters a live tree explicitly through `headless.Static`. `Paragraph.LinkAt` takes a
  width and computes its answer instead of publishing hidden hit geometry from Draw.

- **Host input is now one causal lifecycle.** `program.Host.Input` returns an
  `EventSource` whose event channel is followed by its terminal `Err` result. The old
  bare `Host.Events` contract could not distinguish clean EOF from a known terminal,
  pipe, or remote transport failure and has been removed.

- **Transcript identities survive prefix release.** `headless.Transcript.Append`
  returns a stable `BlockID`; block operations and sticky headers use that identity
  instead of a slice index. `StartRow` and `EndRow` describe the absolute live row
  range, while `Height` now reports only rows the program still owns. The obsolete
  `Committed`, `CommittedRows`, and row-cache `Generation` model is removed.

### Fixed

- **Windows sessions now receive later resize events.** Unix retains its owned
  `SIGWINCH` subscription; Windows samples console geometry inside the terminal
  adapter, coalesces unchanged observations, and stops the observer with the session.
  Both paths feed the same ordered `input.Resize` stream without splitting ownership
  of the console input handle.

- **Modal pointer ownership now follows the visible stack.** A layer that accepts a
  press keeps its drag and release after the pointer leaves its box. Wheel and move
  events outside the top layer route through visible lower layers to the Stack-owned
  base, so a dialog no longer makes the transcript behind it silently unscrollable.

- **Partial output failures now have an end-to-end ownership proof.** A writer that
  accepts an unknown frame prefix and fails is never retried and no later frame is
  written; `Run` preserves the cause. A real-PTY teardown fault also proves that a
  failed restore sequence does not skip the independent raw-mode restoration attempt.

- **Input transport failures now reach `program.Run`.** The terminal pump records its
  read result before closing the event channel; clean EOF remains a successful end,
  while a known failure is returned with its cause intact.

- **Committing output now transfers ownership in memory as well as on screen.** A
  committed prefix has its payload references cleared and its placement storage
  removed with amortized compaction. Scroll, selection and sticky state advance with
  the released prefix, and background search keeps a row snapshot only for the scan
  using it. Deterministic storage checks and an isolated `N` versus `2N` heap test lock
  the bounded-lifetime contract.

## [0.0.5] — 2026-08-06

Every module moves. The shape of what a program is handed changed, so this is the
release that breaks most: `Loop` is gone, `Host` is three methods and a set of
optional ones, and layout speaks `image` rather than `grid`.

### Changed

- **Runtime is a concrete resource, not a provider-owned wide interface.** `Loop` and
  `InlineLoop` are replaced by `*program.Runtime` and `*program.InlineRuntime`.
  Background work keeps the concrete, zero-safe `Runtime.Dispatcher()` handle and
  posts only its state transition back; consumers needing fewer runtime operations
  declare that interface locally. Terminal facts, clipboard, session control and
  image transport are concrete `Environment`, `Clipboard`, `Session` and `Images`
  subresources instead of a flat capability catalogue.
- **A host is transport plus optional capabilities.** A `program.Host` now implements
  only `Events`, `Size` and `Writer`. The last returns the consumer-defined
  `program.FrameWriter` interface instead of exposing `*term.Writer`. Terminal
  independently useful services are named by single-method consumer interfaces:
  `GroundHost`, `WheelHost`, `KeyboardHost`, `DirectoryHost`, `CopyHost`,
  `PasteHost`, `HandoverHost`, `TitleHost`, `BellHost` and `NotifyHost`. Implementing
  one never silently depends on implementing its neighbours. `ImageHost` remains a
  coherent group because image transport and its placement geometry form one
  protocol.
- **Layout is pure standard-library geometry.** `layout.Size`, `layout.Rows`,
  `layout.Columns` and every `grid.View` dependency are removed. Layout accepts
  `image.Point`, produces `image.Rectangle` through `Axis` and `Flow` objects, and a
  `grid.View` projects those results with `View.Subs`. Flex weights are normalized to
  an architecture-safe relative range, so allocation stays in bounded integer
  arithmetic even for hostile values.
- **Protocol packages no longer prescribe widget contracts.** The unused
  provider-owned `grid.Drawer` and `input.Handler` interfaces are removed. Drawing
  and event method sets now live in `program` and `headless`, where they are consumed.
- **Input decoding and interaction policy are separate layers.** `core/input` retains
  terminal events plus serializable `Chord` and `Keys` values; actions, bindings,
  sequence progress and timeout policy move from `input.Keymap` to `keymap.Map`.
  `Action.Does` is removed because turning identifiers into labels is appearance
  policy, now owned by `kit`. The provider-owned `headless.Spoken` interface is also
  removed; the spoken-form adapter declares the smaller method set it consumes.
- **Link hits retain their domain value.** `Paragraph.LinkAt` returns a complete
  `link.Link` instead of flattening it to a string, preserving file line and column.
  Absolute file hyperlinks are encoded with `net/url`, so paths containing spaces or
  reserved characters remain valid OSC 8 targets. Detection returns the rich
  `link.Links` collection, whose `At` method replaces the detached package function.
- **Grid inspection cannot mutate storage.** `Surface.CellAt`, `View.CellAt` and
  `Surface.Row` return copies. `CellAt` uses the standard `(Cell, bool)` lookup shape
  instead of returning a misleading pointer to a detached copy. Code that only
  changes appearance uses `View.MergeStyle`; content and links continue to go through
  drawing operations that preserve wide-grapheme pairs.
- **The `core`, `internal` and `ptytest` Go floor is 1.25.** It is the lowest version
  required by the current `x/sys` and `x/term` dependencies; using a Go 1.26-only
  error helper on Windows no longer makes those modules claim a higher floor. The
  complete workspace remains on 1.26 until a coordinated release lets higher modules
  replace their existing 1.26-tagged Oolong dependencies.

### Fixed

- **A slow terminal cannot fill a hidden fixed-size queue and stop its UI.** The
  program dispatcher and terminal writer use concurrency-safe FIFO storage with
  coalesced wake-ups. Sequence assignment and frame insertion are one operation, and
  closing concurrently with producers cannot reorder frames or make `Drain` skip an
  older blocked write. `Runtime.Every` also keeps at most one tick pending while the
  interface is busy instead of growing a catch-up queue.
- **Display ownership never changes behind an unwritten frame.** Shutdown and
  `Session.Hand` now report `program.ErrFrameTimeout` when the frame writer cannot
  drain; handover does not run its callback in that state. `Session.Suspend` also
  requires a real `HandoverHost` instead of suspending while a custom host remains
  active, and a component builder returning nil is rejected at startup.
- **Geometry has defined boundary behaviour.** Negative extents and gaps normalize to
  zero, oversized insets and margins produce an empty rectangle, and aggregate sizes,
  fractions, flex weights and rectangle endpoints saturate instead of wrapping.
  Surface allocation reports an overflowing area explicitly rather than reaching an
  accidental slice panic.
- **Ambiguous interaction is refused instead of guessed.** A key binding that is also
  a prefix waits for its longer sequence, including stateless lookup. Spoken choices
  accept a unique exact label before prefixes, while duplicate labels and yes/no words
  sharing a prefix are reported as ambiguous.
- **Repository checks cover module boundaries without the workspace.** CI also tests
  each module with `GOWORK=off` and explicit local replacements, exposing undeclared
  or upward dependencies that `go.work` would otherwise mask. The Go 1.25 floor also
  compiles Linux, Windows and Darwin source and test sets, so platform-specific files
  cannot silently raise a module's declared floor.
- **The architecture rules say which way a dependency may point, not which ways it
  may not.** Each ring now declares its immediate dependencies and the rest is
  computed: the transitive closure decides whether an import is allowed, and two more
  checks refuse a ring nobody declared and a graph with a cycle in it. The rules
  themselves went from fourteen lists of everything a ring must avoid — which had to
  be edited in thirteen places to add a ring — to seventeen edges, which have to be
  edited in one.
- **A compiled example is no longer source.** The tracked `streaming` Mach-O binary is
  removed and root-level example binaries are ignored.

## [0.0.4] — 2026-08-06

Nothing exported changed. This is the tests and the inside of four functions.

`markdown` and `highlight` did not change and stay at `0.0.3`, still asking for
`core v0.0.3` — which is the version they were built against and which has not gone
anywhere. `ptytest` changed only in its own tests and takes `0.0.4` anyway: a tag
names a state of a module, and its files are not the same ones `0.0.1` named.

### Fixed

- **The test hosts put their writer away.** `term.NewWriter` has a goroutine behind
  it, and neither the `program` package's fake host nor the demonstrations'
  `fake.Host` ever closed theirs, so every test left one running. Both are now given
  the test and close the writer when it ends — a test's context is cancelled before
  its cleanups run, so whatever was drawing has been told to stop by then.

### Changed

- **A test drives the clock instead of waiting on it.** The tests that have to prove
  a negative — a stopped clock ticks no more, an idle program writes nothing, a burst
  of updates does not become a frame each — run inside a `testing/synctest` bubble.
  Waiting a while and looking again only ever proved that nothing had happened *yet*,
  and it cost the wait every run; a bubble's clock moves only when every goroutine in
  it has nothing left to do, so the same sentence is now about the program rather than
  about the machine it ran on. It also holds the program to a claim nobody had written
  down, which is how the leak above was found: a bubble does not end until the
  goroutines inside it do.
- **Three hand-rolled waiting loops are gone.** The one that watched a variable until
  a component had been built is a channel, which says the same thing at the moment it
  becomes true; the one that waited for an inline interface to draw is the `waitFor`
  that was already there; and the one in the search tests waits for the answer to be
  sitting unread, which is what that test is about, rather than for fifty
  milliseconds.
- **Current Go where it was not.** `slices.SortStableFunc` sorts a table's permutation
  rather than `sort.SliceStable`, which sorted it through reflection; `errors.Is` and
  `errors.AsType` where a bare comparison and an out-parameter were; `strings.SplitSeq`
  where a slice was allocated only to be ranged over; `t.Context()` in every test that
  had reached for `context.Background()`. `go fix -diff` reports nothing across all
  seven modules.

## [0.0.3] — 2026-08-06

First tagged version of `highlight`, which starts at this repository's version for
the reason `markdown` did. `ptytest` did not change and stays at `0.0.1`.

### Added

- **A frame can keep room for what a cell cannot hold.** `grid.Painter` and
  `View.Paint`: a region something else writes into, with one rule — a painter must
  leave the cursor where it found it, which is what makes it possible in a block
  whose whole position is relative and is exactly the property an image protocol
  needs to be usable in a region that redraws. Regions are named by what is in them,
  so an unchanged one writes nothing, a moved one is erased before it is painted, and
  a full repaint says both again. `graphics.Image` is a painter; `term.Transmit`
  sends one and `term.CellSize` says how big a cell is; `kit.Image` places it and
  draws the alternative text where there is no picture, no cell size, or no terminal
  that draws them.
- **A span carries where it points.** `text.Span.Link` survives wrapping, truncation
  and drawing, which byte offsets into the original text cannot — so the decoder
  keeps a command's hyperlinks and markdown puts an address on the words rather than
  in brackets after them.
- **`grid.Render`** turns a drawing into rows of text, for a program with no
  terminal: output being piped, a run under a build server, a transcript in a file.
- **`highlight`, a module of its own**, carrying chroma: source code into styled
  lines, which is exactly the function a markdown look asks for. One line plugs it
  in, and nothing of the highlighter reaches its API — a style is its name, a
  language is its name, and what comes back is text.
- **Seven more examples**, shallowest first: a key count, a form that is also
  answerable in words, a picker, a two-pane file browser, a dashboard of tabs and a
  sortable table, a command runner that reads its child's colours and hands the
  terminal to `$EDITOR`, and an answer arriving a few characters at a time. Each has
  a test that drives it without a terminal, which is what `program.Config.Host` is
  for.
- **A list can hold the keyboard**, so it can be one of a container's children —
  which is what a two-pane interface is made of. A dressed tree, tabs, form and
  dialog pass the keyboard and the events through as well, so a widget with a look on
  it is a widget like any other. Without the last of those the news stopped at a
  dialog's frame: a stack hands the keyboard to the layer on top, and a form inside
  one took every keystroke while drawing no caret.
- **Handing the terminal over works on Windows**, over a wait on the console and an
  event. Whether it can is now a question about the session rather than the platform:
  a console can be waited on, and a pipe pretending to be a terminal cannot.

## [0.0.2] — 2026-08-06

First tagged version of `markdown`, which starts at this repository's version
rather than at its own: the changelog is one list and a module's tag says which
entry of it a checkout is. `ptytest` did not change and stays at `0.0.1`.

### Added

- **Output read back into styled text.** `core/text.Decoder` turns the escape
  sequences a command wrote into spans, a chunk at a time: the style in force carries
  across chunks, a sequence split down the middle is held rather than printed, and the
  line no newline has ended yet is there to be drawn. `core/ansi` is the syntax the
  two readers now share, so `core/input` and this cannot come to disagree about what a
  sequence is made of.
- **Handing the terminal to a child, and suspend.** `term.Terminal.Hand` gives the
  terminal away and takes it back — the modes off in the opposite order, then cooked
  mode, then the whole of it again in reverse — with the reader off the terminal
  first, so a byte typed at the child is a byte this process never took.
  `term.Suspend` and `Loop.Suspend` are Ctrl+Z. The reader now waits before it reads
  rather than blocking in a read nothing can interrupt, which also means closing a
  session takes it off the terminal at once instead of on the next byte. Unix only,
  and it says so rather than dropping keystrokes elsewhere.
- **What a session says beside its frames.** `SetTitle`, `Bell` and `Notify` on the
  terminal, the host and the loop. The title is pushed before it is replaced and
  popped on the way out; every one of them strips what cannot go inside a sequence
  first. And `term.LogTo`, which is somewhere to write while the terminal is taken.
- **`kit.Progress`** — a bar for work with a total, with the cell it ends in drawn as
  a fraction of itself and a fixed field for the percentage.
- **`layout.Flow`, `Slot.Cross` and `layout.Part`** — room between slots, where content
  narrower than its slot sits, and a share of the whole division rather than of what is
  left. `kit.Table` and `headless.Container` use the first instead of each having their
  own; taking the table's copy out fixed a floor that was handed out when there was no
  room for it.
- **A tree, tabs, a table with a cursor, and a list with a filter**, in `headless` with
  appearances in `kit`. Three of the four are a list with something added, which is
  what keeps the selection, the scrolling, the wheel and the click in one place.
- **`anim.Spring` and `anim.Timeline`** — movement that keeps the speed it had when its
  target moves, stepped by the exact solution rather than a small step of it; and a
  sequence of keyframes, which neither of the other two can say.
- **A form answerable without a screen.** `headless.Spoken` is a question in one line
  and a line back, on all four fields; `kit.Ask` is the conversation.
- **One way to dress a widget that draws itself.** `headless.Look` is it, and the
  three that draw themselves take it: a field, the editor inside one, and a
  completion. `kit.Theme.Look` builds one from a palette, so a form and the editor
  in it cannot disagree about what a placeholder looks like. The style fields those
  widgets carried — `Editor.Style`, `PlaceholderStyle`, `SelectionStyle`,
  `Completion.RowStyle`, `SelectedStyle`, `MatchStyle`, `DetailStyle` — are gone.
- **`markdown`, a module of its own**, carrying goldmark. `Stream` publishes what is
  certainly finished once and re-renders only what is still arriving; what comes out is
  `core/text` lines, and the drawable form is a `Drawer` and a `Measurer` and nothing
  else. Code highlighting is a seam rather than a dependency.

- **A terminal can now be asked things.** `core/input` decodes the two shapes an
  answer arrives in — operating system commands and device attributes — and
  `core/term.Options.Probe` puts the two questions worth asking during startup:
  what colour the terminal draws on, and what it claims to support. The device
  attributes query goes last because every terminal answers it, so its answer
  arriving alone is how a terminal says it did not understand the other one.
- **`core/clipboard`**, and `Copy`/`Paste` on the loop and the host. The terminal
  does the copying, because over ssh or through a multiplexer it is the only end
  of the connection the user is at. A read comes back as an ordinary
  `input.Paste`, so anything that already inserts a paste needs nothing further.
- **`core/term.Relaunch`** starts the program again in place of itself, keeping
  the terminal and, on Unix, the process. It is the only way to move an interface
  between the alternate screen and the terminal's own.
- **`components/headless.Transcript`** — a session's output as blocks in one
  coordinate space, measured incrementally. Everything below is answered in it.
- **Selection** over a transcript, with copy that rejoins what the width broke and
  takes a wide character only when it lies wholly inside.
- **Search** over a transcript, off the interface's goroutine, newest query wins.
- **Sticky headers**, which keep the question on screen while the answer scrolls.
- **Editor selection, clipboard and atomic elements.** Shift with any way of
  moving is what selects; an element is a run of text that behaves as one
  character, with an identity that survives editing around it and undo.
- **`components/headless.History`** and **`Commands`** — the two halves of a
  prompt. History gives back the draft a walk interrupted; the registry ranks by
  what was typed and by what was used last, and is the first consumer `core/fuzzy`
  has had.
- **`components/kit.Transcript`** and **`Palette`**, the default look for the
  above, plus **`Glyphs`** with an ASCII fallback and **`Suited`**, which picks a
  theme from what the terminal said.
- `core/link.At` and `core/link.Map`, and `core/text.StampLink`, which is what
  finally connects finding a URL to making it clickable.
- `core/graphics` names iTerm2 and sixel alongside kitty, and says which of them
  can be used in a region that redraws.
- `core/text.Wrapped` records the byte range each row came from, which makes the
  wrap invertible — needed by links, selection and search alike.
- **File paths are links.** `core/link` finds rooted, relative and quoted paths,
  the line and column written after one, and says whether a link points at a URL
  or a file — two destinations with different meanings, not one with two
  spellings. A path is usually *not* given to the terminal as a hyperlink,
  because the terminal finds paths itself and knows the directory.
- **`core/input.Wheel`** says what a terminal's wheel reports are worth. They
  carry no magnitude and terminals send between one and three per notch, so a
  fixed number of rows per report scrolled three times as far on half of them.
- **Double-click and triple-click**, with `core/text.WordAt` deciding where a
  word is — including the three scripts written without spaces, where the script
  itself is the boundary.
- **The mouse reaches a text field.** Click to place the cursor, drag to select.
- **`headless.Transcript.Commit`** gives the leading run of finished blocks to
  the terminal, in order and once each.
- `headless.Scroll.Reveal` brings a row into the window, without which a search
  match could be found and not reached.
- A style for the selection in a text field, and `Spans`, which is what draws one
  in a wrapped field. (It is `Editor.Look.Selection` now — see the polish below.)
- **A terminal is asked what it is.** The startup probe now sends the version
  query and the secondary attributes query, and `core/input` decodes device
  control strings and the two private-marker reports. What the terminal said
  outranks the environment everywhere it is used, because environment variables
  describe the terminal a shell started in and not the one on the other end of an
  ssh connection.
- **`Terminal.Keyboard`** reads back which of the Kitty keyboard enhancements
  actually took. Asking for them is not the same as getting them, and a terminal
  that accepts unambiguous codes and gives nothing for releases is
  indistinguishable from a user who has not lifted a key.
- **`Terminal.ReportDirectory`** tells the terminal where the program is working,
  which is what lets its own path handling resolve relative paths in the output.
- `Loop.Wheel` and `Host.Wheel` carry the wheel profile to a component.

- `core/term.OpenOn` takes over a terminal that is not the process's own, which
  a program serving a session over a pty needs and which makes the package's
  lifecycle testable against a real terminal.
- `core/grid.Screen.Cursor` and `core/grid.Inline.Cursor` report where the last
  frame asked the terminal's cursor to go. Nothing could observe it before
  short of decoding the escape stream.
- `components/headless.Editor.SetCursor` moves the caret to a line and offset,
  clamped and pulled back to a cluster boundary. The editor could report where
  its cursor was and could not be told where to put it.
- Fuzz targets over the input parser, asserting properties rather than the
  absence of panics — above all that the same bytes decode the same way however
  a read happened to split them.
- Benchmarks over the cell diff, drawing and wrapping.

- **Compositing.** `core/grid.View.Blend` paints a translucent sheet of colour over
  a region, and `View.Fade` dissolves what is in one into whatever it is drawn on.
  A terminal has no alpha channel, so both resolve to opaque colours before
  anything is written — which needs to know what a cell left at the terminal's own
  colours actually is. `grid.Ground` is that answer, `core/term` asks for it with
  OSC 10 and 11, and the program hands it to the surface being drawn on. What
  cannot be resolved is left alone rather than guessed at, everywhere.
- **`components/kit.Scrim`** is what a layer paints over what it covers, and it
  lives on `Theme`: how far an interface recedes is part of its look, and a light
  one takes less of it than a dark one.
- **`components/headless.Container`** — widgets arranged in a region, and the answer
  to which of them an event is for. A key goes to the widget that has the keyboard;
  a mouse event goes to the widget it is over, in that widget's own coordinates, and
  a press is captured until the release. Every interface with two things on screen
  was doing all three by hand, and the last of them can only be answered while a
  frame is being drawn.
- **`components/headless.Focusable`** — a widget that can hold the keyboard, and is
  told when it does. A frame has one cursor, so two fields both asking for it is not
  two cursors: it is one, wherever the last of them drew. A widget nobody has told
  anything assumes it has the keyboard, which is what makes a lone field work.
- `core/layout.Axis`, `Axis.Rects` and `Wanted`. The geometry without a view, because
  a click arrives between two frames and has to be answered against the frame that is
  on screen.
- **`core/text.Edit` and `core/text.Mark`.** An insertion, a deletion and a
  replacement are one thing said three ways, and a range that has to stay over the
  same words while the text around it changes is one problem however many things want
  it — a chip in a prompt, a highlight, a search result, a diff region.
  `headless.Element` is now a mark, and the editor's two shifting routines are one
  call to `text.Shift`.
- **`core/input.Keymap`, and an action is a name.** A widget names what it can do —
  `delete-word-back`, `select-all` — and a map says which keystrokes produce which
  name. A widget owning both could express neither: there was nowhere to put a binding
  two chords long, rebinding one key meant replacing a whole struct, and the same
  widget in two interfaces could not mean two things by escape. `Chord`, `Keys`,
  `Pending` and `ParseChord` are the rest of it, and a keybinding now survives being
  written to a file and read back.
- **`Do` on everything that reads a key.** `Editor`, `List`, `Scroll`, `Completion`,
  `Stack` and `Container` answer to the name of an action, which is what makes one
  reachable from somewhere that is not the keyboard — a menu, a command typed by name,
  a test that presses nothing. It is also what lets a completion drive the list inside
  it without offering the same keystroke to the same map twice.
- `core/input.Key.At`, stamped by the terminal's reader as `Mouse.At` already was. Two
  chords in one burst are a sequence and a terminal never says so; the same two with a
  pause between them are two keystrokes that happen to be adjacent.
- **`components/headless.Viewport`** — content in a box, scrolled. There was a scroll
  position and something that drew a bar, and nothing that put the two together. It is
  short because a view is already a clipped window onto a surface: content drawn into
  one that begins above the box lays itself out at its full height and loses what is
  outside, so nothing has to be taught about being scrolled.
- **A field that holds one line**, as `Editor.SingleLine`: nothing puts a line break in,
  and text wider than the box slides sideways instead of wrapping. `Editor.Mask` is what
  each cluster is drawn as for something the screen should not show, and it holds one
  line whether it was asked to or not — a secret is one value. It is a mode of the field
  rather than a field of its own because that is the whole difference: what a cursor is,
  what selecting means and where a click lands are the same questions with the same
  answers.
- **`core/diff`** — what changed between two texts, line by line, and the hunks worth
  showing. It is beside `core/fuzzy` for the same reason that is: what changed is a fact
  about two strings and has nothing to do with a terminal. `diff.Between(old, new)` is
  a `Script`, which knows how to break itself into hunks and how to write itself out.
- **A keybinding survives a configuration file.** `Chord` and `Keys` marshal to and
  from text, so any of the usual decoders fills a keymap in without being told how.
- **A list row can be pressed**, and so can a choice and a yes-or-no. A list could be
  walked with the arrow keys and not pointed at, which is not something any list
  anywhere does. `List.Row` is told which row it is drawing, because a row is often
  about more than the item and finding the index again by comparing items is a guess
  whenever two of them are alike.
- **`components/kit.Diff`** draws one, which is what `Theme.Added`, `Removed` and
  `Context` were waiting for. It is sized, so a change taller than its pane goes in a
  `Viewport` and scrolls with no further arrangement.
- **Forms, in `components/headless`.** `Field` is one thing a form collects — it holds a
  value, says whether it is valid and answers input; `Form` is the walk between fields
  and the check across them; `Accessor` is where the value lives, which is the caller's
  own variable and not a copy the field keeps. `Text`, `Select`, `MultiSelect` and
  `Confirm` are the four of them, and `kit.Form` is the look: a theme becomes the
  handful of roles a field draws itself in, and a glyph set becomes the marks beside a
  choice. A field draws itself because a field is generic over what it holds, and
  nothing could name every kind of one — so the look travels down instead.
- **`core/grid.Inline.Append`, `Tail` and `Break`, and `InlineLoop.Append`.** Printed
  output no longer has to begin at column zero. Streaming output does not arrive on
  line boundaries, and a printer that started every piece on a row of its own turned a
  reply delivered three words at a time into three rows. What is appended is offered
  what is left of the open row and no more, so it cannot wrap and take the block's
  anchor with it, and the loop keeps offering whole rows until the caller says it has
  finished — which is the only way to lay text out against room that is not knowable
  from another goroutine.

### Changed

- `core/input.WheelFor` and `core/graphics.DetectIn` take what the terminal called
  itself, which outranks the environment.
- `Background()` on the terminal, the host and the loop is now `Ground()`, which
  carries both of the terminal's own colours and says which of them it gave. The
  background alone decides a theme; the pair is what a translucent layer mixes
  with. `kit.Suited` takes the pair.
- `kit.Overlay.Shade` and `kit.Dialog`'s backdrop are a scrim rather than a style
  merged over every cell — a style could only set one colour over everything,
  which erases what is behind instead of dimming it. A dialog dims with its
  theme's scrim and no longer carries an opinion of its own.
- A pinned header now dissolves as the next one pushes it off.
  `headless.Pinned.Fade` was being worked out and never drawn.
- **There is one way to dress a widget, and it is a field.** Every `kit` widget takes
  a `Theme`, and a `Glyphs` as well if it draws furniture; none of them carries styles
  of its own. `Palette.Dress`, `Dressed`, and the package-level `Rounded` and `Square`
  are gone — the last two were borders built from whatever glyphs the machine that
  compiled the program could draw. Text is the exception: `Label` and `Paragraph`
  take a style, because which role a piece of text plays is the caller's to say.
- `kit.Transcript.Handle` takes an `input.Event` like every other widget, and the
  click counter it used to be handed lives on `headless.Selection`, which is the only
  thing that asks.
- **`headless.Binding` is gone, and with it every `…Keys` struct.** A widget's `Keys`
  field is an `*input.Keymap`, and one map can serve a whole interface: a program binds
  its own send key alongside the field's editing keys and hands the same table to both.
  `kit.Help`, `Composer.Hints` and `Dialog.Hints` name actions and read the keystroke
  back out of the map, so a hint cannot disagree with what the key does. There is no
  `Hidden` flag any more: hiding a hint is not listing it. There is no description
  field either — an action's name is what there is to say about it, and a description
  kept beside the name is one that drifts from it.
- **Shift and tab are one keystroke.** `input.Backtab` is gone. A terminal sending the
  legacy sequence and a terminal speaking the Kitty protocol reported the same physical
  key two different ways, so a binding could only ever match one of them.
- `headless.Stack` owns the interface its layers float over, as `Base`. Owning it is
  what lets the stack say who has the keyboard.
- **An escape sequence that never completed is now read as a chord.** It used to
  become the Escape key plus the character, which made Alt+[, Alt+] and
  Alt+Shift+O unbindable. An escape pressed on its own is followed by a human
  gap and is settled by the grace timer while nothing has followed it at all;
  both bytes arriving before the pause means one burst, and a burst is a chord.
- `components/headless.Sticky` — the modal that the escape key does not close —
  is now `Insistent`, with `Insists()`. The name was needed for sticky headers,
  and two unrelated concepts under one name is cheap to fix now and confusing
  forever afterwards.
- `Transcript.Rows` returns rows that say how they join; what was `Rows()` (the
  total height) is `Height()`.
- `core/program.Host` gained `Background`, `Copy` and `Paste`. A test host that
  can say the terminal is light is a test that can check a look both ways round.
- `core/program.InlineLoop.Print` takes something that can measure itself and
  measures it on the loop's goroutine. The row-count form is `PrintRows`.
- `core/grid.EncodeRow` takes a colour depth.

### Fixed

- **A terminal's answers were being read as keystrokes.** A control sequence
  carrying a private marker is a report and never a key, and dispatch was looking
  only at the final byte: the Kitty keyboard flags reply arrived as an invisible
  control character, and the version string as fifteen keystrokes. Both are now
  covered by one rule rather than two special cases.
- The input parser's cap on a control sequence's parameter section depended on
  where a read happened to split, so the same bytes could decode differently.
- Bracketed paste could carry text that was not valid UTF-8.
- `core/term.Writer.Drain` took the wake-up the loop was owed, which hung a
  program on a machine slow enough for Drain to reach the channel first.
- A layout gave out more rows than it had when several floors did not fit.
- **Shift+Tab did not walk the keyboard backwards.** The container was bound to tab
  with shift held and terminals that do not speak the Kitty protocol send a key of
  their own for it, which nothing matched. One keystroke, one spelling.

## [0.0.1] — 2026-08-05

First tagged version of `core`, `components` and `ptytest`.
