// Command focus-form builds a two-field form on the Focus primitive. Tab and
// Shift+Tab move focus, Enter submits, and Esc quits.
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// State is the form state.
type State struct {
	Name    string
	Email   string
	Message string
}

// App is the application component.
type App struct {
	Store *ranch.Store[State]
	Focus *ranch.Focus
}

// NewApp returns the application with focus on the name field.
func NewApp() *App {
	return &App{
		Store: ranch.NewStore(State{}),
		Focus: ranch.NewFocus("name", "email"),
	}
}

// OnKey implements ranch.KeyHandler. Tab traversal runs before other handling.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease {
		return false
	}
	if app.Focus.HandleKey(key) {
		return true
	}
	switch key.Code {
	case ranch.KeyEnter:
		app.submit()
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

func (app *App) submit() {
	state := app.Store.Get()
	app.Store.Update(func(s *State) {
		s.Message = fmt.Sprintf("submitted: %s <%s>", state.Name, state.Email)
	})
}

// field renders one labeled input with a focus ring.
func (app *App) field(id, label, value string, active string, onChange func(string)) ranch.Element {
	focused := active == id
	var border ranch.BorderStyle = ranch.BorderNone{}
	color := ranch.ColorBrightBlack
	if focused {
		border = ranch.BorderOutline{}
		color = ranch.ColorBrightCyan
	}
	return ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol, Gap: 0, Border: border, Color: color, Padding: ranch.Padding{Left: 1, Right: 1}},
		Children: []ranch.Element{
			ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: label},
			ranch.Input{
				Value:    value,
				Focused:  focused,
				OnChange: onChange,
				OnClick:  func() { app.Focus.Set(id) },
			},
		},
	}
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	state := ranch.Use(app.Store, func(s *State) State { return *s })
	active := app.Focus.Use()
	return ranch.Box{
		Style: ranch.BoxStyle{
			Width:   56,
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
		},
		Children: []ranch.Element{
			ranch.Text{Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan}, Child: "focus form"},
			app.field("name", "name", state.Name, active, func(v string) {
				app.Store.Update(func(s *State) { s.Name = v })
			}),
			app.field("email", "email", state.Email, active, func(v string) {
				app.Store.Update(func(s *State) { s.Email = v })
			}),
			ranch.Separator{},
			ranch.Text{Child: state.Message},
			ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "Tab moves focus, Enter submits, Esc quits"},
		},
	}
}

func main() {
	render, err := ranch.New(ranch.Options{ScreenMode: ranch.AltRenderer, MaxFPS: 30})
	if err != nil {
		fmt.Fprintln(os.Stderr, "focus-form:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()
	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "focus-form:", err)
		os.Exit(1)
	}
}
