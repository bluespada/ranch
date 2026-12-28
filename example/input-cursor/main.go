// Command input-cursor shows an Input switching between a painted cursor cell
// and the terminal's native cursor. Ctrl+Space toggles the cursor style, typing
// edits the value, and Esc quits.
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// State is the application state.
type State struct {
	Value  string
	Native bool
}

// App is the application component.
type App struct {
	Store *ranch.Store[State]
}

// NewApp returns the application with the painted cursor selected.
func NewApp() *App {
	return &App{Store: ranch.NewStore(State{Value: "hello"})}
}

// OnKey implements ranch.KeyHandler. A focused Input takes printable keys
// first, so Esc quits and Ctrl+Space toggles the cursor style.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease {
		return false
	}
	if key.Mods == ranch.ModCtrl && key.Code == ranch.KeySpace {
		app.Store.Update(func(s *State) { s.Native = !s.Native })
		return true
	}
	switch key.Code {
	case ranch.KeyEsc:
		ranch.Quit()
		return true
	}
	return false
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	state := ranch.Use(app.Store, func(s *State) State { return *s })
	cursor := "painted cell"
	if state.Native {
		cursor = "native terminal cursor"
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Width:   52,
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
		},
		Children: []ranch.Element{
			ranch.Text{Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan}, Child: "input cursor"},
			ranch.Input{
				Value:   state.Value,
				Focused: true,
				Style: ranch.InputStyle{
					CursorNative: state.Native,
					Color:        ranch.ColorBrightWhite,
				},
				OnChange: func(value string) {
					app.Store.Update(func(s *State) { s.Value = value })
				},
			},
			ranch.Separator{},
			ranch.Text{Child: fmt.Sprintf("cursor: %s", cursor)},
			ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "Ctrl+Space toggles the cursor, Esc quits"},
		},
	}
}

func main() {
	render, err := ranch.New(ranch.Options{ScreenMode: ranch.AltRenderer, MaxFPS: 30})
	if err != nil {
		fmt.Fprintln(os.Stderr, "input-cursor:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()

	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "input-cursor:", err)
		os.Exit(1)
	}
}
