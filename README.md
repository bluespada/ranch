# ranch

ranch is a Go library for building terminal UIs. An application returns a tree of elements that ranch lays out, paints into a cell buffer, and diffs to the terminal, so only changed cells are written.

> [!WARNING]
> ranch is in early development and the API is changing rapidly. Breaking changes may land without notice, so pin a version and review releases before upgrading.

## Install

Requires Go 1.27 or newer.

```sh
go get github.com/bluespada/ranch
```

## Hello world

This program draws a bordered box inline. Press `Ctrl+C` to quit.

```go
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

type App struct{}

func (App) Render() ranch.Element {
	return ranch.Box{
		Style: ranch.BoxStyle{
			Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
		},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorHex("#FF8C00")},
				Child: "Hello, ranch",
			},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "ctrl+c quits",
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

	if err := render.Render(App{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

`ranch.New` returns a `*ranch.Runtime`. `Runtime.Render` accepts a `Component`, a static `Element`, or a `func() ranch.Element`. It blocks until the loop stops, and `Close` restores the terminal. No key stops the loop by default. Set `Options.CtrlCExit` to make `Ctrl+C` quit, or bind a quit key with `Keybinds` and `ranch.Quit`. Code can also call `ranch.Quit` or `Runtime.Quit` to stop the running loop.

## State and stores

Each component can own state by embedding `ranch.State`. Shared state lives in a keyed `ranch.Store[T]` that you create before `Render` and pass to the components that need it. Both use the same mutation queue, so handlers and background goroutines call `Update` without locks.

```go
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

type AppState struct {
	ranch.State
	Count int
}

type TodoState struct {
	Items []string
}

type App struct {
	ranch.StateSet
	State AppState
	Todos *ranch.Store[TodoState]
}

func NewApp(todos *ranch.Store[TodoState]) *App {
	app := &App{Todos: todos}
	app.Use(&app.State)
	app.Use(todos)
	return app
}

func (app *App) increment() {
	app.State.Update(func() {
		app.State.Count++
	})
}

func (app *App) addTodo(label string) {
	app.Todos.Update(func(todos *TodoState) {
		todos.Items = append(todos.Items, label)
	})
}

func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Key: ranch.KeyUp, Handler: app.increment},
		{Key: 'a', Handler: func() { app.addTodo("new task") }},
		{Keys: []ranch.KeyCode{ranch.KeyQ, 'Q', ranch.KeyEsc}, Handler: ranch.Quit},
	}
}

func (app *App) Render() ranch.Element {
	count := ranch.UseState(&app.State.Count)
	todos := ranch.UseStore[TodoState]("todos")
	return ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol, Gap: 1},
		Children: []ranch.Element{
			ranch.Text{Child: fmt.Sprintf("count: %d", count)},
			ranch.Text{Child: fmt.Sprintf("tasks: %d", len(todos.Items))},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "up increments, a adds a task, q quits",
			},
		},
	}
}

func main() {
	todos, err := ranch.NewStore("todos", TodoState{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode: ranch.InlineRenderer,
		MaxFPS:     30,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer render.Close()

	if err := render.Render(NewApp(todos)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

`StateSet.Use` registers both the component state and the store. `Runtime.Render` binds every registered state and applies its queued mutations before each frame. Inside `Render`, `UseState` and `UseStore` read values and record what the frame depends on. The engine redraws when a read value changes or the store version increments, and skips the frame when everything still matches.

Pass the same store pointer to every component that needs the data. A store key resolves only within the component that registered it with `StateSet.Use`. See [State and stores](docs/state.md) for mutation order, version tracking, frame skipping, and errors.

## Documentation

- [Documentation index](docs/README.md)
- [Runtime and options](docs/runtime.md) covers screen modes, the frame loop, lifecycle, scrolling, and runtime methods.
- [Components](docs/components/README.md) covers Box, Text, Input, Image, Table, ScrollView, and the styles and colors they share.
- [State and stores](docs/state.md) covers component state, keyed stores, mutation queues, and wake scheduling.
- [Routing](docs/routing.md) covers page and modal stacks, route results, payloads, and the `Page` builder.
- [Input](docs/input.md) covers key routing, keybinds, focus hooks, pointer events, selection, and resizing.
- [Custom elements](docs/custom-elements.md) covers Element, Painter, geometry, and hit testing.

## Examples

Runnable examples live under `example/`. Open a folder to read its source and run it with `go run ./example/<name>`.

## Development

Dependencies stay within the Go standard library and Go-team modules
(`golang.org/x/*`): `golang.org/x/term` for terminal control and
`golang.org/x/sys` for platform calls. No third-party modules are used.

Run these checks before sending a change.

```sh
go test -race ./...
go vet ./...
gofmt -l .
```

The whole-application benchmark harness lives in `bench/`. It drives real ranch apps through a PTY and decodes the output with a reference terminal screen. Benchmark tools require a supported operating system and currently run on Linux/Unix systems only (PTY, `/proc`, and `mmap` probes), so run it on Linux:

```sh
go run ./bench
go run -race ./bench
```

See [bench/README.md](bench/README.md) for the methodology, scenarios, metrics, and platform limits.

## License

MIT. See [LICENSE](LICENSE).
