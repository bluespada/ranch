// Command hello-world is the smallest ranch example. It draws one line of text
// inline and has no state, so the first frame is painted and later ticks are
// skipped.
//
// Press q, Q, or Esc to quit.
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// App is a stateless component. Render is called for the first frame, then
// skipped while its recorded dependencies stay unchanged.
type App struct{}

// Render returns a single line of text.
func (App) Render() ranch.Element {
	return ranch.Text{
		Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
		Child: "Hello, world",
	}
}

func main() {
	render, err := ranch.New(ranch.Options{
		ScreenMode: ranch.InlineRenderer,
		MaxFPS:     30,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "hello-world:", err)
		os.Exit(1)
	}
	defer render.Close()

	if err := render.Render(App{}); err != nil {
		fmt.Fprintln(os.Stderr, "hello-world:", err)
		os.Exit(1)
	}
}
