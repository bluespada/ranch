// Command unsplash-sheep-image draws a photo with ranch half-block cells. The
// image loads in OnMount. It uses the alternate screen by default; pass
// --inline for the normal buffer and --url for another picture. q quits.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/element"
)

// defaultURL is a portrait photo of a sheep on a heather moor.
const defaultURL = "https://images.unsplash.com/photo-1789878486006-3add6c81df11" +
	"?q=80&w=687&auto=format&fit=crop&ixlib=rb-4.1.0&ixid=NHwxMjA3fDA%3D"

// AppState is the component state.
type AppState struct {
	Loaded bool
	Err    string
}

// App is the application component.
type App struct {
	Store *ranch.Store[AppState]
	// Source supplies the picture. ImageNetwork caches the result, so the
	// preload in OnMount is reused by every frame.
	Source ranch.ImageSource
	// Fill stretches the root box to the terminal, which centers the picture on
	// the alternate screen. Inline drawing leaves it at the natural size.
	Fill   bool
	ctx    context.Context
	cancel context.CancelFunc
}

// NewApp returns the application with its image source.
func NewApp(source ranch.ImageSource) *App {
	return &App{
		Store:  ranch.NewStore(AppState{}),
		Source: source,
	}
}

// OnMount preloads the image off the render path.
func (app *App) OnMount() {
	app.ctx, app.cancel = context.WithCancel(context.Background())
	ranch.Go(func() {
		_, err := app.Source.Resolve()
		if app.ctx.Err() != nil {
			return
		}
		app.Store.Update(func(state *AppState) {
			if err != nil {
				state.Err = err.Error()
				return
			}
			state.Loaded = true
		})
	})
}

// OnUnmount cancels the image preload worker.
func (app *App) OnUnmount() {
	if app.cancel != nil {
		app.cancel()
	}
}

// OnKey implements ranch.KeyHandler. Ctrl+C exits by default; this app also
// binds q, Q, and Esc so the documented keys quit.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
		return true
	}
	return false
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	loaded := ranch.Use(app.Store, func(state *AppState) bool { return state.Loaded })
	failure := ranch.Use(app.Store, func(state *AppState) string { return state.Err })
	window := ranch.TerminalSize()

	height := 24
	if window.Height > 0 {
		height = min(max(window.Height-6, 8), 48)
	}

	children := make([]ranch.Element, 0, 2)
	switch {
	case failure != "":
		children = append(children, ranch.Text{
			Style: ranch.TextStyle{Color: ranch.ColorRed, Alignment: element.AlignmentCenter},
			Child: "cannot load image: " + failure,
		})
	case !loaded:
		children = append(children, ranch.Text{
			Style: ranch.TextStyle{Dim: true, Alignment: element.AlignmentCenter},
			Child: "loading image...",
		})
	default:
		children = append(children, ranch.Image{
			Source: app.Source,
			Height: height,
			Style:  ranch.ImageStyle{Alignment: element.AlignmentCenter},
		})
	}

	hint := "unsplash sheep · q, Q or Esc quits"
	if window.Width > 0 && window.Width < 50 {
		hint = "q, Q or Esc quits"
	}
	children = append(children, ranch.Text{
		Style: ranch.TextStyle{Dim: true, Alignment: element.AlignmentCenter},
		Child: hint,
	})

	style := ranch.BoxStyle{
		Flex:    ranch.StyleFlexCol,
		Gap:     1,
		Align:   ranch.AlignCenter,
		Justify: ranch.JustifyCenter,
		Padding: ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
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
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "unsplash-sheep-image:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()

	app := NewApp(ranch.ImageNetwork(*url))
	app.Fill = !*inline
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "unsplash-sheep-image:", err)
		os.Exit(1)
	}
}
