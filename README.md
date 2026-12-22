# ranch

ranch is a Go library for building terminal user interfaces. An application returns a tree of elements. ranch measures the tree, paints it into a cell buffer, and sends only the cells that changed to the terminal.

> [!WARNING]
> ranch is in early development and the API changes often. Breaking changes may land without notice, so pin a version and review releases before upgrading.

## Install

Requires Go 1.27 or newer.

```sh
go get github.com/bluespada/ranch
```

## Quickstart

```go
package main

import (
	"fmt"
	"log"

	"github.com/bluespada/ranch"
)

type State struct {
	Count int
}

func (s *State) Inc() { s.Count++ }

type App struct {
	store *ranch.Store[State]
}

func (a *App) Render() ranch.Element {
	count := ranch.Use(a.store, func(s *State) int { return s.Count })
	return ranch.Column(
		ranch.Label(fmt.Sprintf("count: %d", count), ranch.TextStyle{}),
		ranch.Button("add", func() { a.store.Update((*State).Inc) }),
	)
}

func main() {
	app := &App{store: ranch.NewStore(State{})}
	run, err := ranch.New(ranch.Options{})
	if err != nil {
		log.Fatal(err)
	}
	defer run.Close()
	log.Fatal(run.Render(app))
}
```

A zero `ranch.Options` gives a working application. It draws at 60 FPS, stops on `Ctrl+C`, enables mouse and hover input, and draws on the alternate screen when the output is a terminal.

`Runtime.Render` blocks until the loop stops. `Close` restores the terminal. Code can stop the loop with `ranch.Quit` or `run.Quit()`.

State lives in a `ranch.Store[T]`. `Get`, `Set`, `Update`, and `Subscribe` work from any goroutine and wake the loop. `ranch.Use` reads a selected value inside `Render` and records what the frame depends on. A component can keep its own store, share an app-wide store, or read a package-level store. See [State and stores](docs/state.md).

`ranch.Mount`, `ranch.Widget`, and `ranch.For` give a child tree a retained scope, so it rebuilds only when its own reads change. See [Runtime and options](docs/runtime.md#retained-scopes).

## Documentation

- [Documentation index](docs/README.md)
- [Runtime and options](docs/runtime.md) covers the frame loop, options, lifecycle, panics, frame skipping, scopes, scrolling, and testing.
- [Error handling](docs/error-handling.md) covers render errors, panics, worker goroutines, and error state on screen.
- [State and stores](docs/state.md) covers stores, selectors, subscriptions, and frame skipping.
- [Input](docs/input.md) covers key routing, pointer events, selection, and resizing.
- [Routing](docs/routing.md) covers pages, modals, payloads, and results.
- [Motion](docs/motion.md) covers the `Animate` element and frame timing.
- [Custom elements](docs/custom-elements.md) covers `Element`, `Painter`, virtualization, spans, and hit testing.
- [Components](docs/components/README.md) covers Box, Text, Spans, Input, Image, Table, ScrollView, ListView, Split, Link, and shared styles.

## Testing

`pkg/rentest` runs an application against an in-memory terminal:

```go
h := rentest.Render(t, app, rentest.Size{Width: 80, Height: 24})
defer h.Close()
h.Click(4, 2)
if !strings.Contains(h.Text(), "count: 1") {
	t.Fatal("count did not change")
}
```

See [Testing](docs/testing.md) for the handle API, waiting helpers, and golden files.

See the examples for patterns: `example/overlay-badge` (Stack and Positioned), `example/todo-kanban` (Draggable and DropZone), `example/focus-form` (Focus and Input), `example/virtual-diff` (custom Virtual), `example/wrap-tags` (Wrap and PointerRegion), `example/responsive-dashboard` (LayoutBuilder), `example/builder-log` (flat Builder and a virtualized billion-line log viewer), and `example/rentest-demo` (rentest tests and golden files).

## Development

Dependencies stay within the Go standard library and Go-team modules (`golang.org/x/*`): `golang.org/x/term` for terminal control and `golang.org/x/sys` for platform calls. No third-party modules are used.

Run these checks before sending a change.

```sh
go test -race ./...
go vet ./...
gofmt -l .
```

The whole-application benchmark harness lives in `bench/`. It drives real ranch apps through a PTY and decodes the output with a reference terminal screen. Benchmark tools require a supported operating system and currently run on Linux only (PTY, `/proc`, and `mmap` probes):

```sh
go run ./bench
go run -race ./bench
```

See [bench/README.md](bench/README.md) for the methodology, scenarios, metrics, and platform limits.

## License

MIT. See [LICENSE](LICENSE).
