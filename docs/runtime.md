# Runtime and options

`ranch.New(ranch.Options)` returns a `*ranch.Runtime`. The runtime owns the terminal, the frame buffers, and the loop that draws frames until the application quits. `New` validates the options and returns an error before touching the terminal. `Runtime.Render` starts the loop, and the end of `Render` or `Runtime.Close` restores the terminal.

Frames are drawn by the sheep render engine, the internal cell-differ renderer. The name describes the model. Each cell keeps its place between frames, and the writer sends only cells whose final value changed.

## How the sheep engine draws a frame

The runtime rotates three cell buffers through the frame loop. The front buffer holds the frame shown on the terminal. The back buffer receives the next painted frame. A third reusable buffer waits as the spare. At the end of a frame, the painted back buffer becomes the front, the old front becomes the spare, and the spare becomes the back buffer for the next paint. A frame moves through seven stages.

1. Wait for work. The loop blocks on input, terminal resize, wake signals, and selection color reports. It arms a one-shot timer only while a frame is pending, and `MaxFPS` caps scheduled draws. Input and resize events draw immediately.
2. Apply updates. Before a frame attempt, queued state updates run in order, motion values step by the frame delta, and the navigator mounts or unmounts routes. The scope graph compares recorded dependencies. When every recorded dependency still holds, no motion value is moving, and the engine has no view change, the frame is skipped and the loop goes back to sleep. A component that recorded no dependencies always renders.
3. Measure. The tree is measured at the viewport width. Height is unbounded so the logical frame can hold rows above and below the viewport for scrolling. Clean scopes return their cached measure. A rebuild invalidates the cached measure of the scope and its ancestors.
4. Paint. The back buffer starts from the previous frame. Retained scope cells are copied back for damaged regions. The tree paints cells into the back buffer and records node geometry and ink for hit testing.
5. Diff. `FinishFrame` clears cells the current frame did not paint and compares every touched cell with the previous front buffer. Intermediate writes do not matter. A cell written back to its old value clears its changed bit, so a repainted background with unchanged text emits nothing.
6. Write. For an absolute-screen incremental frame, `Writer.WriteDelta` emits only damaged row spans and erases stale tails using previous row extents. Full repaints, resizes, and inline output use `WriteWindow`, `WriteRows`, or `WriteAll`. Image transmissions are written before placeholder cells that reference them.
7. Swap. The painted back buffer becomes the front buffer, and the old front becomes the scratch buffer for the next frame.

The sheep engine stays sparse at two levels. The scope graph decides which scopes rebuild and which cached measures they reuse. The cell differ decides which cells reach the terminal. Cached scopes contribute old and new rects as damage, and a resize, reflow, or large damage falls back to a full frame.

## Options

- `ScreenMode` selects where frames are drawn. The zero value requests both modes. `ranch.InlineRenderer` draws in the normal screen buffer below the prompt. `ranch.AltRenderer` draws in the alternate screen buffer. When both are requested and the output is a terminal, the alternate screen wins because it leaves the scrollback untouched. Other outputs draw inline.
- `MaxFPS` caps scheduled frame draws per second. The default is 30, and values above 240 are clamped to 240. Input and resize events draw immediately instead of waiting for the frame timer.
- `CtrlCExit` makes `Ctrl+C` stop the loop. It is off by default, and no key quits unless the option is set or the application binds a quit key with `ranch.Quit`.
- `ClearOnExit` erases the visible inline block and deletes the images the run transmitted when the loop ends, so the shell prompt returns to that row and the terminal reclaims picture memory. Rows that already scrolled into the terminal scrollback stay there. Without it, the inline block stays on screen and transmitted pictures stay in the terminal so placeholder cells in the frame or scrollback keep drawing. The alternate screen is restored by the terminal on its own; `ClearOnExit` still releases transmitted images on that path.
- `Debug` prints an error report when the render loop recovers a panic from application code; see [Panics](#panics) and [Choosing when debug is on](#choosing-when-debug-is-on). `Render` restores the terminal, writes the report to `Out` when `Out` is a terminal, and returns the `*ranch.PanicError` as it does without `Debug`.
- `Mouse` asks the terminal to report pointer events so `OnClick`, `OnSelect`, and `OnResize` run. It defaults to false. With it off, ranch writes no mouse reporting sequences and terminal native selection keeps working.
- `Hover` reports pointer motion without a button, which lets the pointer shape change over resizable edges. It requires `Mouse` and defaults to false because terminals send more motion input in this mode.
- `WheelLines` sets a fixed row count per wheel event when positive. Zero selects the wheel accelerator described under [Scrolling](#scrolling).
- `In` and `Out` replace `os.Stdin` and `os.Stdout` with an `io.Reader` and an `io.Writer`. This is useful for tests and for embedding the runtime.
- `ImageProtocol` overrides how `Image` elements draw. The zero value detects Kitty placeholder support and falls back to half-block cells. `ranch.ImageProtocolKitty`, `ranch.ImageProtocolHalfBlock`, and `ranch.ImageProtocolNone` are the explicit values. See [Protocol images](components/image.md#protocol-images) for detection and the environment override.

An unknown `ScreenMode` bit makes `ranch.New` return `ranch.ErrScreenMode`, which is an alias for `screen.ErrUnknownMode`. `ScreenMode` is an alias for `screen.Mode`, and `screen.Default` names `Inline | Alt`. Callers that use `pkg/screen` directly also have `Mode.Validate` and `screen.Resolve`.

## Render and lifecycle

`Runtime.Render(application any) error` accepts three forms of application:

- a `Component` with a `Render() ranch.Element` method;
- a static `Element`;
- a `func() ranch.Element`.

A `Component` or function builds a new tree on each frame that is drawn. The tree is measured, painted into the back buffer, and dropped unless a scope caches it. `Render` blocks until a quit key ends the loop, then restores the terminal. Any other argument type makes `Render` return an error that wraps `ErrApplicationType`. A frame whose recorded dependencies did not change is skipped before the tree is built; see [Frame skipping](#frame-skipping).

A component can implement these optional interfaces:

- `Mounted` with `OnMount()` starts work before the first frame, such as launching a background goroutine.
- `Unmounted` with `OnUnmount()` stops that work after the loop ends and before the terminal is restored.
- `Stateful` with `ApplyStateUpdates()` runs before each frame. Embedding `ranch.StateSet` and registering states with `Use` is enough for the runtime to bind and apply them itself; this interface remains for state the runtime cannot see.
- `StateUser` with `UsedStates() []WakeBinder` is implemented by `ranch.StateSet`. `Render` binds every registered state and applies its queued mutations before each frame.
- `StateLookup` with `LookupState(key string) (WakeBinder, bool)` is also implemented by `ranch.StateSet`. It resolves a keyed store for `ranch.UseStore`.

See [State and stores](state.md) for the mutation queue, store registration, and wake rules.

## Panics

`Render` recovers a panic raised on the render goroutine by application code: a `Component.Render` or route build, a scope build callback, a state mutation applied before a frame, an element's `Measure` or `Paint`, a key or pointer handler, `OnMount`, or `OnUnmount`. It restores the terminal through the same deferred cleanup as a normal exit and returns a `*ranch.PanicError` whose `Value` is the panic argument and whose `Stack` is the stack captured when the panic was recovered. The stack starts at the call that panicked and continues through its callers. The error matches `ranch.ErrPanic` with `errors.Is`, and unwraps to the panic value when that value is an error. Recovering ends the loop; call `Render` again only after the fault is understood.

Panics are recovered only on the render goroutine, including a panic raised inside ranch's own render code. A goroutine the application starts has to recover its own panics. Hooks belong to the render goroutine, so a worker reads the state value directly, outside the hooks, instead of calling `UseState`, `UseField`, or `UseStore`. A hook called from another goroutine during a frame returns the current value and records into the frame whose build is running at that moment under a lock. The lock keeps the call from racing the build, and the dependency it records is not a substitute for reading from the render goroutine.

With `Options.Debug` set, a recovered panic is printed inline after `Render` restores the terminal and before `Render` returns. The report shows an `ERROR` badge and the panic message, the `file:line` of the panic site, the source lines around it with the panic line highlighted, and the call stack. It writes to `Out` like ordinary command output, so it stays in the scrollback and needs no key press or click to dismiss. Tabs in the source lines become spaces so the highlighted line paints as one span, and traceback argument values are trimmed from the stack rows. The report reads the source file named in the stack; when that file cannot be read, as with a binary built on another machine or with `-trimpath`, the source block is omitted and the location and stack remain. The report is skipped when `Out` is not a terminal, so tests and piped runs get the `*ranch.PanicError` with nothing extra written. `Options.Debug` adds nothing to normal frames; the report is built only after a panic is recovered.

`pkg/pretty-errors` builds and prints the report. `prettyerrors.FromPanic(value any, stack []byte) Report` turns a panic value and a stack in the format `runtime/debug.Stack` returns, such as `PanicError.Stack`, into a report. `prettyerrors.Write(w io.Writer, report Report) error` prints it as styled terminal text. `example/fatal-error-example` demonstrates several panics with `Debug` on, and takes `-alt` to draw on the alternate screen.

## Choosing when debug is on

`Options.Debug` is a switch the application owns. A zero `Options` has `Debug` false, so the report prints only when the code that builds `Options` sets the field to true. Pick the mechanism that matches how the project ships.

Set it directly:

```go
render, err := ranch.New(ranch.Options{Debug: true})
```

With a build tag, keep the flag in one file per tag.

```go
//go:build debug
package main

const debug = true
```

```go
//go:build !debug
package main

const debug = false
```

Then pass the constant:

```go
render, err := ranch.New(ranch.Options{Debug: debug})
```

`go run -tags debug ./cmd/app` prints the report on a panic, and `go build ./cmd/app` leaves it off.

With `-ldflags "-X"`, the variable has to be a string, because `-X` sets string variables only.

```go
// Set at build time with -ldflags "-X main.debugFlag=true".
var debugFlag = "false"

func debugOption() bool {
	debug, _ := strconv.ParseBool(debugFlag)
	return debug
}
```

The tag constant and `debugFlag` are separate names on purpose. `-X main.debug=true` cannot set a constant.

`runtime/debug.ReadBuildInfo` can infer whether the binary came from a working tree. It reports `Main.Version` as `"(devel)"` or a pseudo-version ending in `+dirty`, and `Settings` lists `vcs.modified=true`, `-race=true`, and other build flags.

```go
func debugDefault() bool {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return false
	}
	return info.Main.Version == "(devel)" || strings.Contains(info.Main.Version, "+dirty")
}
```

The inference only gives a starting value. `go install ./cmd/app` from a checkout and test binaries also report a development version, and a module built without VCS data has no `vcs.*` settings. Keep `Options.Debug` as the final switch: the application computes its value from the build tag, the flag, or this inference, and passes it to `ranch.New`.

Two runtime rules limit the cost of leaving the switch on. The report prints only when `Out` is a terminal, so a pipe or a test gets the `*PanicError` with nothing extra written. A recovered panic ends the loop, so the report prints at most once per `Render` call.

## Runtime methods

- `Render(application any) error` runs the frame loop and returns when a quit key stops it or the loop hits an error.
- `Close() error` restores the terminal. It is safe before or after `Render` and safe to call more than once.
- `Flush() error` sends buffered output to the terminal. `Render` flushes after every frame, so this is only needed for output written between frames.
- `BindState(state WakeBinder)` binds a state to the loop wake. Call it before `Render` for state created outside a component. States registered through `StateSet` are bound automatically. A nil state is ignored. Bound state updates call `WakeState`, so an update asks the loop to check the frame's recorded dependencies. A change to a value `Render` read draws the next frame. A change to anything unobserved is skipped.
- `Wake()` asks the loop to draw a frame regardless of the frame's recorded dependencies. Call it after a forced external change to an unbound plain field, a polled value, or anything else the engine cannot see. Bound state updates use `WakeState` and call the loop's dependency check instead of forcing a frame.
- `ScrollBy(rows int)` moves the alternate-screen viewport. Positive rows move toward older content and negative rows move toward the tail. Inline drawing ignores it because the terminal owns the scrollback.
- `SelectedText() string` returns the current pointer selection text, or an empty string when nothing is selected. A selection needs `Options.Mouse` true and starts after the pointer drags off the pressed cell over a node or parent that handles `OnSelect`. A click without a drag creates no selection. Releasing sends the text to `OnSelect`, or bubbles it to a parent, and then clears the selection so the highlight disappears on the next frame.

## Reading frame values

These functions read values for the current frame:

- `ranch.UseState(&field)` returns the field value and records that the frame read it.
- `ranch.UseField(&field)` returns a versioned field value and records one version token. It is the local-state path for large slices and maps; see [State and stores](state.md#versioned-fields-for-large-state).
- `ranch.UseStore[T](key)` returns the store value registered under `key` in the component's `StateSet`. It returns the zero value when the key is missing or the store has another type. See [State and stores](state.md).
- `ranch.TerminalSize()` returns the terminal viewport size.
- `ranch.ElementSize()` returns the box this element was given. At the root it is the frame box, which is the whole viewport on the alternate screen and the content height inline.
- `ranch.ParentSize()` returns the parent element's box. It is zero at the root.

The three size functions return zero outside `Render`. `UseState` still returns the field value outside `Render` and records nothing without an active frame. Reads from `UseState`, `UseStore`, and `UseMotion` are recorded so the next frame can be skipped when they did not change.

## Scopes

A component may return a stable `*ranch.Scope` from `Render` or place scopes inside its returned tree. The runtime discovers child scopes in the built tree and owns the scope graph: every scope records its own dependency set, parent and child scopes, cached tree and layout, cached painted cells, and the previous painted rect. A dirty child rebuilds inside a clean parent's cached tree; the runtime walks the cached tree to find dirty descendants without rebuilding their clean ancestors.

`Runtime.NewScope(build, props...)` and `ranch.NewScope(build, props...)` create a scope. `Scope.ChildScope(key, build, props...)` reuses a child by key and compares props, so equal props leave a child clean and changed props dirty only that subtree. `Scope.MarkDirty` asks the runtime to rebuild a scope after a change hooks cannot observe.

Scope callbacks run in a scope-specific hook session with access to the component's state lookup and motion set. They preserve `NavPayload` and route hook behavior. When a scope is clean, the runtime skips its build callback, reuses its cached measure, and keeps its retained cells and effects. Retained cells provide stable output for damage repair, and a retained effect pass keeps image usage, animation clocks, and motion registrations alive. Components that return plain elements use the implicit root scope and keep the original frame-skipping contract.

### Damage boundaries, cache lifecycle, and large scroll trees

A rebuilt scope emits its old and new painted rects as damage; a moved or resized scope adds its previous and current rects. A cached-tree frame keeps the previous cells, repaints the tree, and uses the scope damage rects to decide whether the frame stays incremental. The cell differ then emits only cells whose final value changed. A frame that changes too much, a resize, or an unpaintable damage hint falls back to a full repaint. Image and animation effects stay active through clean scopes' retained metadata.

Keyed scopes removed by a parent build stop waking, contribute no damage, and release their cached tree, cells, dependencies, and descendants. A scope pointer the application kept remains valid: passing it to `ChildScope` again reuses it. Builder nodes reuse their backing slices across resets, while a cached scope keeps its own painter storage so retained nodes stay valid.

A Builder ScrollView whose content is a default-styled Box of built-in Text rows takes a virtualized path: only rows intersecting the viewport paint, while each row's node and geometry stay in the tree for clicks and scrollbar drags. A Box with border, background, padding, margin, fixed size, alignment, or row layout uses the regular ScrollView painter so its chrome and layout match. The built-in handle also answers wheel and scrollbar input from the height cached by `Measure`, so scrolling a large list does not remeasure every row. Other children use the regular `ScrollView` path. Wrapped tables should be routed through the full `Table` element path with `Builder.WrapTable`; the flat table layout is for unwrapped single-line cells.

## Frame skipping

Before building a frame, the engine compares the dependencies the last rendered frame recorded:

- every `UseState(&field)` read, against a snapshot of the value it returned;
- every `UseField(&field)` read, against the field version it returned;
- every `UseStore` read, against the store version it read;
- every `UseMotion` or `MotionValue.Current` read, against the value it returned.

When every dependency still holds, no motion value is moving, and the engine has no view change of its own to paint, the loop skips the frame. `Render` does not run, the tree is not measured or painted, no terminal bytes are written, and the frame number does not advance. A frame that recorded no dependencies is always rendered, so a component has to read its rendered values through the hooks to benefit from skipping. Values read outside the hooks are invisible to the check; call `Runtime.Wake` when such a value changes.

Some changes always draw a frame regardless of recorded dependencies: the first frame, key presses and releases, pointer clicks, releases, wheel events, pointer drags, a terminal resize, scrolling the alternate screen, a pointer selection change, an active animation, and `Runtime.Wake`. Input draws because a handler can change application fields that no hook read, such as a divider width owned by a struct field. Pointer motion without a pressed button only changes the pointer shape and does not draw. A state update bound through `BindState` or `StateSet` calls `WakeState`, which asks the engine to check the recorded dependencies instead; an update that leaves every read value unchanged is skipped.

When nothing is pending the loop blocks on input, resize, and wake signals; it does not spin on a timer. Pending scheduled, wake, state, animation, and focus frames are throttled by `MaxFPS`.

## Skip boundaries

- Only values read through `UseState`, `UseField`, `UseStore`, and `UseMotion` are compared. A field read directly is invisible to the check.
- A frame that recorded no dependencies always draws, so there is nothing to compare.
- Input and resize always draw. See the list above.
- A change from a background goroutine that mutates a field directly, or through `Store` internals, does not trigger a check. Call `Runtime.Wake` after it.
- A `UseState` value the engine cannot copy safely is recorded as volatile and draws every frame it is scheduled. That covers channels, functions, values with unexported fields, cycles, and nesting deeper than 64 levels.
- `UseStore` tracks versions. Any applied store mutation draws, even when the new value compares equal. A mutation made through the value returned by `UseStore` does not bump the version.
- A `UseMotion` value that is still moving keeps drawing. A settled value that did not change is skipped.
- The first frame, scroll, selection changes, and a resize always draw. The frame number does not advance on a skipped frame.

## Screen modes and resizing

- `InlineRenderer` draws below the prompt in the normal buffer. The first frame prints in full at the cursor row. When content grows past the viewport, each new row scrolls the terminal and the rows that leave the top become terminal scrollback. The engine still keeps the full logical frame in memory.
- `AltRenderer` draws in the alternate screen buffer. The frame owns the whole viewport, and the terminal restores the normal buffer on exit. The engine owns scrolling on this screen.
- Zero or `InlineRenderer | AltRenderer` requests both. A terminal gets the alternate screen; other outputs get inline drawing.

An inline frame stays on screen after exit with the cursor below it unless `ClearOnExit` is set. Rows already in the terminal scrollback remain there. Transmitted images follow the same option: they stay in the terminal by default and are deleted when `ClearOnExit` is set.

A terminal resize runs layout again at the new size. An inline width change clears the screen and the terminal scrollback, which removes shell history above the frame, and prints the full frame again at the new width. The old rows may have wrapped for the previous width and terminal reflow makes them unreliable to reuse. An inline height-only change clears the visible screen and redraws from its top row while leaving scrollback intact. The alternate screen clears and redraws on any size change.

## Scrolling

On the alternate screen the engine owns scrolling. A frame taller than the viewport keeps its full height in the frame buffers, and scrolling moves a window over those rows.

- The wheel scrolls one row for an isolated notch and up to six rows for a fast spin. A slice of a row carries into the next event. Set `Options.WheelLines` to a positive number for a fixed row count per event. Terminals that accelerate wheel input themselves always move one row.
- `PgUp` and `PgDn` move by the viewport height minus two rows, so two rows of context stay visible. The engine handles these keys after application key handlers.
- `Runtime.ScrollBy(rows)` moves the viewport from application code. Positive rows move toward older content.
- Rows that arrive while the user is scrolled back increase the offset, so the view does not jump. Scrolling back to the tail reattaches the view to new rows.

The terminal only sends wheel events when mouse reporting is on. An alternate-screen application needs `Options.Mouse` true for the wheel. Page keys and `Runtime.ScrollBy` work without it.

Inline drawing delegates scrolling to the terminal. `Runtime.ScrollBy` does nothing inline because the rows above the frame already live in the terminal's scrollback.

## Best practices

- Read rendered state through the hooks. Use `UseState` for scalars and small values, `UseField` for large slices and maps, `UseStore` for keyed shared state, and `UseMotion` for animated numbers. Read a field directly only when the value does not affect rendering.
- Queue mutations through `State.Update` or `Store.Update`. Register states with `StateSet.Use` or `Runtime.BindState` so applied mutations call `WakeState`. Call `Runtime.Wake` after mutating an unbound plain field or a value the engine cannot see.
- Put state reads where the state is used. A root component that reads every field rebuilds the root on every change. A child scope that reads one field stays isolated, and a sibling that does not read it stays clean.
- Use stable state pointers and stable scope pointers. `UseState` compares the value behind a pointer, so a pointer to a slice element becomes stale when the slice grows. Keep pointers to struct fields. Use `Scope.ChildScope` with a stable key for list items, and reuse the returned pointer across frames.
- Batch mutations. Several writes inside one `State.Update` closure apply once before the next frame. A large in-place change should use one `Field.Mutate` call so scopes watching the field rebuild once.
- Keep `Measure` and `Paint` pure and cheap. Do not mutate application state or start I/O there. A custom element whose output depends on values outside hooks must call `Scope.MarkDirty` after the change. Elements that use images or animations keep their retained effects while a scope is clean.
- Use the Builder for large built-in trees. Reuse one Builder per component, call `Reset` before building, and keep node IDs stable for the frame. A flat ScrollView virtualizes rows only when its content is a default-styled Box of built-in Text rows. Use `Builder.WrapTable` for tables with wrapped cells.
- Let the fallback do its job. Resize, inline width reflow, and large damage repaint more cells by design. Avoid calling `Runtime.Wake` for state that hooks already track. When a frame does need a full repaint, the cell differ still writes only cells whose final value changed.
