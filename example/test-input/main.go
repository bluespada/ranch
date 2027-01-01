// Command test-input prints every key event the runtime delivers, with a
// running count per key. It draws inline so the output stays in the scrollback
// and can be copied or pasted. Press Ctrl+C to quit.
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// State is the text the app draws.
type State struct {
	Last  string
	Count int
	Press int
	Rel   int
	Rep   int
	Log   []string
}

// App records each key event in a store keyed by key code.
type App struct {
	Store  *ranch.Store[State]
	counts map[ranch.KeyCode]int
}

// NewApp returns the app with an empty log.
func NewApp() *App {
	return &App{
		Store:  ranch.NewStore(State{Last: "press any key"}),
		counts: make(map[ranch.KeyCode]int),
	}
}

// OnKey implements ranch.KeyHandler. Every key is recorded and consumed, and
// Ctrl+C quits.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods.Contains(ranch.ModCtrl) && (key.Code == ranch.KeyC || key.Code == 0x03) {
		ranch.Quit()
		return true
	}
	app.counts[key.Code]++
	count := app.counts[key.Code]
	app.Store.Update(func(s *State) {
		s.Last = fmt.Sprintf("code=%d text=%q mods=%d kind=%d count=%d", key.Code, key.Text, key.Mods, key.Kind, count)
		s.Count++
		switch key.Kind {
		case ranch.KeyRelease:
			s.Rel++
		case ranch.KeyRepeat:
			s.Rep++
		default:
			s.Press++
		}
		s.Log = append(s.Log, s.Last)
		if len(s.Log) > 8 {
			s.Log = s.Log[len(s.Log)-8:]
		}
	})
	return true
}

// Render draws the counters and the last eight events.
func (app *App) Render() ranch.Element {
	state := ranch.Use(app.Store, func(s *State) State { return *s })
	lines := []ranch.Element{
		ranch.Text{Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan}, Child: "test-input"},
		ranch.Text{Child: fmt.Sprintf("total=%d press=%d repeat=%d release=%d", state.Count, state.Press, state.Rep, state.Rel)},
		ranch.Text{Child: state.Last},
		ranch.Separator{},
	}
	for _, entry := range state.Log {
		lines = append(lines, ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: entry})
	}
	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Padding: ranch.Padding{Left: 1, Right: 1}, Border: ranch.BorderOutline{}},
		Children: lines,
	}
}

func main() {
	render, err := ranch.New(ranch.Options{ScreenMode: ranch.InlineRenderer, MaxFPS: 30})
	if err != nil {
		fmt.Fprintln(os.Stderr, "test-input:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()
	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "test-input:", err)
		os.Exit(1)
	}
}
