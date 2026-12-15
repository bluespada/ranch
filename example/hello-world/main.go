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

// Keybinds implements ranch.KeyBinder. Control-C quits by default; this app
// also binds q, Q, and Esc so the documented keys quit.
func (App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Keys: []ranch.KeyCode{ranch.KeyQ, 'Q', ranch.KeyEsc}, Handler: ranch.Quit},
	}
}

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
		CtrlCExit:  true,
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
