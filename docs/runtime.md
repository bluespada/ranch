# Runtime and options

`ranch.New(ranch.Options)` returns a `*ranch.Runtime`. The runtime owns the terminal, the frame buffers, and the loop that draws frames until the application quits. `New` validates the options before touching the terminal. `Runtime.Render` starts the loop, and the end of `Render` or `Runtime.Close` restores the terminal.

Frames are drawn by the sheep render engine, the internal cell-differ renderer. Each cell keeps its place between frames, and the writer sends only cells whose final value changed.

## Frame pipeline

1. Wait for work. The loop blocks on input, terminal resize, and wake signals. `MaxFPS` caps scheduled draws; input and resize draw immediately.
2. Prepare. Motion values step by the frame delta, navigation runs its lifecycle, and the retained scope graph compares recorded store dependencies. When no dependency changed, no motion value is moving, and no route changed, the frame is skipped.
3. Measure. The built tree is measured at the viewport width. Height is unbounded so the logical frame can hold rows above and below the viewport for scrolling.
4. Paint. The back buffer starts from the previous frame. Retained scope cells are copied back for damaged regions. The tree paints cells and records node geometry and ink for hit testing.
5. Diff. Cells the current frame did not paint are cleared, and every touched cell is compared with the previous front buffer. A cell written back to its old value emits nothing.
6. Write. Incremental frames emit only damaged row spans and erase stale tails. Full repaints, resizes, and inline output write whole rows. Image transmissions are written before placeholder cells that reference them.
7. Swap. The painted back buffer becomes the front buffer for the next frame.

## Options

The zero `ranch.Options` is a working TUI: 60 FPS, `Ctrl+C` exits, mouse and hover are enabled, and both screen modes are requested.

- `ScreenMode` selects where frames are drawn. The zero value asks for both `ranch.InlineRenderer` and `ranch.AltRenderer`. On a terminal the alternate screen wins because it leaves the scrollback untouched; other outputs draw inline. `ScreenMode` is an alias for `screen.Mode`, and `screen.Default` names both modes. An unknown bit makes `ranch.New` return `ranch.ErrScreenMode`.
- `MaxFPS` caps scheduled frame draws per second. Zero and negative values mean 60; values above 240 are clamped to 240. Input and resize draw immediately.
- `DisableCtrlCExit` keeps `Ctrl+C` from stopping the loop. Bind another key and call `ranch.Quit` to handle quitting in the application.
- `DisableMouse` stops the terminal from reporting pointer events, so `OnClick`, `OnSelect`, `OnResize`, and the wheel do not run. Terminal native selection keeps working.
- `DisableHover` stops pointer motion without a button, so the pointer shape no longer changes over resizable edges. Hover requires mouse reporting.
- `ClearOnExit` erases the last inline frame and deletes transmitted images when the loop ends. The alternate screen is restored by the terminal either way, but transmitted images are deleted only with this option.
- `Debug` prints an inline panic report after the terminal has been restored. See [Panics](#panics).
- `WheelLines` sets a fixed row count per wheel event. Zero uses an accelerator: one row for an isolated notch and up to six for a fast spin. A terminal that accelerates wheel input itself moves one row.
- `In` and `Out` replace `os.Stdin` and `os.Stdout` with an `io.Reader` and an `io.Writer`.
- `ImageProtocol` overrides how `Image` elements draw. The zero value detects Kitty placeholder support and falls back to half-block cells. See [Protocol images](components/image.md#protocol-images).

## Render and lifecycle

`Runtime.Render(application any) error` accepts three forms:

- a `Component` with `Render() ranch.Element`;
- a static `Element`;
- a `func() ranch.Element`.

A component or function builds a new tree on each frame that is drawn. Any other type makes `Render` return an error wrapping `ranch.ErrApplicationType`. `Render` blocks until the loop stops and restores the terminal before returning.

A component can implement these optional interfaces:

- `Mounted` with `OnMount()` runs once before its first frame.
- `Unmounted` with `OnUnmount()` runs once when the loop or route ends.

Route components get the same lifecycle from the navigator. See [Routing](routing.md).

## Frame hooks

These functions read values for the frame being rendered and return zero outside `Render`:

- `ranch.TerminalSize()` reports the viewport size.
- `ranch.ElementSize()` reports the box the current element was given. At the root it is the whole viewport on the alternate screen and the content height inline.
- `ranch.ParentSize()` reports the parent element's box. It is zero at the root.
- `ranch.NavPayload()` reports the payload of the route currently being built; see [Routing](routing.md#payload).
- `ranch.Use(store, select)`, `store.Use()`, and `ranch.UseEqual(store, select, equal)` read a store and record a frame dependency; see [State and stores](state.md#reading-a-store). `ranch.NavPayload()` is described in [Routing](routing.md#payload).

Store hooks install the frame loop's wake automatically, so mutations from callbacks and worker goroutines wake the loop without manual binding.

## Retained scopes

`Render` returns a tree that is rebuilt on drawn frames. Most applications need no explicit retention. When a subtree needs its own hook dependencies or cached work, use:

- `ranch.Mount(component)` retains one child scope keyed by the component pointer and its position under the parent scope.
- `ranch.Widget(func() ranch.Element)` retains one scope keyed by its call order.
- `ranch.For(items, key, render)` retains one child scope per item key, so reorders keep scopes with their keys and removed keys release theirs.

The runtime owns these scopes. Each retained scope records its own store dependencies, measure, painted cells, and effects. A clean scope skips its build callback and reuses cached geometry; a child can rebuild inside a clean parent. Keyed scopes removed by a parent release their dependencies, tree, and cells.

Read the store inside the scope whose rebuild it should drive. A root component that reads every value rebuilds the root on every change; a retained child that reads one value leaves its siblings clean.

## Frame skipping

Before drawing a frame, the runtime compares the dependencies the last rendered frame recorded:

- every `store.Use()` read, against the value it returned;
- every `ranch.Use` and `ranch.UseEqual` selection, against the selected value;
- motion values registered by `Animate`, while they are active.

When everything matches, no motion is moving, and no route changed, `Render` is not called, no terminal bytes are written, and the frame number does not advance. A frame that recorded no dependency always draws, so read rendered values through the store hooks to benefit from skipping. Directly read fields are invisible to the check; call `Runtime.Wake` after changing one.

Some changes always draw: the first frame, key presses and repeats, pointer clicks, releases, and wheel events, drags, terminal resize, alternate-screen scrolling, pointer selection changes, active animations, and `Runtime.Wake`. Pointer motion without a button only changes the pointer shape. `Store.Set` and `Store.Update` ask the loop to check dependencies; several updates before a frame are observed together, and an update that leaves read values unchanged is skipped.

Volatile selections that cannot be snapshotted are recorded as changed, so they draw whenever the frame is scheduled. `Store.Version` counts mutations and is also available for explicit checks.

## Runtime methods

- `Render(application any) error` runs the frame loop.
- `Close() error` restores the terminal. It is safe before or after `Render` and safe to call more than once.
- `Flush() error` sends buffered output. `Render` flushes after every frame.
- `Wake()` asks the loop to draw a frame regardless of recorded dependencies. Use it for polled values and changes the hooks cannot see.
- `Quit()` and `ranch.Quit()` stop the loop after the current frame. The package function acts on the running runtime.
- `Frames() uint64` reports how many frames the current or last run completed.
- `NotifyResize()` asks the loop to reread the terminal size.
- `ScrollBy(rows int)` moves the alternate-screen viewport. Positive rows move toward older content. Inline drawing ignores it.
- `SelectedText() string` returns the current pointer selection, or an empty string when nothing is selected.
- `SetFrameClock(clock, now)` and `SetFrameCompletion(fn)` are harness hooks used by `pkg/rentest`; see [Testing](#testing).

## Panics

`Render` recovers a panic raised on the render goroutine by application code, including `Component.Render`, a route build, a retained scope build, a store mutation callback, `Measure`, `Paint`, a key or pointer handler, `OnMount`, and `OnUnmount`. It restores the terminal and returns a `*ranch.PanicError` whose `Value` is the panic argument and whose `Stack` is the stack captured at recovery. The error matches `ranch.ErrPanic` with `errors.Is` and unwraps to the panic value when that value is an error. Recovering ends the loop. A panic on a goroutine the application started is not recovered.

With `Options.Debug` set, `Render` restores the terminal and then writes a report to `Out`: the panic message, the source line that raised it, source context when the file is readable, and the call stack. The report is ordinary command output in the scrollback, with no overlay popup and no key press to dismiss it. It is skipped when `Out` is not a terminal, so tests and piped runs receive only the `*ranch.PanicError`. Normal frames are unaffected.

`pkg/pretty-errors` builds the report. `prettyerrors.FromPanic(value, stack)` turns a panic value and a stack such as `PanicError.Stack` into a report, and `prettyerrors.Write(w, report)` prints it. `Options.Debug` is an application switch: set it directly or derive it from a build tag or a linker flag.

## Screen modes and resizing

- `InlineRenderer` draws below the prompt. Rows that grow past the viewport scroll into terminal scrollback. The last frame stays on screen unless `ClearOnExit` is set.
- `AltRenderer` draws in the alternate screen. The whole viewport belongs to the frame, and the terminal restores the normal buffer on exit.
- Zero or both modes request both. A terminal gets the alternate screen; other outputs get inline drawing.

A resize runs layout again at the new size. An inline width change clears the screen and scrollback and prints the full frame again, because rows wrapped at the previous width cannot be reused reliably. An inline height-only change clears the visible screen and redraws from its top row. The alternate screen clears and redraws on any size change.

## Scrolling

On the alternate screen the engine owns viewport scrolling. A frame taller than the viewport keeps its full height in the buffers, and scrolling moves a window over those rows. `PgUp` and `PgDn` move by the viewport height minus two rows, so two rows of context stay visible. The engine handles them after component key handlers. Rows that arrive while the user is scrolled back increase the offset, so the view does not jump. Inline drawing leaves scrolling to the terminal.

The wheel also needs mouse reporting, which is on by default. Component scroll views handle the wheel under the pointer before the alternate-screen fallback; see [ScrollView](components/scroll.md).

## Testing

`pkg/rentest` runs an application against an in-memory terminal. `rentest.Render(t, app, rentest.Size{Width: w, Height: h})` starts the loop on a goroutine with a controlled animation clock and waits for the first frame. It returns a `*rentest.Handle` with:

- `Key(key ranch.KeyCode)` sends one key press.
- `Type(text string)` sends one press per rune.
- `Click(x, y int)` sends a press and release at a cell.
- `Drag(from, to rentest.Point)` sends a press, a motion event, and a release.
- `Resize(width, height int)` changes the viewport and settles a frame.
- `Tick(d time.Duration)` advances the harness clock and waits for pending frames.
- `Text()` returns the screen as rows joined by newlines.
- `Close()` stops the runtime and waits for its goroutine.

```go
h := rentest.Render(t, app, rentest.Size{Width: 80, Height: 24})
defer h.Close()
h.Key(ranch.KeyDown)
h.Tick(200 * time.Millisecond)
if !strings.Contains(h.Text(), "selected") {
	t.Fatal("selection missing")
}
```

The application must bind a quit key or use `Close`; `Ctrl+C` also stops the loop with the default options.
