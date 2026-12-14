// Command render is a small ranch application: a bordered box whose counter is fed
// by an actor state update once per second, whose rows appear only when the window
// is large enough to hold them, and whose accent color switches on a click, on
// Ctrl+T or on the space bar.
//
// The default is inline drawing, which keeps the shell history above the frame.
// Run it with --alt to draw on the alternate screen buffer instead, and --clear to
// erase the inline frame on exit.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/bluespada/ranch"
)

const (
	accentOrange = "#FF8C00"
	accentBlue   = "#4FC1FF"
)

// AppState is the application state. Embedding ranch.State turns it into an actor:
// mutations are queued and applied on the render goroutine before each frame.
type AppState struct {
	ranch.State
	Ticks int
	Color string
}

// App is the application component.
type App struct {
	ranch.Element
	State AppState
	// Mouse reports whether the application asked for pointer events, which is what
	// the hint row shows.
	Mouse bool
	done  chan struct{}
}

// NewApp returns the application.
func NewApp() *App {
	return &App{
		State: AppState{Color: accentOrange},
		done:  make(chan struct{}),
	}
}

// OnMount starts the goroutine that feeds state. It runs before the first frame.
func (app *App) OnMount() {
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				app.State.Update(func() { app.State.Ticks++ })
			case <-app.done:
				return
			}
		}
	}()
}

// OnUnmount stops the goroutine started in OnMount.
func (app *App) OnUnmount() {
	close(app.done)
}

// ApplyStateUpdates applies the mutations the state actor queued.
func (app *App) ApplyStateUpdates() {
	app.State.Apply()
}

// ChangeColor swaps the accent color. It queues the mutation so the color changes
// on the next frame, whoever ran the handler.
func (app *App) ChangeColor() {
	app.State.Update(func() {
		if app.State.Color == accentOrange {
			app.State.Color = accentBlue
			return
		}
		app.State.Color = accentOrange
	})
}

// Keybinds implements ranch.KeyBinder. A matched bind wins over the engine quit
// keys, so an application can take a key for itself.
func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Mods: ranch.ModCtrl, Key: ranch.KeyT, Handler: app.ChangeColor},
	}
}

// OnKeyPress implements ranch.KeyPresser for keys that need no modifier.
func (app *App) OnKeyPress(key ranch.Key) {
	if key.Code == ranch.KeySpace {
		app.ChangeColor()
	}
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	ticks := ranch.UseState(&app.State.Ticks)
	accent := ranch.UseState(&app.State.Color)
	window := ranch.TerminalSize()
	children := []ranch.Element{
		ranch.Text{Child: "Hello"},
		ranch.Text{Child: "World"},
		ranch.Text{
			Style: ranch.TextStyle{Color: ranch.ColorHex(accent), Bold: true},
			Child: fmt.Sprintf("ticks %d", ticks),
		},
		ranch.Text{
			Style:   ranch.TextStyle{Color: ranch.ColorHex(accent), Underline: true},
			Child:   "Switch Color",
			OnClick: app.ChangeColor,
		},
	}
	if window.Width >= 40 {
		children = append(children, ranch.Text{
			Style: ranch.TextStyle{Dim: true},
			Child: fmt.Sprintf("window %dx%d", window.Width, window.Height),
		})
	}
	if window.Height >= 12 {
		hint := "ctrl+t or space switches color, q quits"
		if app.Mouse {
			hint = "click, drag to select, ctrl+t or space switches color, q quits"
		}
		children = append(children, ranch.Text{
			Style: ranch.TextStyle{Dim: true},
			Child: hint,
		})
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
		},
		Children: children,
	}
}

func main() {
	alt := flag.Bool("alt", false, "draw on the alternate screen buffer instead of inline")
	clear := flag.Bool("clear", false, "erase the inline frame when the program exits")
	mouse := flag.Bool("mouse", false, "ask for pointer events so clicks work; while on, dragging text no longer selects it")
	flag.Parse()

	mode := ranch.InlineRenderer
	if *alt {
		mode = ranch.AltRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode:   mode,
		MaxFPS:       30,
		CtrlCExit:    true,
		ClearOnExit:  *clear,
		Mouse:        *mouse,
		CopyOnSelect: *mouse,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "render:", err)
		os.Exit(1)
	}
	defer render.Close()

	app := NewApp()
	app.Mouse = *mouse
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "render:", err)
		os.Exit(1)
	}
}
