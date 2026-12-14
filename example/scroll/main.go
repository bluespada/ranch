// Command scroll shows the scroll the engine owns on the alternate screen, where a terminal
// keeps no scrollback of its own. The list is longer than any terminal, so the viewport can
// travel: the wheel scrolls with acceleration, PgUp and PgDn move a page, and j and k call
// Runtime.ScrollBy, which is how an application binds scrolling to keys of its own.
//
// It starts at the first line. Run it with --inline to see the other model, where the
// terminal holds the scrollback, the frame keeps to the tail and the wheel does nothing.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// lines is how many rows the list holds, which is more than a terminal shows at once so the
// viewport has somewhere to go.
const lines = 60

// App is the application component.
type App struct {
	ranch.Element
	// scroll moves the viewport, and nil leaves the wheel and the page keys alone.
	scroll func(rows int)
}

// OnMount scrolls to the first line, so the demo opens on the top of the list instead of the
// tail a log would show. The engine clamps the request to the rows that exist.
func (app *App) OnMount() {
	app.scroll(1 << 20)
}

// Keybinds implements ranch.KeyBinder. j and k drive the viewport through Runtime.ScrollBy,
// one row at a time, next to the wheel and the page keys the engine already binds.
func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Key: ranch.KeyJ, Handler: func() { app.scroll(-1) }},
		{Key: ranch.KeyK, Handler: func() { app.scroll(1) }},
	}
}

// Render implements ranch.Component. Every line goes into the frame, which is taller than the
// terminal on purpose.
func (app *App) Render() ranch.Element {
	rows := make([]ranch.Element, 0, lines+2)
	rows = append(rows, ranch.Text{
		Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
		Child: "scroll demo",
	})
	for i := 1; i <= lines; i++ {
		style := ranch.TextStyle{}
		if i%10 == 0 {
			style = ranch.TextStyle{Bold: true, Color: ranch.ColorBrightMagenta}
		}
		rows = append(rows, ranch.Text{
			Style: style,
			Child: fmt.Sprintf("line %02d  the quick brown fox jumps over the lazy dog", i),
		})
	}
	rows = append(rows, ranch.Text{
		Style: ranch.TextStyle{Dim: true},
		Child: "wheel or PgUp/PgDn scrolls, j/k scroll one row, q quits",
	})
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
		},
		Children: rows,
	}
}

func main() {
	inline := flag.Bool("inline", false, "draw inline, where the terminal owns the scrollback")
	flag.Parse()

	mode := ranch.AltRenderer
	if *inline {
		mode = ranch.InlineRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode: mode,
		MaxFPS:     30,
		CtrlCExit:  true,
		WheelLines: 0,
		// The wheel only reaches an application that asks the terminal for pointer events. The
		// alternate screen asks, because a terminal keeps no scrollback there for itself to
		// scroll; inline leaves the mouse to the terminal, which scrolls its own history.
		Mouse: !*inline,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "scroll:", err)
		os.Exit(1)
	}
	defer render.Close()

	app := &App{scroll: render.ScrollBy}
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "scroll:", err)
		os.Exit(1)
	}
}
