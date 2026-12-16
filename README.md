# ranch

ranch is a Go library for building terminal UIs. An application returns a tree of elements that ranch lays out, paints into a cell buffer, and diffs to the terminal, so only changed cells are written.

> [!WARNING]
> ranch is in early development and the API is changing rapidly. Breaking changes may land without notice, so pin a version and review releases before upgrading.

## Install

Requires Go 1.27.5 or newer.

```sh
go get github.com/bluespada/ranch
```

## Hello world

This program draws a bordered box inline. Press `q`, `Q`, or `Esc` to quit.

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

`ranch.New` returns a `*ranch.Runtime`. `Runtime.Render` accepts a `Component`, a static `Element`, or a `func() ranch.Element`. It blocks until a quit key ends the loop, and `Close` restores the terminal.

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

Run these checks before sending a change.

```sh
go test -race ./...
go vet ./...
gofmt -l .
```

## License

MIT. See [LICENSE](LICENSE).
