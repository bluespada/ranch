// Command hello-world is the smallest ranch example. It draws one line of text
// inline. Its fixed text is read through UseState so the frame records a
// dependency that never changes; the first frame paints it and later idle ticks
// are skipped.
//
// Press q, Q, or Esc to quit.
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// App holds the displayed text. Render reads it through UseState so the frame
// records a dependency, paints the first frame, and skips later idle ticks while
// the value stays unchanged.
type App struct {
	Text string
}

// Keybinds implements ranch.KeyBinder. CtrlCExit is enabled in main; this app
// also binds q, Q, and Esc so the documented keys quit.
func (App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Keys: []ranch.KeyCode{ranch.KeyQ, 'Q', ranch.KeyEsc}, Handler: ranch.Quit},
	}
}

// Render returns a single line of text.
func (app *App) Render() ranch.Element {
	text := ranch.UseState(&app.Text)
	return ranch.Text{
		Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
		Child: text,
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

	if err := render.Render(&App{Text: "Hello, world"}); err != nil {
		fmt.Fprintln(os.Stderr, "hello-world:", err)
		os.Exit(1)
	}
}
