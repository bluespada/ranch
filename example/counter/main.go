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

// State is the application state. Update mutates it under the store lock and
// wakes the frame loop.
type State struct {
	Count int
}

// step adds delta to the count and clamps it at zero.
func (s *State) step(delta int) {
	s.Count = max(s.Count+delta, 0)
}

// App is the application component.
type App struct {
	Store *ranch.Store[State]
}

// NewApp returns the application with a zero count.
func NewApp() *App {
	return &App{Store: ranch.NewStore(State{})}
}

// OnKey implements ranch.KeyHandler. Arrow up increments and arrow down
// decrements; the handlers consume the key, so the engine does not page scroll.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyUp:
		app.Store.Update(func(s *State) { s.step(1) })
	case ranch.KeyDown:
		app.Store.Update(func(s *State) { s.step(-1) })
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

// Render implements ranch.Component. Reading Count through ranch.Use records it
// as a frame dependency, so the frame redraws only when the count changes.
func (app *App) Render() ranch.Element {
	count := ranch.Use(app.Store, func(s *State) int { return s.Count })
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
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
	defer func() { _ = render.Close() }()

	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "counter:", err)
		os.Exit(1)
	}
}
