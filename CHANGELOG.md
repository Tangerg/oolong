# Changelog

## [extensions/ssh/v0.30.0] — 2026-12-04

The SSH host now uses the same input and frame interfaces as a local terminal. Applications that upgrade to UI v0.32.0 should upgrade this module in the same change. This release also updates `golang.org/x/crypto` to `v0.59.0`.

### Breaking API migration

#### extensions/ssh

- `(*Host).Input` returns `input.Source` and `(*Host).Writer` returns `term.FrameSink`. Both use the same transport contracts as a local terminal.

## [ui/v0.32.0] — 2026-12-04

Start screen and inline sessions directly from their configurations. A scope owns its workers, streams and timers. Editors can share an edit session and restore captured content in one undoable revision.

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
