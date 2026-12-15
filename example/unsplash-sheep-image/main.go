// Command unsplash-sheep-image draws a photo with ranch half-block cells. The
// image is fetched and decoded on a background goroutine in OnMount so the
// render goroutine never waits on the network.
//
// The default is the alternate screen. Run it with --inline to draw in the
// normal buffer, and --url to load a different picture. Press q, Q, or Esc to
// quit.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// defaultURL is a portrait photo of a sheep on a heather moor.
const defaultURL = "https://images.unsplash.com/photo-1789878486006-3add6c81df11" +
	"?q=80&w=687&auto=format&fit=crop&ixlib=rb-4.1.0&ixid=NHwxMjA3fDA%3D"

// AppState is the component state. Embedding ranch.State turns it into an
// actor: mutations are queued and applied on the render goroutine before each
// frame.
type AppState struct {
	ranch.State
	Loaded bool
	Err    string
}

// App is the application component.
type App struct {
	ranch.StateSet
	State AppState
	// Source supplies the picture. ImageNetwork caches the result, so the
	// preload in OnMount is reused by every frame.
	Source ranch.ImageSource
	// Fill stretches the root box to the terminal, which centers the picture on
	// the alternate screen. Inline drawing leaves it at the natural size.
	Fill bool
}

// NewApp returns the application with its image source.
func NewApp(source ranch.ImageSource) *App {
	app := &App{Source: source}
	app.Use(&app.State)
	return app
}

// OnMount preloads the image so the first drawn frame does not block on fetch
// and decode. State.Update wakes the frame loop when the load finishes.
func (app *App) OnMount() {
	go func() {
		_, err := app.Source.Resolve()
		app.State.Update(func() {
			if err != nil {
				app.State.Err = err.Error()
				return
			}
			app.State.Loaded = true
		})
	}()
}

// ApplyStateUpdates applies the mutations the state actor queued.
func (app *App) ApplyStateUpdates() {
	app.State.Apply()
}

// Keybinds implements ranch.KeyBinder. Control-C quits by default; this app
// also binds q, Q, and Esc so the documented keys quit.
func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Keys: []ranch.KeyCode{ranch.KeyQ, 'Q', ranch.KeyEsc}, Handler: ranch.Quit},
	}
}

// Render implements ranch.Component. The image keeps its aspect ratio when the
// height is fixed, and Measure clamps it to the parent width on narrow
// terminals.
func (app *App) Render() ranch.Element {
	loaded := ranch.UseState(&app.State.Loaded)
	failure := ranch.UseState(&app.State.Err)
	window := ranch.TerminalSize()

	height := 24
	if window.Height > 0 {
		height = min(max(window.Height-6, 8), 48)
	}

	children := make([]ranch.Element, 0, 2)
	switch {
	case failure != "":
		children = append(children, ranch.Text{
			Style: ranch.TextStyle{Color: ranch.ColorRed, Alignment: ranch.AlignmentCenter},
			Child: "cannot load image: " + failure,
		})
	case !loaded:
		children = append(children, ranch.Text{
			Style: ranch.TextStyle{Dim: true, Alignment: ranch.AlignmentCenter},
			Child: "loading image...",
		})
	default:
		children = append(children, ranch.Image{
			Source: app.Source,
			Height: height,
			Style:  ranch.ImageStyle{Alignment: ranch.AlignmentCenter},
		})
	}

	hint := "unsplash sheep · q, Q or Esc quits"
	if window.Width > 0 && window.Width < 50 {
		hint = "q, Q or Esc quits"
	}
	children = append(children, ranch.Text{
		Style: ranch.TextStyle{Dim: true, Alignment: ranch.AlignmentCenter},
		Child: hint,
	})

	style := ranch.BoxStyle{
		Flex:    ranch.StyleFlexCol,
		Gap:     1,
		Align:   ranch.BoxAlignCenter,
		Justify: ranch.JustifyCenter,
		Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
		Border:  ranch.BorderNone{},
	}
	if app.Fill && window.Width > 0 && window.Height > 0 {
		style.Width = window.Width
		style.Height = window.Height
	}
	return ranch.Box{Style: style, Children: children}
}

func main() {
	inline := flag.Bool("inline", false, "draw in the normal screen buffer")
	url := flag.String("url", defaultURL, "image URL or data URL")
	flag.Parse()

	mode := ranch.AltRenderer
	if *inline {
		mode = ranch.InlineRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode: mode,
		MaxFPS:     30,
		CtrlCExit:  true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "unsplash-sheep-image:", err)
		os.Exit(1)
	}
	defer render.Close()

	app := NewApp(ranch.ImageNetwork(*url))
	app.Fill = !*inline
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "unsplash-sheep-image:", err)
		os.Exit(1)
	}
}
