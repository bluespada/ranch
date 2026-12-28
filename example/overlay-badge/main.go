// Command overlay-badge shows a Stack with a right-anchored badge, a clipped
// notice, and a separator. The badge is clickable.
//
// Press + and - to change the badge count, c to toggle the clipped notice, and
// q, Q, or Esc to quit.
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// State is the application state.
type State struct {
	Count  int
	Notice bool
}

// App is the application component.
type App struct {
	Store *ranch.Store[State]
}

// NewApp returns the application with a starting badge count.
func NewApp() *App {
	return &App{Store: ranch.NewStore(State{Count: 3})}
}

// OnKey implements ranch.KeyHandler.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case '+', '=':
		app.Store.Update(func(s *State) { s.Count++ })
	case '-':
		app.Store.Update(func(s *State) { s.Count = max(s.Count-1, 0) })
	case 'c':
		app.Store.Update(func(s *State) { s.Notice = !s.Notice })
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	state := ranch.Use(app.Store, func(s *State) State { return *s })
	panel := ranch.Box{
		Style: ranch.BoxStyle{
			Width:   44,
			Height:  12,
			Flex:    ranch.StyleFlexCol,
			Padding: ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
			Color:   ranch.ColorBrightBlack,
		},
		Children: []ranch.Element{
			ranch.Text{Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan}, Child: "dashboard"},
			ranch.Separator{},
			ranch.Text{Child: "badge is a Positioned child of a Stack"},
			ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "+/- change badge, c toggles notice, q quits"},
		},
	}
	badge := ranch.PointerRegion{
		OnClick: func() {
			app.Store.Update(func(s *State) { s.Count++ })
		},
		Child: ranch.Box{
			Style: ranch.BoxStyle{
				Padding:    ranch.Padding{Left: 1, Right: 1},
				Background: ranch.ColorBrightCyan,
				Color:      ranch.ColorBlack,
			},
			Children: []ranch.Element{
				ranch.Text{Style: ranch.TextStyle{Bold: true}, Child: fmt.Sprintf("%d", state.Count)},
			},
		},
	}
	children := []ranch.Element{
		panel,
		ranch.Positioned{Right: 2, Top: 0, Child: badge},
	}
	if state.Notice {
		children = append(children, ranch.Positioned{
			Left: 4, Bottom: 2,
			Child: ranch.Clip{
				Rect: ranch.Rect{Width: 18, Height: 1},
				Child: ranch.Text{
					Style: ranch.TextStyle{Reverse: true},
					Child: "a long notice that is clipped at the edge",
				},
			},
		})
	}
	return ranch.Stack{Children: children}
}

func main() {
	render, err := ranch.New(ranch.Options{ScreenMode: ranch.AltRenderer, MaxFPS: 30})
	if err != nil {
		fmt.Fprintln(os.Stderr, "overlay-badge:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()
	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "overlay-badge:", err)
		os.Exit(1)
	}
}
