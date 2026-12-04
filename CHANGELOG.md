# Changelog

Current public modules are independently versioned. `ui` contains the UI layers; optional dependency modules live under `extensions/`. Each release section names its module tag, for example `[ui/v0.1.0]`. The coordinated release index links to the notes published before the module split.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). These modules are pre-1.0; incompatible changes are explicit migration decisions. The [release guide](docs/guides/releasing.md) describes the current procedure.

## [Unreleased]

### Breaking API migration

#### ui

- `uitest.Start` returns a `*uitest.Run`. Call `run.Wait()` to require a successful exit, and use `uitest.Await(run, what, ready)` to receive a startup signal or report an early exit.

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

## Coordinated release archive

The original notes include the module names and migration steps in use at each release. In an offline clone, read them with `git show 9f18c09e:CHANGELOG.md`.

## [0.25.0] — 2026-10-22

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L983)

## [0.24.0] — 2026-10-12

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L1108)

## [0.23.0] — 2026-10-12

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L1128)

## [0.22.1] — 2026-10-09

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L1176)

## [0.22.0] — 2026-10-09

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L1525)

## [0.21.0] — 2026-09-24

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L1535)

## [0.20.0] — 2026-09-24

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L1723)

## [0.19.0] — 2026-09-23

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L1902)

## [0.18.2] — 2026-09-22

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L2013)

## [0.18.1] — 2026-09-22

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L2034)

## [0.18.0] — 2026-09-22

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L2046)

## [0.17.0] — 2026-09-13

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L2167)

## [0.16.0] — 2026-08-25

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L2280)

## [0.15.0] — 2026-08-25

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L2354)

## [0.14.0] — 2026-08-25

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L2420)

## [0.13.0] — 2026-08-24

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L2533)

## [0.12.0] — 2026-08-14

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L2814)

## [0.11.0] — 2026-08-11

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L2948)

## [0.10.0] — 2026-08-10

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L3157)

## [0.8.0] — 2026-08-10

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L3259)

## [0.7.0] — 2026-08-10

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L3383)

## [0.6.0] — 2026-08-10

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L3488)

## [0.5.0] — 2026-08-10

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L3529)

## [0.4.1] — 2026-08-09

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L3575)

## [0.4.0] — 2026-08-09

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L3600)

## [0.3.0] — 2026-08-08

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L3690)

## [0.2.0] — 2026-08-08

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L3867)

## [0.1.1] — 2026-08-07

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L3968)

## [0.1.0] — 2026-08-07

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L3992)

## [0.0.5] — 2026-08-06

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L4091)

## [0.0.4] — 2026-08-06

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L4183)

## [0.0.3] — 2026-08-06

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L4224)

## [0.0.2] — 2026-08-06

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L4267)

## [0.0.1] — 2026-08-05

[Read the original release notes.](https://github.com/Tangerg/oolong/blob/9f18c09eb762d47447a3e5e473f76c68bb5c78d2/CHANGELOG.md?plain=1#L4557)
