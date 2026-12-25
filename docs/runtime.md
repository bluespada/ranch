# Runtime and options

`ranch.New(ranch.Options)` returns a `*ranch.Runtime`. The runtime owns the terminal, the frame buffers, and the loop that draws frames until the application quits. `New` validates the options and returns an error before touching the terminal. `Runtime.Render` starts the loop, and the end of `Render` or `Runtime.Close` restores the terminal.

## Frame loop

Each cell keeps its place between frames. The runtime paints a frame into a back buffer, compares it with the frame on screen, and writes only cells whose value changed.

1. Wait for work. The loop blocks on input, terminal resize, and wake signals. A one-shot timer schedules animation and periodic repaint frames, and `Options.MaxFPS` caps those scheduled draws. Input, resize, state changes, and `Wake` draw immediately.
2. Check dependencies. Queued store updates, route changes, and animation steps run first. The runtime compares the values recorded by the last frame. When nothing changed and no animation is moving, the frame is skipped.
3. Measure and paint. The tree is measured at the viewport size and painted into the back buffer. Each painted element records a node with its rect, its painted cells, and its children.
4. Diff and write. The cell differ compares the back buffer with the front buffer and emits only changed spans. A resize, reflow, or large damage falls back to a full repaint, and the differ still writes only cells that changed.
5. Swap. The painted buffer becomes the front buffer for the next frame.

## Options

- `ScreenMode` selects where frames are drawn. The zero value requests both: the alternate screen when the output is a terminal, inline drawing otherwise. `ranch.InlineRenderer` forces inline drawing and `ranch.AltRenderer` forces the alternate screen.
- `MaxFPS` caps timer-scheduled frames per second, such as animations and periodic repaints. Zero and negative values draw at 60 FPS, and values above 240 are clamped to 240. Input, resize, state changes, and `Wake` draw immediately.
- `DisableCtrlCExit` keeps `Ctrl+C` from stopping the loop. `Ctrl+C` stops the loop by default.
- `ClearOnExit` erases the last inline frame and deletes transmitted images when the loop ends. Without it, the last inline frame stays on screen and images stay in the terminal so cells in scrollback keep drawing.
- `Debug` prints a report when the loop recovers a panic from application code. See [Panics](#panics) and [Choosing when debug is on](#choosing-when-debug-is-on).
- `DisableMouse` keeps the terminal from reporting pointer events, so `OnPress`, `OnClick`, `OnSelect`, and resize drags do not run. Mouse reporting is on by default.
- `DisableHover` keeps the terminal from reporting pointer motion without a button, so the pointer shape does not change over resizable edges. Hover is on by default and requires mouse reporting.
- `WheelLines` sets a fixed row count per wheel event when positive. Zero selects the accelerator described under [Scrolling](#scrolling).
- `DisableSmoothScroll` turns off eased wheel scrolling so each wheel event moves the view immediately. Smoothing is on by default.
- `In` and `Out` replace `os.Stdin` and `os.Stdout`. Use them for tests and embedded runtimes.
- `ImageProtocol` overrides how `Image` draws. The zero value detects Kitty placeholder support from the environment and falls back to half-block cells elsewhere. See [Protocol images](components/image.md#protocol-images).

An unknown `ScreenMode` bit makes `ranch.New` return `ranch.ErrScreenMode`, which is an alias for `screen.ErrUnknownMode`.

## Render and lifecycle

`Runtime.Render(application any) error` accepts three forms:

- a `Component` with a `Render() ranch.Element` method;
- a static `Element`;
- a `func() ranch.Element`.

A `Component` or function builds a new tree on every frame that is drawn. The tree is measured and painted, then dropped unless a scope retains it. `Render` blocks until the loop stops, and then restores the terminal. Any other argument type makes `Render` return an error that wraps `ErrApplicationType`.

A component can implement these optional interfaces:

- `Mounted` with `OnMount()` runs before the first frame.
- `Unmounted` with `OnUnmount()` runs after the loop ends and before the terminal is restored.

A component that handles keys implements `KeyHandler`; see [Input](input.md#key-handlers).

## Panics

`Render` recovers a panic raised on the render goroutine, including a panic from ranch's own render code. This covers `Component.Render`, a scope build callback, a store `Update` closure called on the render goroutine, an `Element`'s `Measure` or `Paint`, a key or pointer handler, `OnMount`, and `OnUnmount`. See [Error handling](error-handling.md) for when to panic, when to keep an expected error in state, and how workers report panics.

`Render` restores the terminal and returns a `*ranch.PanicError` with two fields. `Value` is the argument passed to `panic`. `Stack` is the stack captured when the panic was recovered, starting at the call that panicked and continuing through its callers. The error matches `ranch.ErrPanic` with `errors.Is`, and it unwraps to the panic value when that value is an error.

Recovering ends the loop. Call `Render` again only after the fault is understood.

A panic on a goroutine started with plain `go` is not recovered. Start application workers with `ranch.Go` or `Runtime.Go` instead: `ranch.Go` uses the running runtime, while `Runtime.Go` targets a specific one. A panic in that worker stops the loop and `Render` returns the `*PanicError` with the worker's stack, the same as a panic on the render goroutine. Without a running loop, `ranch.Go` starts the goroutine like `go`, and `Runtime.Go` re-raises a panic that the loop cannot receive. Workers read stores with `Get`, because hooks belong to the render goroutine.

With `Options.Debug` set, `Render` prints an inline report after it restores the terminal and before it returns. The report shows the panic message, the `file:line` of the panic site, the source lines around it with the panic line highlighted, the call stack, and an `ERROR` badge. It writes to `Out` like ordinary command output, so it stays in the scrollback and needs no key press to dismiss. The report reads the source files named in the stack. When a file cannot be read, as with a binary built elsewhere or with `-trimpath`, the source block is omitted and the location and stack remain. When `Options.Out` is not a terminal, nothing is printed and `Render` returns the `*PanicError` as usual. `Options.Debug` adds no work to normal frames.

`pkg/pretty-errors` builds the report. `prettyerrors.FromPanic(value any, stack []byte) Report` converts a panic value and a stack in `runtime/debug.Stack` format, such as `PanicError.Stack`. `prettyerrors.Write(w io.Writer, report Report) error` prints it as styled text.

## Choosing when debug is on

`Options.Debug` is a switch the application owns. A zero `Options` has `Debug` false, so the report prints only when the code that builds `Options` sets the field to true. Pick the mechanism that matches how the project ships.

Set the field directly:

```go
run, err := ranch.New(ranch.Options{Debug: true})
```

With a build tag, keep the flag in one file per tag:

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

Pass the constant to the options:

```go
run, err := ranch.New(ranch.Options{Debug: debug})
```

`go run -tags debug ./cmd/app` prints the report on a panic, and `go build ./cmd/app` leaves it off.

With `-ldflags "-X"`, the variable has to be a string, because `-X` sets string variables only:

```go
// Set at build time with -ldflags "-X main.debugFlag=true".
var debugFlag = "false"

func debugOption() bool {
	debug, _ := strconv.ParseBool(debugFlag)
	return debug
}
```

The tag constant and `debugFlag` are separate names because `-X` cannot set a constant.

`runtime/debug.ReadBuildInfo` can infer whether the binary came from a working tree. It reports `Main.Version` as `"(devel)"` or a pseudo-version ending in `+dirty`, and `Settings` lists `vcs.modified=true`, `-race=true`, and other build flags:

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

## Runtime methods

- `Render(application any) error` runs the loop until it stops.
- `Close() error` restores the terminal. It is safe before or after `Render` and safe to call more than once.
- `Flush() error` sends buffered output. `Render` flushes after every frame, so this is only needed for output written between frames.
- `Quit()` stops the loop after the current frame. `ranch.Quit()` does the same for the active loop.
- `Wake()` asks the loop to draw a frame regardless of recorded dependencies. Use it after changing a value the frame does not read through a hook, such as a polled value or a plain struct field.
- `Revalidate()` asks the loop to rebuild every scope with fresh measures and draw a full frame. Use it when cached scope trees, measures, or cells depend on state no store read recorded.
- `SetScreenMode(mode ScreenMode) error` switches the screen buffer while the loop runs. The mode is resolved against the output stream, so a non-terminal stream keeps drawing inline; it returns `ErrScreenMode` for unknown bits. Without a running loop it sets the mode `Render` starts with.
- `ScreenMode() ScreenMode` reports the mode the loop draws with. Before a run starts it reports the configured request (possibly zero, meaning both), not the resolved buffer.
- `ScrollBy(rows int)` moves the alternate-screen viewport. Positive rows reveal older content, upward. This is the opposite sign to a `ScrollView` offset, which grows toward later content. Inline drawing ignores `ScrollBy`.
- `SelectedText() string` reports the text the current pointer selection covers, or an empty string when nothing is selected.
- `Frames() uint64` reports how many frames the current or last run completed.
- `NotifyResize()` asks the loop to reread the terminal size.
- `SetFrameClock(clock *element.AnimationClock, now func() time.Time)` replaces the animation clock and time source before `Render`. The clock type comes from `pkg/element`.
- `SetFrameCompletion(fn func(uint64))` installs a callback that runs after each completed frame.

## Frame values

These functions read values for the current frame:

- `ranch.Use(store, selector)` reads a selected value and records it for frame skipping.
- `ranch.UseEqual(store, selector, equal)` does the same with an explicit equality function.
- `store.Use()` reads the whole store value and records a dependency on the store version.
- `ranch.TerminalSize()` returns the terminal viewport size.
- `ranch.ElementSize()` returns the box the current element was given. At the root it is the frame box, which is the whole viewport on the alternate screen and the frame's painted content height inline.
- `ranch.ParentSize()` returns the parent element's box. It is zero at the root.
- `ranch.NavPayload()` returns the payload of the route being built. It is nil outside a route.

`TerminalSize`, `ElementSize`, `ParentSize`, and `NavPayload` return zero values outside `Render`. `ranch.Use` still returns the selected value outside `Render` and records nothing.

## Frame skipping

Before building a frame, the runtime compares the dependencies the last rendered frame recorded. Each read made through `ranch.Use`, `ranch.UseEqual`, or `store.Use` records the store version and the value the selector returned.

When a store version is unchanged, the read is unchanged. When the version changed, the selector runs again and the new value is compared with the recorded one. Scalars and the slices `[]string`, `[]byte`, and `[]int` compare by value. Other slices and structs compare with `reflect.DeepEqual`. A value that cannot be copied safely, such as a channel, a function, a value with unexported fields, a cycle, or a value nested past 64 levels, is recorded as volatile and requests a frame on every store change. `UseEqual` replaces the comparison for one read. `store.Use()` depends on the version alone, so any `Set` or `Update` redraws the scopes that read it.

When every dependency still holds, no animation is moving, and the loop has no view change of its own, the frame is skipped. `Render` does not run, the tree is not measured or painted, no bytes are written, and the frame number does not advance.

Some events always draw a frame: the first frame, keys, pointer clicks, releases, wheel events, drags, a terminal resize, alternate-screen scrolling, a selection change, a route change, an active animation, and `Runtime.Wake`. A frame that recorded no dependencies is always drawn, so values a component renders must be read through a hook to benefit from skipping.

## Retained scopes

A scope is a cached subtree the runtime owns. `Mount`, `Widget`, and `For` return one:

```go
func (a *App) Render() ranch.Element {
	return ranch.Column(
		ranch.Mount(a.sidebar),
		ranch.Widget(func() ranch.Element { return statusBar() }),
		ranch.For(a.rows, func(row Row) string { return row.ID }, func(row Row) ranch.Element {
			return rowView(row)
		}),
	)
}
```

- `Mount(c)` retains a scope for a child `Component`. The scope is keyed by the component's pointer and its position in the parent, so the same component mounted twice gets two scopes.
- `Widget(build)` retains a scope for a build function. The scope is keyed by the call position in its parent.
- `For(items, key, render)` retains one scope per item key. Reordering items keeps each scope with its key, and keys that disappear lose their scope.

A scope records its own reads. When a scope is clean, the runtime skips its build callback, reuses its cached measure, and keeps its cached cells. A dirty child rebuilds inside a clean parent without rebuilding the parent. A parent rebuild that removes a child key releases that child's tree, cells, and dependencies.

Give `For` a key function that returns a unique value per item. Two items with the same key get scopes by their position in the slice, so their scopes swap when they reorder.

## Screen modes and resizing

- `InlineRenderer` draws below the prompt in the normal buffer. Rows that scroll above the viewport become terminal scrollback, and the last frame stays on screen after exit unless `ClearOnExit` is set.
- `AltRenderer` draws in the alternate screen buffer. The frame owns the whole viewport and the terminal restores the normal buffer on exit. The engine owns scrolling on this screen.
- The zero `ScreenMode` requests both. A terminal gets the alternate screen, and other outputs get inline drawing.
- `Runtime.SetScreenMode` switches between them at runtime. The old buffer is closed (the inline block is erased with `ClearOnExit` or left above the cursor), the terminal enters or leaves the alternate buffer, and the next frame repaints everything in the new mode. Switching back to inline re-anchors the block at the cursor row like a first launch.
- Inline frames trade `MaxHeight` unset at the root, so `Grow` children and fill-height layouts do not fill the viewport. Size content from `ranch.TerminalSize().Height` when it must fit inline; fill-height behavior belongs to the alternate screen.

A terminal resize runs layout again at the new size. Every scope is marked dirty, so content reflows to the new viewport. An inline width change clears the screen and redraws at the new width. An inline height-only change clears the visible screen and redraws from its top row while leaving scrollback intact, and the resize frame reports the previous content height clamped to the new viewport. The alternate screen clears and redraws on any size change and keeps its scroll offset from the tail.

## Scrolling

On the alternate screen the engine owns scrolling. A frame taller than the viewport keeps its full height in the frame buffers, and scrolling moves a window over those rows.

- The wheel scrolls one row for an isolated notch and up to six rows for a fast spin. A fraction of a row carries into the next event. Set `Options.WheelLines` to a positive number for a fixed row count per event.
- Wheel scrolling is eased by default: a wheel event moves the target offset and frames follow it with a decelerating curve, so the view settles instead of snapping to a stop. The ease runs at `Options.MaxFPS` and stops once it reaches the target. Set `Options.DisableSmoothScroll` to move immediately on every wheel event.
- `PgUp` and `PgDn` move by the viewport height minus two rows. Handlers run before these keys.
- `Runtime.ScrollBy(rows)` moves the viewport from application code.
- Rows that arrive while the user is scrolled back leave the view in place. Scrolling back to the tail reattaches the view to new rows.

The terminal sends wheel events only when mouse reporting is on. Page keys and `Runtime.ScrollBy` work without it. Inline drawing delegates scrolling to the terminal, so `Runtime.ScrollBy` does nothing inline.

A `ScrollView`, `ListView`, or `Table` owns its own offset. The engine routes the wheel to the deepest scrollable element under the pointer, and scrollbar clicks and drags move that element. The same eased wheel scrolling applies to these views, clamped to the content edge. When the element has no `Offset` store, the engine keeps the offset by painted path. See [ScrollView and ListView](components/scroll.md).

## Testing

`pkg/rentest` runs an application against an in-memory terminal and drives it without a TTY:

```go
h := rentest.Render(t, app, rentest.Size{Width: 80, Height: 24})
defer h.Close()

h.Key(ranch.KeyDown)
h.Type("hello")
h.Click(10, 3)
h.Drag(rentest.Point{X: 20, Y: 2}, rentest.Point{X: 30, Y: 2})
h.Resize(100, 30)
h.Tick(50 * time.Millisecond)

if !strings.Contains(h.Text(), "hello") {
	t.Fatal(h.Text())
}
```

- `Render(t, app, size)` starts `app` on a goroutine with the given viewport and waits for the first frame. The runtime blocks until the loop stops, so a test either binds a quit key in the application or calls `Close` when it is done.
- `Key`, `Type`, `Click`, `Drag`, and `Resize` send input and wait until the screen settles.
- `Tick` advances the harness clock by a duration and waits for one frame.
- `Text` returns the screen rows joined by newlines.
- `Close` stops the runtime and waits for it to exit.

For lower-level headless painting, use `ranch.NewPainter(frame, rect)` from the root package, or `element.NewPainterIn(frame, rect, env)` from `pkg/element`. See [Custom elements](custom-elements.md#testing-an-element).

## Best practices

- Read rendered values through `ranch.Use`, `ranch.UseEqual`, or `store.Use`. A value read with `Get` does not record a dependency.
- Put reads where they are used. A child scope that reads one value stays isolated when an unrelated value changes.
- Group related changes in one `Update` closure so the next frame sees them together.
- Keep `Measure` and `Paint` pure and cheap. Do not mutate application state or start I/O there.
- Call `Runtime.Wake` after changing a value the frame does not read through a hook.
