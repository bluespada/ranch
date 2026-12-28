// Command rentest-demo is a small app with a rentest test file showing click,
// key modifiers, wheel, waiting, cell reads, and golden files.
//
// Tab and Shift+Tab move focus, Enter activates the focused button, the wheel
// scrolls the list, and q, Q, or Esc quits.
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// State is the application state.
type State struct {
	Count int
}

// App is the application component.
type App struct {
	Store  *ranch.Store[State]
	Focus  *ranch.Focus
	Offset *ranch.Store[int]
}

// NewApp returns the application with focus on the increment button.
func NewApp() *App {
	return &App{
		Store:  ranch.NewStore(State{}),
		Focus:  ranch.NewFocus("inc", "dec"),
		Offset: ranch.NewStore(0),
	}
}

func (app *App) activate(id string) {
	app.Store.Update(func(s *State) {
		if id == "inc" {
			s.Count++
			return
		}
		s.Count = max(s.Count-1, 0)
	})
}

// OnKey implements ranch.KeyHandler.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease {
		return false
	}
	if app.Focus.HandleKey(key) {
		return true
	}
	switch key.Code {
	case ranch.KeyEnter:
		app.activate(app.Focus.Active())
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

func (app *App) button(id, label, active string) ranch.Element {
	style := ranch.TextStyle{Dim: true}
	if active == id {
		style = ranch.TextStyle{Reverse: true, Bold: true}
	}
	return ranch.PointerRegion{
		OnClick: func() {
			app.Focus.Set(id)
			app.activate(id)
		},
		Child: ranch.Text{Style: style, Child: label},
	}
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	state := ranch.Use(app.Store, func(s *State) State { return *s })
	active := app.Focus.Use()
	rows := make([]ranch.Element, 10)
	for i := range rows {
		rows[i] = ranch.Text{Child: fmt.Sprintf("row %02d", i+1)}
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Width:   40,
			Flex:    ranch.StyleFlexCol,
			Gap:     0,
			Padding: ranch.Padding{Left: 1, Right: 1},
			Border:  ranch.BorderOutline{},
		},
		Children: []ranch.Element{
			ranch.Text{Style: ranch.TextStyle{Bold: true}, Child: fmt.Sprintf("count: %d", state.Count)},
			ranch.Box{
				Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: 1},
				Children: []ranch.Element{
					app.button("inc", "+ inc", active),
					app.button("dec", "- dec", active),
				},
			},
			ranch.ScrollView{
				Style:  ranch.ScrollStyle{Width: 30, Height: 3, ScrollBar: ranch.ScrollBarNone},
				Offset: app.Offset,
				Child:  ranch.Box{Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol}, Children: rows},
			},
			ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "tab focus, enter run, wheel scroll, q quits"},
		},
	}
}

func main() {
	render, err := ranch.New(ranch.Options{ScreenMode: ranch.AltRenderer, MaxFPS: 30})
	if err != nil {
		fmt.Fprintln(os.Stderr, "rentest-demo:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()
	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "rentest-demo:", err)
		os.Exit(1)
	}
}
