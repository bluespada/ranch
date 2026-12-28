// Command fatal-error-example shows the debug panic report. Pick a panic and
// press Enter. The loop recovers one panic per run and, with Options.Debug,
// prints the message, source line, and stack to the terminal.
//
// Pass -alt for the alternate screen.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// choice is one panic the example can raise.
type choice struct {
	Label string
	Fire  func(app *App)
}

// AppState is the component state.
type AppState struct {
	Cursor int
	// ScopePanic makes Render return a scope whose build panics.
	ScopePanic bool
}

// App is the application component.
type App struct {
	Store *ranch.Store[AppState]
}

var choices = []choice{
	{Label: "Type error (interface conversion)", Fire: statePanic(triggerTypeError)},
	{Label: "Fatal error (nil pointer dereference)", Fire: statePanic(triggerFatalError)},
	{Label: "Index out of range (slice bounds)", Fire: statePanic(triggerIndexError)},
	{Label: "Error value (errors.New panic)", Fire: statePanic(triggerErrorPanic)},
	{Label: "Scope build panic", Fire: func(app *App) {
		app.Store.Update(func(state *AppState) { state.ScopePanic = true })
	}},
}

// statePanic queues panicFn as a state mutation, which the loop applies on the
// render goroutine before the next frame.
func statePanic(panicFn func()) func(app *App) {
	return func(app *App) {
		app.Store.Update(func(*AppState) { panicFn() })
	}
}

// triggerTypeError panics with a runtime type assertion failure.
func triggerTypeError() {
	var value any = "not a number"
	_ = value.(int)
}

// triggerFatalError panics with a nil pointer dereference, which the runtime
// raises as a fault and the loop recovers like any other panic.
func triggerFatalError() {
	var pointer *int
	_ = *pointer + 1
}

// triggerIndexError panics with a slice index out of range.
func triggerIndexError() {
	var values []int
	_ = values[3]
}

// triggerErrorPanic panics with an error value, so the report shows its
// Error() text and PanicError unwraps to it.
func triggerErrorPanic() {
	panic(errors.New("custom error value"))
}

// NewApp returns the application with the cursor on the first choice.
func NewApp() *App {
	return &App{Store: ranch.NewStore(AppState{})}
}

// move shifts the cursor by delta and wraps at the ends.
func (app *App) move(delta int) {
	app.Store.Update(func(state *AppState) {
		count := len(choices)
		state.Cursor = (state.Cursor + delta + count) % count
	})
}

// fire triggers the selected choice. Every choice runs on the render goroutine.
func (app *App) fire(index int) {
	if index < 0 || index >= len(choices) {
		return
	}
	choices[index].Fire(app)
}

// OnKey implements ranch.KeyHandler. Each choice has a digit key from 1 to
// the list length.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyUp:
		app.move(-1)
	case ranch.KeyDown:
		app.move(1)
	case ranch.KeyEnter:
		app.fire(app.Store.Get().Cursor)
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
	default:
		if key.Code >= '1' && key.Code <= '0'+ranch.KeyCode(len(choices)) {
			app.fire(int(key.Code - '1'))
			return true
		}
		return false
	}
	return true
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	if ranch.Use(app.Store, func(state *AppState) bool { return state.ScopePanic }) {
		return ranch.Widget(func() ranch.Element {
			panic("scope build boom")
		})
	}
	cursor := ranch.Use(app.Store, func(state *AppState) int { return state.Cursor })
	rows := make([]ranch.Element, 0, len(choices))
	for index, item := range choices {
		marker := ""
		style := ranch.TextStyle{Color: ranch.ColorBrightBlack}
		if index == cursor {
			marker = "›"
			style = ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan}
		}
		rows = append(rows, ranch.Box{
			Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow},
			Children: []ranch.Element{
				ranch.Box{
					Style:    ranch.BoxStyle{Width: 2},
					Children: []ranch.Element{ranch.Text{Style: style, Child: marker}},
				},
				ranch.Text{
					Style: style,
					Child: fmt.Sprintf("%d. %s", index+1, item.Label),
				},
			},
		})
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
		},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
				Child: "fatal-error-example",
			},
			ranch.Box{
				Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
				Children: rows,
			},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "up/down selects, enter or 1-5 triggers the panic, q quits",
			},
		},
	}
}

func main() {
	alt := flag.Bool("alt", false, "draw on the alternate screen buffer")
	flag.Parse()

	mode := ranch.InlineRenderer
	if *alt {
		mode = ranch.AltRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode: mode,
		MaxFPS:     30,
		Debug:      true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "fatal-error-example:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()

	if err := render.Render(NewApp()); err != nil {
		// The report has printed to stdout and the terminal is restored by the
		// time Render returns the error. Print the one-line error on stderr so
		// an exit status still carries the cause.
		fmt.Fprintln(os.Stderr, "fatal-error-example:", err)
		os.Exit(1)
	}
}
