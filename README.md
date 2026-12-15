# ranch

ranch is a cell-buffer terminal UI library for Go. An application returns a tree of boxes and text on every frame. ranch measures the tree, paints it into a cell buffer, and compares that buffer with the previous frame. Only cells whose character or style changed reach the terminal. Under the hood, ranch uses the sheep render engine (cell differ rendering).

A word swap shows the difference. When `"I love Go"` becomes `"I love Rust"`, the inline frame sends `\r\x1b[7CRust\r`. That is a carriage return, a move seven cells right, the new word, and a return to the frame's first column. The cells holding `"I love "` are never written again.

The repository includes one runnable example under `example/`.

## Install

Requires Go 1.27.5 or newer.

```sh
go get github.com/bluespada/ranch
```

## Quick start

This program draws an inline frame below the prompt and increments a counter once per second.

```go
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/bluespada/ranch"
)

type AppState struct {
	ranch.State
	Ticks int
}

type App struct {
	ranch.StateSet
	State AppState
	done  chan struct{}
}

func NewApp() *App {
	app := &App{done: make(chan struct{})}
	app.Use(&app.State)
	return app
}

func (app *App) OnMount() {
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				app.State.Update(func() { app.State.Ticks++ })
			case <-app.done:
				return
			}
		}
	}()
}

func (app *App) OnUnmount() {
	close(app.done)
}

func (app *App) ApplyStateUpdates() {
	app.State.Apply()
}

func (app *App) Render() ranch.Element {
	ticks := ranch.UseState(&app.State.Ticks)
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
		},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorHex("#FF8C00")},
				Child: "ranch",
			},
			ranch.Text{Child: fmt.Sprintf("seconds on screen: %d", ticks)},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "q, Q or Esc quits",
			},
		},
	}
}

func main() {
	render, err := ranch.New(ranch.Options{
		ScreenMode: ranch.InlineRenderer,
		MaxFPS:     30,
		CtrlCExit:  true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer render.Close()

	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

Press `q`, `Q`, or `Esc` to quit. `CtrlCExit` also makes `Ctrl+C` quit. `defer render.Close()` restores the terminal if `Render` returns early. `app.Use(&app.State)` makes the counter update wake the loop instead of waiting for the next frame tick.

`ranch.New` returns a `*ranch.Runtime`. Its `Render` method blocks until a quit key ends the loop. The runtime also provides `Close`, `BindState`, `Wake`, `ScrollBy`, `SelectedText`, and `CopySelection`. `Close` is safe to call before or after `Render` and safe to call more than once.

## Screen modes

`Options.ScreenMode` chooses where frames are drawn.

- `ranch.InlineRenderer` draws in the normal terminal buffer below the prompt. The first frame prints in full at the cursor row. Once the frame fills the viewport, it shows the bottom rows, each new row scrolls the terminal, and the rows that leave the top become terminal scrollback. The engine still keeps the whole logical frame in memory.
- `ranch.AltRenderer` draws in the alternate screen buffer. The frame owns the whole viewport, and the terminal restores the normal buffer on exit.
- The zero value asks for both, as does `ranch.InlineRenderer | ranch.AltRenderer`. On a terminal the alternate screen wins, because it leaves shell history untouched. Other outputs use inline drawing.

An inline frame stays on screen after exit, with the cursor moved below it. Set `Options.ClearOnExit` to erase the visible block so the shell prompt takes its place. Rows that already scrolled into the terminal scrollback stay there.

A terminal resize re-runs layout at the new size. An inline width change clears the screen and the terminal scrollback, which also removes shell history above the frame, then prints the full frame again at the new width. Every row that wrapped at the old width is stale, and terminal reflow makes the old rows unreliable to map. An inline height-only change clears the visible screen and redraws from the top row of the screen while leaving scrollback intact. The alternate screen clears and redraws on any size change.

## How frames reach the terminal

`Runtime.Render` accepts a `Component`, a static `Element`, or a `func() ranch.Element`. A `Component` is any type with a `Render() ranch.Element` method. The method runs for every frame and builds the tree from current state.

The sheep render engine keeps two buffers of the full logical frame, which can be taller than the viewport. The screen shows a window into those buffers.

State reads inside `Render` use `ranch.UseState(&field)`. The hook records which state the frame read. Frame skipping from recorded reads is not enabled yet. Without a bound `State`, `Render` runs on every frame tick. With a bound `State`, ticker ticks skip drawing, and input, resize, and bound state updates trigger frames.

Input events and resizes trigger a redraw without waiting for the next tick. A state bound with `Runtime.BindState` also wakes the loop, so its queued mutation draws as soon as the loop can. Without a binding, the change waits for the next tick.

## State and lifecycle

Embed `ranch.State` in your state struct. `State.Update` takes a function and queues it. The call is safe from any goroutine, so background workers and click handlers can queue changes without locks.

Before each frame the engine calls `ApplyStateUpdates`. Implement it to run the queued mutations on the render goroutine.

```go
type AppState struct {
	ranch.State
	Count int
}

func (app *App) ApplyStateUpdates() {
	app.State.Apply()
}

func (app *App) increment() {
	app.State.Update(func() {
		app.State.Count++
	})
}
```

Mutations run in submission order. Use `ranch.UseState(&app.State.Count)` inside `Render` to read the value.

Register each state with the component so `Render` binds it before the loop starts:

```go
type App struct {
	ranch.StateSet
	State AppState
}

func NewApp() *App {
	app := &App{}
	app.Use(&app.State)
	return app
}
```

A component can call `Use` for every state it reads, so the setup stays with the component that owns the state. `Runtime.BindState` remains available for a state created outside a component.

Using any state turns off ticker drawing for the whole component, so any other source of change, such as a time-based animation or an unbound polled value, must call `Runtime.Wake`. Background state updates coalesce into a frame and respect `MaxFPS`, while input and resize draw immediately. An application that does not use state keeps drawing on every tick.

Shared state uses a keyed `ranch.Store[T]`. Create it with `ranch.NewStore("todos", initial)`, register it with `app.Use(store)`, and read it in `Render` with `ranch.UseStore[TodoState]("todos")`.

See [docs/state.md](docs/state.md) for the shared `Store` design, its error contract, and the rules around selectors and store lifetime.

Implement `OnMount` to start goroutines before the first frame. Implement `OnUnmount` to stop them after the loop ends and before the terminal is restored. The quick-start program shows both.

## Input

### Keys and keybinds

By default, `q`, `Q`, and `Esc` stop the loop. `Ctrl+C` also stops it when `Options.CtrlCExit` is true. Application key handlers run before the engine fallback keys.

Implement `KeyPresser` to observe key presses and repeats.

```go
func (app *App) OnKeyPress(key ranch.Key) {
	if key.Code == ranch.KeySpace {
		app.toggle()
	}
}
```

`OnKeyPress` returns nothing, so it cannot consume a key. The engine still processes quit keys and page keys after it runs.

Implement `KeyBinder` to bind combinations that consume the key. A matched bind runs before `OnKeyPress` and returns handled, so an application bind can also claim `q`, `Q`, `Esc`, `PgUp`, or `PgDn`.

```go
func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Mods: ranch.ModCtrl, Key: ranch.KeyT, Handler: app.toggle},
	}
}
```

Implement `KeyReleaser` for key releases. Those events use the Kitty keyboard protocol, and most terminals never report a release, so do not depend on `OnKeyRelease` for core controls.

### Clicks, mouse, and selection

`Box`, `Text`, and `Input` all have an `OnClick func()` field. Clicks arrive only when `Options.Mouse` is true. A click fires on pointer release when the pointer has not moved to another cell since the press. Hit testing uses painted cells, not layout rects, so the blank tail of a text row and transparent padding are not click targets. A click bubbles to a parent when the deepest painted node has no handler, and a child handler stops the bubble.

Mouse support is off by default. With `Options.Mouse` false, ranch writes no mouse reporting sequences and terminal text selection keeps working.

With `Options.Mouse` true, the terminal reports pointer events to the application, which also takes the mouse from terminal-native selection. Dragging selects text inside the frame and highlights it with reverse video.

`Box` and `Text` both have an `OnSelect func(text string)` field. When a drag ends, the element under the press receives the full selected text. If that element has no handler, the selection bubbles to a parent. ranch never copies a selection by itself. An application that wants copy-on-select calls `Runtime.CopySelection` from its handler. `Runtime.SelectedText` returns the selected text for any other use.

`Runtime.CopySelection` writes the selection through OSC 52 and, when one is installed, pipes it to a platform clipboard program (`pbcopy`, `clip`, `wl-copy`, `xclip`, or `xsel`) on a background goroutine.

### Text inputs

`ranch.Input` is a controlled one-line field. Its `OnClick` handler also needs `Options.Mouse` true, while `Tab` and application keybinds can set `Focused` without the mouse.

```go
ranch.Input{
	Style: ranch.InputStyle{
		Color:       ranch.ColorWhite,
		Background:  ranch.ColorHex("#1E232C"),
		Placeholder: ranch.ColorBrightBlack,
		Cursor:      ranch.ColorBrightCyan,
	},
	Value:       app.State.Draft,
	Placeholder: "new task",
	Focused:     app.State.Editing,
	OnChange: func(value string) {
		app.State.Update(func() { app.State.Draft = value })
	},
	OnClick: func() {
		app.State.Update(func() { app.State.Editing = true })
	},
}
```

`Value` stays owned by the application. A key edit calls `OnChange` with the whole new value. The application owns `Focused`, so it decides when the field receives keys. The first focused input in the tree reads printable keys and `Backspace` before application keybinds and quit keys. Control combinations, `Enter`, and `Tab` still reach the application or the engine.

`NumberInput` accepts only ASCII digits. `ObscureText` masks every value rune with `ObscureLabel`, which defaults to `"*"`.

The current editor appends and backspaces at the end of the value. Arrow-key cursor movement is not implemented yet.

## Layout and styling

Build a tree from `ranch.Box`, `ranch.Text`, and `ranch.Input`.

```go
ranch.Box{
	Style: ranch.BoxStyle{
		Flex:    ranch.StyleFlexRow,
		Gap:     2,
		Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
		Border:  ranch.BorderOutline{},
		Color:   ranch.ColorBrightBlack,
	},
	Children: []ranch.Element{
		ranch.Text{
			Style: ranch.TextStyle{Bold: true, Color: ranch.ColorHex("#FF8C00")},
			Child: "ranch",
		},
		ranch.Text{
			Style: ranch.TextStyle{Dim: true},
			Child: "cell diff renderer",
		},
	},
}
```

`BoxStyle` stacks children from top to bottom by default. Set `Flex` to `ranch.StyleFlexRow` to place them left to right, and use `Gap` for empty cells between children. `BorderOutline{}` draws all four sides. Set its `Top`, `Bottom`, `Left`, or `Right` fields to draw selected sides. Leave `Border` nil or set `ranch.BorderNone{}` for no border. `Color` styles the border and `Background` fills the box, padding included.

`TextStyle` supports `Color`, `Background`, `Bold`, `Dim`, `Italic`, `Underline`, `Reverse`, and `Strike`. `Text` wraps words to the width it receives, drops trailing spaces at line breaks, and starts a new line for each newline in `Child`.

Colors include `ranch.ColorDefault`, the 16 ANSI constants such as `ranch.ColorBrightCyan`, `ranch.Palette(0..255)`, `ranch.RGB(r, g, b)`, `ranch.Hex(0xRRGGBB)`, and `ranch.ColorHex("#RRGGBB")`.

Inside `Render`, `ranch.TerminalSize()` returns the terminal width and height. Use it to change the tree for the current window, as the example does when it shortens the hint on a narrow window. `ranch.ElementSize()` reports the root frame box during `Render`.

Custom elements implement `ranch.Element`. Provide `Measure(ranch.Constraints) ranch.Size` to report the space the node wants without drawing, and `Paint(*ranch.Painter)` to write cells through the painter. The package documentation for [pkg/element](pkg/element) covers the interfaces.

## Scrolling

On the alternate screen the engine owns scrolling. A frame taller than the viewport keeps its full height in the frame buffers, and scrolling moves the visible window over those rows.

- The wheel scrolls one row for an isolated notch, up to six rows for a fast spin, and carries fractional distance into the next event. Set `Options.WheelLines` to a positive number for a fixed row count per event. Terminals that accelerate wheel input themselves always move one row.
- `PgUp` and `PgDn` move by the viewport height minus two rows, so two rows of context stay visible.
- `Runtime.ScrollBy(rows)` moves the viewport from application code. Positive rows move toward older content.
- Rows that arrive while the user is scrolled back increase the offset, so the view does not jump. Scrolling back to the tail reattaches the view to new rows.

Terminals only send wheel events when mouse reporting is enabled, so an alternate-screen app needs `Options.Mouse` true for the wheel. The page keys and `Runtime.ScrollBy` work without it.

Inline drawing delegates scrolling to the terminal. `Runtime.ScrollBy` does nothing inline because the terminal already holds the rows above the frame in its scrollback.

## Options

`ranch.New` accepts `ranch.Options`.

- `ScreenMode` chooses inline, alternate, or both. Combine modes with `|`. Zero or `InlineRenderer | AltRenderer` asks for both and resolves to alternate when output is a terminal.
- `MaxFPS` caps scheduled frame draws per second. Input and resize draw immediately. Zero or negative values use 30, and values above 240 are clamped to 240.
- `CtrlCExit` makes `Ctrl+C` a quit key. It is off by default.
- `ClearOnExit` erases the visible inline block on exit so the shell prompt takes its place. It is off by default.
- `Mouse` enables pointer reporting and app-owned selection. It is off by default.
- `WheelLines` sets a fixed wheel step when positive. Zero uses the accelerator.
- `In` and `Out` are an `io.Reader` and `io.Writer` that replace `os.Stdin` and `os.Stdout`, which helps tests drive a runtime with pipes or a pty.

## Example

Run the demo from the repository root.

```sh
go run ./example/todos
```

It draws a task list with a controlled input and a session clock. `i` focuses the input, `tab` or `esc` leaves insert mode, typing updates the draft, and `enter` adds a task. Outside the input, `j`/`k` or the arrow keys move the cursor, `space` toggles a task, `d` or `delete` removes the selected task, and `q` quits. `--mouse` enables clicking a row and dragging to copy through `OnSelect`. `--alt` draws on the alternate screen instead of inline.

The source is [example/todos/main.go](example/todos/main.go).

## Development

Run these checks before sending a change.

```sh
go test -race ./...
go vet ./...
gofmt -l .
```

The example has `--alt` and `--mouse` flags for comparing screen modes and input paths.

## License

MIT. See [LICENSE](LICENSE).
