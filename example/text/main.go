// Command text is the smallest ranch application that shows cell differential
// rendering: one line of text that swaps between two sentences every two seconds. The
// engine repaints only the cells whose characters changed, so the words the sentences
// share are never written again. That is what keeps a selection over those words alive:
// select "I love" with --mouse and it stays highlighted while the end of the line
// changes.
//
// The default is inline drawing, which keeps the shell history above the line. Run it
// with --alt to draw on the alternate screen buffer instead.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/bluespada/ranch"
)

// swap is how long each sentence stays on screen.
const swap = 2 * time.Second

// sentences alternate forever.
var sentences = [...]string{"I love Go", "I love Rust"}

// AppState is the application state. Embedding ranch.State turns it into an actor:
// mutations are queued and applied on the render goroutine before each frame.
type AppState struct {
	ranch.State
	Sentence int
}

// App is the application component.
type App struct {
	ranch.Element
	State AppState
	done  chan struct{}
}

// NewApp returns the application.
func NewApp() *App {
	return &App{done: make(chan struct{})}
}

// OnMount starts the goroutine that swaps the sentence. It runs before the first frame.
func (app *App) OnMount() {
	go func() {
		for {
			select {
			case <-time.After(swap):
			case <-app.done:
				return
			}
			app.State.Update(func() {
				app.State.Sentence = (app.State.Sentence + 1) % len(sentences)
			})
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

// Render implements ranch.Component. Every frame is one Text, so the frame differs from
// the previous one in the cells of the changed word alone.
func (app *App) Render() ranch.Element {
	return ranch.Text{Child: sentences[ranch.UseState(&app.State.Sentence)]}
}

func main() {
	alt := flag.Bool("alt", false, "draw on the alternate screen buffer instead of inline")
	mouse := flag.Bool("mouse", false, "select text inside the application instead of in the terminal")
	flag.Parse()

	mode := ranch.InlineRenderer
	if *alt {
		mode = ranch.AltRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode:   mode,
		MaxFPS:       30,
		CtrlCExit:    true,
		Mouse:        *mouse,
		CopyOnSelect: *mouse,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "text:", err)
		os.Exit(1)
	}
	defer render.Close()

	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "text:", err)
		os.Exit(1)
	}
}
