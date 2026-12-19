# ranch

ranch is a Go library for building terminal UIs. An application returns a tree of elements that ranch measures, paints into a cell buffer, and diffs to the terminal, so only changed cells are written.

> [!WARNING]
> ranch is in early development and the API is changing rapidly. Breaking changes may land without notice, so pin a version and review releases before upgrading.

## Install

Requires Go 1.27 or newer.

```sh
go get github.com/bluespada/ranch
```

## Quickstart

Five concepts cover most applications:

- Put rendered data in a struct and hold it in a `ranch.Store[T]`.
- Mutate it with `store.Update`, using a method on the state struct as the action.
- Implement `Component` with `Render() ranch.Element`.
- Read the store in `Render` with `ranch.Use` so the frame records its dependency.
- Return elements such as `ranch.Column`, `ranch.Label`, and `ranch.Button` with callbacks.

```go
package main

import (
	"fmt"
	"log"

	"github.com/bluespada/ranch"
)

type State struct{ Count int }

func (s *State) Inc() { s.Count++ }

type App struct{ Store *ranch.Store[State] }

func (a *App) Render() ranch.Element {
	count := ranch.Use(a.Store, func(s *State) int { return s.Count })
	return ranch.Column(
		ranch.Label(fmt.Sprintf("count: %d", count), ranch.TextStyle{}),
		ranch.Button("add", func() { a.Store.Update((*State).Inc) }),
	)
}

func main() {
	app := &App{Store: ranch.NewStore(State{})}
	run, err := ranch.New(ranch.Options{})
	if err != nil {
		log.Fatal(err)
	}
	defer run.Close()
	log.Fatal(run.Render(app))
}
```

The zero `ranch.Options` gives a working TUI: 60 FPS, `Ctrl+C` exits, mouse and hover are on, and both screen modes are requested. On a terminal that means the alternate screen; other outputs draw inline. `Runtime.Render` blocks until the loop stops, and `Close` restores the terminal. Code can stop the loop with `ranch.Quit` or `run.Quit()`.

`ranch.Use` reads a selected value and records what the frame depends on. `Store.Use` reads the whole value, and `ranch.UseEqual` takes an explicit comparison. Updates from callbacks and worker goroutines wake the loop automatically. Several updates before one frame are observed together. See [State and stores](docs/state.md).

Components can keep local stores, share one app-wide store, or use a package-level store. `ranch.Mount`, `ranch.Widget`, and `ranch.For` give children retained scopes when hooks or cached work need them. See [Runtime and options](docs/runtime.md).

## Documentation

- [Documentation index](docs/README.md)
- [Runtime and options](docs/runtime.md) covers the frame loop, options, lifecycle, hooks, panics, scrolling, and testing.
- [Components](docs/components/README.md) covers Box, Text, Input, Image, Table, ScrollView, ListView, Split, and shared styles.
- [State and stores](docs/state.md) covers store reads, actions, subscriptions, and frame skipping.
- [Input](docs/input.md) covers key routing, pointer events, selection, and resizing.
- [Routing](docs/routing.md) covers pages, modals, payloads, and results.
- [Motion](docs/motion.md) covers the internal motion engine and the `Animate` element.
- [Custom elements](docs/custom-elements.md) covers Element, Painter, the virtual scroll protocol, and text helpers.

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

See [Testing](docs/runtime.md#testing) for the full handle API.

## Development

Dependencies stay within the Go standard library and Go-team modules (`golang.org/x/*`): `golang.org/x/term` for terminal control and `golang.org/x/sys` for platform calls. No third-party modules are used.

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
