// Command progress shows six progress bar styles in a borderless grid. A timer
// advances one shared fraction so every style can be compared side by side.
//
// Press q, Q, or Esc to quit.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/bluespada/ranch"
)

// AppState is the component state.
type AppState struct {
	ranch.State
	Progress float64
	Forward  bool
	Ticks    int
}

// App is the application component.
type App struct {
	ranch.StateSet
	State AppState
	stop  chan struct{}
}

// NewApp returns the component with its stop channel ready.
func NewApp() *App {
	app := &App{stop: make(chan struct{})}
	app.Use(&app.State)
	return app
}

// OnMount starts the progress timer before the first frame.
func (app *App) OnMount() {
	go app.run()
}

// run advances the shared progress on a timer.
func (app *App) run() {
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-app.stop:
			return
		case <-ticker.C:
			app.State.Update(func() {
				step := 0.012
				if app.State.Forward {
					app.State.Progress += step
					if app.State.Progress >= 1 {
						app.State.Progress = 1
						app.State.Forward = false
					}
				} else {
					app.State.Progress -= step
					if app.State.Progress <= 0 {
						app.State.Progress = 0
						app.State.Forward = true
					}
				}
				app.State.Ticks++
			})
		}
	}
}

// OnUnmount stops the progress timer.
func (app *App) OnUnmount() {
	close(app.stop)
}

// cardBackground is the card fill shared by every progress bar.
var cardBackground = ranch.ColorHex("#1E232C")

// columns reports how many cards fit on one row.
func columns(width int) int {
	switch {
	case width >= 72:
		return 3
	case width >= 42:
		return 2
	default:
		return 1
	}
}

// Keybinds implements ranch.KeyBinder. CtrlCExit is enabled in main; this app
// also binds q, Q, and Esc so the documented keys quit.
func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Keys: []ranch.KeyCode{ranch.KeyQ, 'Q', ranch.KeyEsc}, Handler: ranch.Quit},
	}
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	progress := ranch.UseState(&app.State.Progress)
	forward := ranch.UseState(&app.State.Forward)
	ticks := ranch.UseState(&app.State.Ticks)
	window := ranch.TerminalSize()
	count := columns(window.Width)
	const gap = 1
	const padding = 2
	available := max(window.Width-padding-(count-1)*gap, count)
	cardWidth := max(available/count, 12)
	barWidth := max(cardWidth-2, 4)

	rows := make([]ranch.Element, 0, (len(barNames)+count-1)/count)
	for start := 0; start < len(barNames); start += count {
		children := make([]ranch.Element, 0, count)
		for i := 0; i < count && start+i < len(barNames); i++ {
			kind := barKind(start + i)
			children = append(children, ranch.Box{
				Style: ranch.BoxStyle{
					Width:      cardWidth,
					Height:     3,
					Padding:    ranch.StylePadding{Left: 1, Right: 1},
					Background: cardBackground,
				},
				Children: []ranch.Element{
					ranch.Box{
						Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Justify: ranch.JustifySpaceBetween},
						Children: []ranch.Element{
							ranch.Text{Style: ranch.TextStyle{Bold: true, Color: barColors[kind]}, Child: barNames[kind]},
							ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: fmt.Sprintf("%3.0f%%", progress*100)},
						},
					},
					barView{kind: kind, width: barWidth, fraction: progress, forward: forward, tick: ticks},
				},
			})
		}
		rows = append(rows, ranch.Box{
			Style:    ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: gap},
			Children: children,
		})
	}

	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.StylePadding{Top: 1, Bottom: 1, Left: 1, Right: 1},
		},
		Children: []ranch.Element{
			ranch.Text{Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan}, Child: "ranch progress styles"},
			ranch.Box{
				Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Gap: gap},
				Children: rows,
			},
			ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "borderless grid · q, Q or Esc quits"},
		},
	}
}

func main() {
	alt := flag.Bool("alt", false, "draw on the alternate screen")
	flag.Parse()
	mode := ranch.InlineRenderer
	if *alt {
		mode = ranch.AltRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode: mode,
		MaxFPS:     30,
		CtrlCExit:  true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "progress:", err)
		os.Exit(1)
	}
	defer render.Close()

	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "progress:", err)
		os.Exit(1)
	}
}
