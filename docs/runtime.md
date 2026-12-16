# Runtime and options

`ranch.New(ranch.Options)` returns a `*ranch.Runtime`. The runtime owns the terminal, the frame buffers, and the loop that draws frames until the application quits. `New` validates the options and returns an error before touching the terminal. `Runtime.Render` starts the loop, and the end of `Render` or `Runtime.Close` restores the terminal.

Frames are drawn by the sheep render engine, the internal cell-differ renderer. It is named for how sheep line up and move as a flock: each cell keeps its place, and only the cells that changed between frames are written to the terminal.

## Options

- `ScreenMode` selects where frames are drawn. The zero value requests both modes. `ranch.InlineRenderer` draws in the normal screen buffer below the prompt. `ranch.AltRenderer` draws in the alternate screen buffer. When both are requested and the output is a terminal, the alternate screen wins because it leaves the scrollback untouched. Other outputs draw inline.
- `MaxFPS` caps scheduled frame draws per second. The default is 30, and values above 240 are clamped to 240. Input and resize events draw immediately instead of waiting for the next tick.
- `CtrlCExit` makes `Ctrl+C` stop the loop. It is off by default, and no key quits unless the option is set or the application binds a quit key with `ranch.Quit`.
- `ClearOnExit` erases the visible inline block and deletes the images the run transmitted when the loop ends, so the shell prompt returns to that row and the terminal reclaims picture memory. Rows that already scrolled into the terminal scrollback stay there. Without it, the inline block stays on screen and transmitted pictures stay in the terminal so placeholder cells in the frame or scrollback keep drawing. The alternate screen is restored by the terminal on its own; `ClearOnExit` still releases transmitted images on that path.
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

A `Component` or function builds a new tree on each frame that is drawn. The tree is measured, painted into the back buffer, and discarded after the frame. `Render` blocks until a quit key ends the loop, then restores the terminal. Any other argument type makes `Render` return an error that wraps `ErrApplicationType`. A frame whose recorded dependencies did not change is skipped before the tree is built; see [Frame skipping](#frame-skipping).

A component can implement these optional interfaces:

- `Mounted` with `OnMount()` starts work before the first frame, such as launching a background goroutine.
- `Unmounted` with `OnUnmount()` stops that work after the loop ends and before the terminal is restored.
- `Stateful` with `ApplyStateUpdates()` runs before each frame. Embedding `ranch.StateSet` and registering states with `Use` is enough for the runtime to bind and apply them itself; this interface remains for state the runtime cannot see.
- `StateUser` with `UsedStates() []WakeBinder` is implemented by `ranch.StateSet`. `Render` binds every registered state and applies its queued mutations before each frame.
- `StateLookup` with `LookupState(key string) (WakeBinder, bool)` is also implemented by `ranch.StateSet`. It resolves a keyed store for `ranch.UseStore`.

See [State and stores](state.md) for the mutation queue, store registration, and wake rules.

## Runtime methods

- `Render(application any) error` runs the frame loop and returns when a quit key stops it or the loop hits an error.
- `Close() error` restores the terminal. It is safe before or after `Render` and safe to call more than once.
- `Flush() error` sends buffered output to the terminal. `Render` flushes after every frame, so this is only needed for output written between frames.
- `BindState(state WakeBinder)` binds a state to the loop wake. Call it before `Render` for state created outside a component. States registered through `StateSet` are bound automatically. A nil state is ignored. Once any state is bound, an idle ticker skips drawing, and a state update asks the loop to check the frame's recorded dependencies. An update that changes a value `Render` read draws the next frame; one that changes nothing the frame read is skipped.
- `Wake()` asks the loop to draw without waiting for the next tick, regardless of the frame's recorded dependencies. Call it directly for an animation, a polled value, or any change the engine cannot see. Bound state updates call the loop's dependency check for you instead of forcing a frame.
- `ScrollBy(rows int)` moves the alternate-screen viewport. Positive rows move toward older content and negative rows move toward the tail. Inline drawing ignores it because the terminal owns the scrollback.
- `SelectedText() string` returns the current pointer selection text, or an empty string when nothing is selected. A selection needs `Options.Mouse` true and starts after the pointer drags off the pressed cell over a node or parent that handles `OnSelect`. A click without a drag creates no selection. Releasing sends the text to `OnSelect`, or bubbles it to a parent, and then clears the selection so the highlight disappears on the next frame.

## Reading frame values

These functions read values for the current frame:

- `ranch.UseState(&field)` returns the field value and records that the frame read it.
- `ranch.UseStore[T](key)` returns the store value registered under `key` in the component's `StateSet`. It returns the zero value when the key is missing or the store has another type. See [State and stores](state.md).
- `ranch.TerminalSize()` returns the terminal viewport size.
- `ranch.ElementSize()` returns the box this element was given. At the root it is the frame box, which is the whole viewport on the alternate screen and the content height inline.
- `ranch.ParentSize()` returns the parent element's box. It is zero at the root.

The three size functions return zero outside `Render`. `UseState` still returns the field value outside `Render` and records nothing without an active frame. Reads from `UseState`, `UseStore`, and `UseMotion` are recorded so the next frame can be skipped when they did not change.

## Frame skipping

Before building a frame, the engine compares the dependencies the last rendered frame recorded:

- every `UseState(&field)` read, against a snapshot of the value it returned;
- every `UseStore` read, against the store version it read;
- every `UseMotion` or `MotionValue.Current` read, against the value it returned.

When every dependency still holds, no motion value is moving, and the engine has no view change of its own to paint, the loop skips the frame. `Render` does not run, the tree is not measured or painted, no terminal bytes are written, and the frame number does not advance. A frame that recorded no dependencies is always rendered, so a component has to read its rendered values through the hooks to benefit from skipping. Values read outside the hooks are invisible to the check; call `Runtime.Wake` when such a value changes.

Some changes always draw a frame regardless of recorded dependencies: the first frame, key presses and releases, pointer clicks, releases, wheel events, pointer drags, a terminal resize, scrolling the alternate screen, a pointer selection change, an active animation, and `Runtime.Wake`. Input draws because a handler can change application fields that no hook read, such as a divider width owned by a struct field. Pointer motion without a pressed button only changes the pointer shape and does not draw. A state update bound through `BindState` or `StateSet` asks the engine to check the recorded dependencies instead, so an update that leaves every read value unchanged is skipped.

## Skip boundaries

- Only values read through `UseState`, `UseStore`, and `UseMotion` are compared. A field read directly is invisible to the check.
- A frame that recorded no dependencies always draws, so there is nothing to compare.
- Input and resize always draw. See the list above.
- A change from a background goroutine that mutates a field directly, or through `Store` internals, does not trigger a check. Call `Runtime.Wake` after it.
- A `UseState` value the engine cannot copy safely is recorded as volatile and draws every frame. That covers channels, functions, values with unexported fields, cycles, and nesting deeper than 64 levels.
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
