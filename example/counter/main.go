// Command counter is a small ranch example with state. Arrow up increases the
// count and arrow down decreases it, stopping at zero.
//
// Press q, Q, or Esc to quit.
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// AppState is the component state. Embedding ranch.State turns it into an
// actor: mutations are queued and applied on the render goroutine before each
// frame.
type AppState struct {
	ranch.State
	Count int
}

// App is the application component.
type App struct {
	ranch.StateSet
	State AppState
}

// NewApp returns the application with a zero count.
func NewApp() *App {
	app := &App{}
	app.Use(&app.State)
	return app
}

// ApplyStateUpdates applies the mutations the state actor queued.
func (app *App) ApplyStateUpdates() {
	app.State.Apply()
}

// step adds delta to the count and clamps it at zero.
func (app *App) step(delta int) {
	app.State.Update(func() {
		app.State.Count = max(app.State.Count+delta, 0)
	})
}

// Keybinds implements ranch.KeyBinder. Arrow up increments and arrow down
// decrements; the handlers consume the key, so the engine does not page scroll.
func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Key: ranch.KeyUp, Handler: func() { app.step(1) }},
		{Key: ranch.KeyDown, Handler: func() { app.step(-1) }},
	}
}

// Render implements ranch.Component. Reading Count through UseState records it
// as a frame dependency, so the frame redraws only when the count changes.
func (app *App) Render() ranch.Element {
	count := ranch.UseState(&app.State.Count)
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderNone{},
			Color:   ranch.ColorBrightBlack,
		},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
				Child: "ranch counter",
			},
			ranch.Box{
				Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: 1},
				Children: []ranch.Element{
					ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "count:"},
					ranch.Text{Style: ranch.TextStyle{Bold: true}, Child: fmt.Sprintf("%d", count)},
				},
			},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "up increases, down decreases, q quits",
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
		fmt.Fprintln(os.Stderr, "counter:", err)
		os.Exit(1)
	}
	defer render.Close()

	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "counter:", err)
		os.Exit(1)
	}
}
