---
title: Test ownership and output
description: Test model transitions, semantic actions and terminal behavior at their owning boundaries.
contentType: How-to
---

# Test ownership and output

Language: English | [简体中文](../zh/guides/testing.md)

## Decide which tests to keep

Name the failure a caller would observe. A test earns its place by protecting a documented requirement, a failure seen in use, or a fault reproduced during development. A misplaced caret, a publication acknowledged before its bytes were written, and a module that builds only inside the workspace each have a concrete consequence.

- Exercise the real owner through its public interface. For an editing rule, drive the editor and read its text, selection or next undo. For an ordering guarantee between the program and its writer, run the session. Use a PTY for terminal modes and a terminal emulator for the effect of escape sequences on cells.
- Control only the external input, clock or failing boundary needed to expose the fault. Subscribe before triggering the action and wait for its receipt, event or teardown. A deadline should identify the phase that stalled. Once dependencies are installed, default behavior tests should run offline without credentials.
- Keep the clearest proof of each guarantee. When a component test already demonstrates a public outcome, remove duplicates that only exercise its helper, repeat its validation predicate, inspect a private cache address or compare a fake with itself. A second test belongs when it exercises a distinct failure or integration.
- Use visual review for appearance choices. Assert particular cells, cursor positions or terminal bytes when they are part of the contract. Keep compilation, module direction, documented API and distribution checks. A method count or a source spelling alone does not demonstrate behavior.

## Choose the boundary

Use direct controller tests for value and interaction policy. A control answers keys through `Bindings().Handle` without a scene; pointer reports and pastes go to a root, because the control checks them against a written frame. Use `scene.Root` candidates for attachment, focus, semantic actions, geometry and abort behavior. Use `ui/automation` for the same queries and actions a remote agent uses. Use `uitest.New` as the host in `program.ScreenConfig` or `program.InlineConfig` to run sessions in process, and `uitest/ptytest` for terminal-screen or real-PTY conformance.

For an in-process terminal adapter, open a raw pair with `ptytest.Open()`, pass the replica to `term.OpenOn`, and read or write through the primary. Use `ptytest.SetSize` on either end and close both files after the adapter returns them. Linux and macOS support this fixture.

`ptytest.Screen` models relative cursor movement with the active scroll margins. LF, VT and FF share line-feed behavior; NUL, BEL and DEL do not change cells. A tab at the right margin preserves a pending wrap. Unsupported controls return `ErrUnsupportedOutput` before later text is applied. Keep independent terminal conformance tests alongside this bounded model: silently ignoring an unknown cell-affecting command cannot prove a frame correct.

Pass `cfg.Run` to `uitest.Start(t, cfg.Run)` to run an interactive program under the test’s context. Call `run.Wait()` after sending quit and before reading the result. Use `uitest.Await(run, "builder", ready)` to receive the constructed value or report a failed or stalled startup. Cleanup also joins the program when a test ends early.

For an in-process full repaint, `host.Shows` and `host.Hides` search each decoded cell row. Cursor moves, overwrites and erasures contribute to the final result. To inspect a completed byte stream yourself, use `ptytest.DecodeScreen(size, output)`. The same decoder handles OSC titles, palette and selection colors, OSC 8 hyperlinks, clipboard metadata and recognized shell integration markers terminated by BEL or ST. It accepts a prompt-start marker at a known left margin. An opaque image or unknown cell-affecting command returns `ptytest.ErrUnsupportedOutput`. Use `host.Frame()` or `host.Frames()` for assertions about those bytes.

For an ordered visual assertion, call `host.Repaint(ctx)`. Its snapshot combines the actual canvas size, the full frame, and the output up through that frame. An ordinary write after a request does not prove the repaint happened. Bound the context so a test can also finish if the program exits before taking the request. A real PTY session closes on cancellation, including when its direct child has exited but another member of its process group retains the terminal. If a transcript token never arrived, `WaitFor` reports the reader failure or `io.EOF` once output ends. `Transcript.Screen` decodes the output written for the session's current size: each `Session.Resize` starts a new geometry, so the test neither repeats the size nor slices away output laid out for the old one. `WaitForScreen` waits until that screen shows every token, waiting past a frame still in flight.

For a click on acknowledged output, call `host.Pointer(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: position})` after `Repaint` returns. Leave `At` zero. `Pointer` captures the completed output's immutable geometry before queueing the event, so a later frame cannot retarget it. It returns false if the program has not bound its input session or if a write is still under way. Keyboard events, pointer intent and repaint requests share one FIFO. A dialog takes typed input only after a written frame shows it, so a test that opens one waits for its frame before sending keys, as a person must see it before answering.

Use `host.Send` to test physical reports with their actual arrival timestamps. A report that arrives during a write, or at the same instant, may belong to the old frame or to the new one, so it hits only what both show at its place. An expired timestamp hits nothing. Synthetic pointer intent has an explicit causal relationship with the output already observed; it needs neither a sleep nor an invented timestamp to cross a clock boundary. The event source returned by a custom host’s `Input()` can implement `program.PointerSource` to bind this capture capability for one program lifetime.

A screenshot checks appearance, but it does not prove that the same action is available to a keyboard or an agent. Pair visual assertions with action results, target lifetime, source revision or writer receipts when those facts matter.

`ptytest.Session.Wait` observes the direct child's exit while keeping its kernel identity reserved for group cleanup. A failed child returns `*process.ExitError` from `ui/core/process`. Always call `Close`, even after `Wait` succeeds; it sends the final group signal before reaping and releases the reserved process slot. The session owns the sole final wait, so do not independently reap its child or enable automatic SIGCHLD reaping. Context cancellation follows the same close path.

## Exercise transactions and failures

A terminal resize invalidates coordinates immediately. A writer receipt for the old frame can still confirm that a modal reached the output. Test this by delaying that receipt across a resize. The modal should then take keyboard input, while a click must wait for the new size to be written. Each pending frame occupies one `MaxPendingFrames` slot until its receipt arrives.

Prepare a frame, inspect that committed geometry has not advanced, then abort. Verify model changes survive while geometry remains at the previous complete frame. Admit another candidate and report physical writing separately. A queued frame is not a written frame.

Inject capacity refusal, worker completion after detach, invalid action parameters, partial writes and native-paint refusal. Stream tests compare final cells against whole-source rendering across arbitrary chunk boundaries, including forward references and split UTF-8.

For a drawable, pass its draw and measure methods to `drawtest.Run` from `ui/uitest/drawtest`. A case can return a detached semantic snapshot from `State`. The check measures twice, paints twice, and compares the encoded frames and cursors. Use `drawtest.RunPackage` when every drawing receiver in the package should have a named case.

## Bound repository fixture lifetimes

Tests inside the `ui` module share `ui/internal/scenetest` for component adapters and complete scene frames. Call `scenetest.For(t)` within each test or fuzz callback. It registers cleanup on that invocation. Helpers receive that scope explicitly so repeated draws and focus changes use the same component identity and frame sequence. Examples without a test handle use `defer scope.Close()`.

Create a benchmark scope within `b.Run` when its component is reused across iterations. If an iteration creates fresh components, close that iteration's scope before starting the next one. Closing a scope releases every owned scene root and cached adapter; process-wide fixture registries would retain completed tests and fuzz samples.

## Run repository gates

To measure virtual scrolling, run `go -C ui test ./base -run '^$' -bench '^BenchmarkVirtualWindow' -benchmem -benchtime=160x -count=7 -cpu=1`. Both benchmarks use 100,000 items and exclude initial key indexing. `Resolve` measures geometry. `ScrollFrame` mounts the visible rows, paints an 80×24 surface, commits the scene frame and acknowledges it in memory.

Run `go -C ui test ./...` for the UI and `go -C tooling test ./internal/arch` for repository architecture checks. For a cross-module change, run `go test -race ./...` in each module listed by `scripts/modules.sh`. Use `scripts/sync-workspace.sh --check` to verify the derived workspace.

Documentation tests compile the complete bilingual getting-started program, verify paired pages and validate repository links. `npm run docs:lint` checks Markdown, and `npm run docs:build` checks the published documentation graph. Follow [CONTRIBUTING.md](https://github.com/Tangerg/oolong/blob/main/CONTRIBUTING.md) for the complete pinned release gate.
