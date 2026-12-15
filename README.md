# ranch

ranch is a cell-buffer terminal UI library for Go. An application returns a tree of boxes and text on every frame. ranch measures the tree, paints it into a cell buffer, and compares that buffer with the previous frame. Only cells whose character or style changed reach the terminal. When none of the values the last frame read through its hooks changed, ranch skips building the frame at all. The internal renderer is the sheep render engine, which does cell differ rendering.

A word swap shows the work. When `"I love Go"` changes to `"I love Rust"`, the inline frame sends `\r\x1b[7CRust\r`. That is a carriage return, a move seven cells right, the new word, and a return to the frame's first column. The cells holding `"I love "` stay on screen untouched.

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
				Child: "q, Q or Esc quits",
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
- [Components](docs/components/README.md) covers Box, Text, Input, Table, and the styles and colors they share.
- [State and stores](docs/state.md) covers component state, keyed stores, mutation queues, and wake scheduling.
- [Input](docs/input.md) covers keys, keybinds, pointer events, selection, and resizing.
- [Custom elements](docs/custom-elements.md) covers Element, Painter, geometry, and hit testing.

## Examples

Two runnable examples live under `example/`.

- `go run ./example/todos` starts a task list with a text input and a clock. The list sits in a height-bounded `ScrollView` that works inline and on the alternate screen, with the offset animated through `UseMotion`.
- `go run ./example/docker` starts a Docker container dashboard backed by a shared store. Its container table scrolls inside a `ScrollView` and keeps the details panel fixed.

## Development

Run these checks before sending a change.

```sh
go test -race ./...
go vet ./...
gofmt -l .
```

## License

MIT. See [LICENSE](LICENSE).
