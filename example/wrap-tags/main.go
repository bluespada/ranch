// Command wrap-tags lays a tag cloud out with Wrap. PointerRegion adds hover
// and click handling without a built-in tag widget.
//
// Click toggles a tag, hover highlights it, and q, Q, or Esc quits.
package main

import (
	"fmt"
	"maps"
	"os"

	"github.com/bluespada/ranch"
)

var tags = []string{"go", "terminal", "ranch", "tui", "streaming", "markdown", "focus", "virtual", "layout", "spans"}

// State is the application state.
type State struct {
	Selected map[string]bool
	Hovered  string
}

// App is the application component.
type App struct {
	Store *ranch.Store[State]
}

// NewApp returns the application with no tag selected.
func NewApp() *App {
	return &App{Store: ranch.NewStore(State{Selected: map[string]bool{}})}
}

// OnKey implements ranch.KeyHandler.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

func (app *App) tag(name string, selected, hovered bool) ranch.Element {
	style := ranch.TextStyle{Color: ranch.ColorBrightBlack}
	if selected {
		style = ranch.TextStyle{Color: ranch.ColorBlack, Background: ranch.ColorBrightCyan, Bold: true}
	} else if hovered {
		style = ranch.TextStyle{Color: ranch.ColorBrightCyan, Reverse: true}
	}
	return ranch.PointerRegion{
		OnClick: func() {
			app.Store.Update(func(s *State) {
				selected := maps.Clone(s.Selected)
				selected[name] = !selected[name]
				s.Selected = selected
			})
		},
		OnHover: func(ranch.Point) {
			app.Store.Update(func(s *State) {
				if s.Hovered != name {
					s.Hovered = name
				}
			})
		},
		OnLeave: func() {
			app.Store.Update(func(s *State) {
				if s.Hovered == name {
					s.Hovered = ""
				}
			})
		},
		Child: ranch.Box{
			Style:    ranch.BoxStyle{Padding: ranch.Padding{Left: 1, Right: 1}},
			Children: []ranch.Element{ranch.Text{Style: style, Child: name}},
		},
	}
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	state := ranch.Use(app.Store, func(s *State) State { return *s })
	children := make([]ranch.Element, 0, len(tags))
	for _, tag := range tags {
		children = append(children, app.tag(tag, state.Selected[tag], state.Hovered == tag))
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
			ranch.Text{Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan}, Child: "wrap tags"},
			ranch.Wrap{Gap: 1, LineGap: 0, Children: children},
			ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: fmt.Sprintf("selected: %d, q quits", len(state.Selected))},
		},
	}
}

func main() {
	render, err := ranch.New(ranch.Options{ScreenMode: ranch.AltRenderer, MaxFPS: 30})
	if err != nil {
		fmt.Fprintln(os.Stderr, "wrap-tags:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()
	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "wrap-tags:", err)
		os.Exit(1)
	}
}
