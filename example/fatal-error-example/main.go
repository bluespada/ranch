// Command fatal-error-example shows the debug panic report. Pick one of the
// panics and press Enter (or its number): the handler panics, the render loop
// recovers it, the terminal is restored, and with Options.Debug the example
// prints a report of the panic message, the source line, and the call stack
// inline, like ordinary command output.
//
// The loop recovers one panic per run. The list carries several panics so each
// kind of site can be checked: a runtime type assertion, a nil dereference, an
// index out of range, a panic with an error value, and a panic inside a scope
// build. Pass -alt to draw on the alternate screen buffer.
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
	ranch.State
	Cursor int
	// ScopePanic makes Render return a scope whose build panics.
	ScopePanic bool
}

// App is the application component.
type App struct {
	ranch.StateSet
	State AppState
}

var choices = []choice{
	{Label: "Type error (interface conversion)", Fire: statePanic(triggerTypeError)},
	{Label: "Fatal error (nil pointer dereference)", Fire: statePanic(triggerFatalError)},
	{Label: "Index out of range (slice bounds)", Fire: statePanic(triggerIndexError)},
	{Label: "Error value (errors.New panic)", Fire: statePanic(triggerErrorPanic)},
	{Label: "Scope build panic", Fire: func(app *App) {
		app.State.Update(func() { app.State.ScopePanic = true })
	}},
}

// statePanic queues panicFn as a state mutation, which the loop applies on the
// render goroutine before the next frame.
func statePanic(panicFn func()) func(app *App) {
	return func(app *App) {
		app.State.Update(panicFn)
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
	app := &App{}
	app.Use(&app.State)
	return app
}

// move shifts the cursor by delta and wraps at the ends.
func (app *App) move(delta int) {
	app.State.Update(func() {
		count := len(choices)
		app.State.Cursor = (app.State.Cursor + delta + count) % count
	})
}

// fire triggers the selected choice. Every choice runs on the render goroutine.
func (app *App) fire(index int) {
	if index < 0 || index >= len(choices) {
		return
	}
	choices[index].Fire(app)
}

// Keybinds implements ranch.KeyBinder. Each choice has a digit key from 1 to
// the list length.
func (app *App) Keybinds() []ranch.Keybind {
	binds := []ranch.Keybind{
		{Key: ranch.KeyUp, Handler: func() { app.move(-1) }},
		{Key: ranch.KeyDown, Handler: func() { app.move(1) }},
		{Key: ranch.KeyEnter, Handler: func() { app.fire(app.State.Cursor) }},
		{Keys: []ranch.KeyCode{ranch.KeyQ, ranch.KeyEsc}, Handler: ranch.Quit},
	}
	for index := range choices {
		binds = append(binds, ranch.Keybind{Key: ranch.KeyCode('1' + index), Handler: func() { app.fire(index) }})
	}
	return binds
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	if ranch.UseState(&app.State.ScopePanic) {
		return ranch.NewScope(func() ranch.Element {
			panic("scope build boom")
		})
	}
	cursor := ranch.UseState(&app.State.Cursor)
	rows := make([]ranch.Element, 0, len(choices))
	for index, item := range choices {
		prefix := "  "
		style := ranch.TextStyle{Color: ranch.ColorBrightBlack}
		if index == cursor {
			prefix = "› "
			style = ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan}
		}
		rows = append(rows, ranch.Text{
			Style: style,
			Child: fmt.Sprintf("%s%d. %s", prefix, index+1, item.Label),
		})
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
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
		CtrlCExit:  true,
		Debug:      true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "fatal-error-example:", err)
		os.Exit(1)
	}
	defer render.Close()

	if err := render.Render(NewApp()); err != nil {
		// The report has printed to stdout and the terminal is restored by the
		// time Render returns the error. Print the one-line error on stderr so
		// an exit status still carries the cause.
		fmt.Fprintln(os.Stderr, "fatal-error-example:", err)
		os.Exit(1)
	}
}
