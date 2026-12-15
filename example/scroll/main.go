// Command scroll is a small ScrollView example. It shows 100 rows through a
// 10-row window, and the application owns the offset: keys and the wheel both
// move the same state value.
//
// Press j/k or the arrow keys to scroll, PgUp/PgDn to page, Home/End to jump,
// and q, Q, or Esc to quit. Run with --mouse to enable the wheel.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// visibleRows is the height of the scrolling window. A small fixed window keeps
// the example readable without terminal-size math.
const visibleRows = 10

// itemCount is the number of rows behind the window.
const itemCount = 100

// AppState is the component state. Offset is the number of rows hidden above the
// window, and positive values scroll down.
type AppState struct {
	ranch.State
	Offset int
}

// App is the application component.
type App struct {
	ranch.StateSet
	State AppState
	items []string
}

// NewApp returns the application with a numbered row list.
func NewApp() *App {
	app := &App{items: make([]string, itemCount)}
	for i := range app.items {
		app.items[i] = fmt.Sprintf("row %03d", i+1)
	}
	app.Use(&app.State)
	return app
}

// ApplyStateUpdates applies the mutations the state actor queued.
func (app *App) ApplyStateUpdates() {
	app.State.Apply()
}

// maxOffset reports the last offset that still fills the window.
func (app *App) maxOffset() int {
	return max(len(app.items)-visibleRows, 0)
}

// scroll moves the offset by delta rows, clamped to the content.
func (app *App) scroll(delta int) {
	app.State.Update(func() {
		app.State.Offset = min(max(app.State.Offset+delta, 0), app.maxOffset())
	})
}

// jump sets the offset directly from Home or End.
func (app *App) jump(offset int) {
	app.State.Update(func() {
		app.State.Offset = min(max(offset, 0), app.maxOffset())
	})
}

// Keybinds implements ranch.KeyBinder.
func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Key: ranch.KeyUp, Handler: func() { app.scroll(-1) }},
		{Key: ranch.KeyK, Handler: func() { app.scroll(-1) }},
		{Key: ranch.KeyDown, Handler: func() { app.scroll(1) }},
		{Key: ranch.KeyJ, Handler: func() { app.scroll(1) }},
		{Key: ranch.KeyPgUp, Handler: func() { app.scroll(-visibleRows) }},
		{Key: ranch.KeyPgDown, Handler: func() { app.scroll(visibleRows) }},
		{Key: ranch.KeyHome, Handler: func() { app.jump(0) }},
		{Key: ranch.KeyEnd, Handler: func() { app.jump(app.maxOffset()) }},
	}
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	offset := ranch.UseState(&app.State.Offset)
	offset = min(max(offset, 0), app.maxOffset())

	rows := make([]ranch.Element, 0, len(app.items))
	for _, item := range app.items {
		rows = append(rows, ranch.Text{Child: item})
	}

	last := min(offset+visibleRows, len(app.items))
	header := ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Justify: ranch.JustifySpaceBetween},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
				Child: "ranch scroll",
			},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: fmt.Sprintf("rows %d-%d of %d", offset+1, last, len(app.items)),
			},
		},
	}

	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
			Color:   ranch.ColorBrightBlack,
		},
		Children: []ranch.Element{
			header,
			ranch.ScrollView{
				Style:    ranch.ScrollStyle{Height: visibleRows},
				Offset:   offset,
				OnScroll: app.scroll,
				Child: ranch.Box{
					Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
					Children: rows,
				},
			},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "j/k or arrows scroll · PgUp/PgDn page · Home/End jump · q quits (--mouse for wheel)",
			},
		},
	}
}

func main() {
	mouse := flag.Bool("mouse", false, "enable wheel scrolling")
	flag.Parse()

	render, err := ranch.New(ranch.Options{
		ScreenMode: ranch.InlineRenderer,
		MaxFPS:     30,
		CtrlCExit:  true,
		Mouse:      *mouse,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "scroll:", err)
		os.Exit(1)
	}
	defer render.Close()

	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "scroll:", err)
		os.Exit(1)
	}
}
