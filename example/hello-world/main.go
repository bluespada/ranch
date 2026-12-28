// Command hello-world is the smallest ranch example. It draws one line of text
// inline. Its fixed text is read through ranch.Use so the frame records a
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

// App holds the displayed text in a store. Render reads it through ranch.Use so
// the frame records a dependency, paints the first frame, and skips later idle
// ticks while the value stays unchanged.
type App struct {
	Store *ranch.Store[string]
}

// OnKey implements ranch.KeyHandler. Ctrl+C exits by default; this app also
// binds q, Q, and Esc so the documented keys quit.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
		return true
	}
	return false
}

// Render returns a single line of text.
func (app *App) Render() ranch.Element {
	text := ranch.Use(app.Store, func(value *string) string { return *value })
	return ranch.Text{
		Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
		Child: text,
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
	defer func() { _ = render.Close() }()

	app := &App{Store: ranch.NewStore("Hello, world")}
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "hello-world:", err)
		os.Exit(1)
	}
}
