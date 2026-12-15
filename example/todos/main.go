// Command demo is the ranch example. It draws a small task list: a background
// ticker updates a session clock, i enters insert mode for the input, tab or esc
// leaves it, keys move and toggle tasks, and with --mouse a click toggles a row
// while a drag copies the selection through OnSelect.
//
// The default is inline drawing, which keeps the shell history above the frame.
// Run it with --alt to draw on the alternate screen buffer instead.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/bluespada/ranch"
)

// Task is one row of the list.
type Task struct {
	Label string
	Done  bool
}

// AppState is the application state. Embedding ranch.State turns it into an
// actor: mutations are queued and applied on the render goroutine before each
// frame.
type AppState struct {
	ranch.State
	Tasks   []Task
	Cursor  int
	Seconds int
	Draft   string
	Editing bool
}

// App is the application component.
type App struct {
	ranch.StateSet
	State AppState
	// Mouse reports whether the example asked for pointer events, which changes
	// the hint and enables clicks and selection.
	Mouse bool
	done  chan struct{}
	// scroll is the first visible task row. Render adjusts it so the cursor
	// stays inside the viewport.
	scroll int
}

// NewApp returns the application with its initial task list.
func NewApp() *App {
	app := &App{
		State: AppState{
			Tasks: []Task{
				{Label: "read the README"},
				{Label: "run the demo"},
				{Label: "build something small"},
				{Label: "ship it"},
			},
		},
		done: make(chan struct{}),
	}
	app.Use(&app.State)
	return app
}

// OnMount starts the clock that feeds the header once per second.
func (app *App) OnMount() {
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				app.State.Update(func() {
					app.State.Seconds++
				})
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

// move moves the cursor, wrapping at both ends.
func (app *App) move(delta int) {
	app.State.Update(func() {
		count := len(app.State.Tasks)
		if count == 0 {
			return
		}
		app.State.Cursor = (app.State.Cursor + delta + count) % count
	})
}

// toggle flips one task.
func (app *App) toggle(index int) {
	app.State.Update(func() {
		if index < 0 || index >= len(app.State.Tasks) {
			return
		}
		app.State.Tasks[index].Done = !app.State.Tasks[index].Done
	})
}

// toggleCurrent flips the task under the cursor.
func (app *App) toggleCurrent() {
	app.State.Update(func() {
		if len(app.State.Tasks) == 0 {
			return
		}
		app.State.Tasks[app.State.Cursor].Done = !app.State.Tasks[app.State.Cursor].Done
	})
}

// deleteCurrent removes the task under the cursor. It does nothing while the
// input is focused.
func (app *App) deleteCurrent() {
	app.State.Update(func() {
		if app.State.Editing || len(app.State.Tasks) == 0 {
			return
		}
		index := min(max(app.State.Cursor, 0), len(app.State.Tasks)-1)
		app.State.Tasks = append(app.State.Tasks[:index], app.State.Tasks[index+1:]...)
		if app.State.Cursor >= len(app.State.Tasks) && app.State.Cursor > 0 {
			app.State.Cursor--
		}
	})
}

// enter adds the draft while the input is focused, and toggles the selected task
// otherwise.
func (app *App) enter() {
	app.State.Update(func() {
		if !app.State.Editing {
			if len(app.State.Tasks) == 0 {
				return
			}
			app.State.Tasks[app.State.Cursor].Done = !app.State.Tasks[app.State.Cursor].Done
			return
		}
		label := strings.TrimSpace(app.State.Draft)
		if label == "" {
			return
		}
		app.State.Tasks = append(app.State.Tasks, Task{Label: label})
		app.State.Cursor = len(app.State.Tasks) - 1
		app.State.Draft = ""
	})
}

// startEditing gives the input focus, like entering insert mode.
func (app *App) startEditing() {
	app.State.Update(func() {
		app.State.Editing = true
	})
}

// leaveEditing returns focus to the task list.
func (app *App) leaveEditing() {
	app.State.Update(func() {
		app.State.Editing = false
	})
}

// draftChanged stores the controlled input value.
func (app *App) draftChanged(value string) {
	app.State.Update(func() {
		app.State.Draft = value
	})
}

// focusDraft gives the input focus on a click.
func (app *App) focusDraft() {
	app.startEditing()
}

// Keybinds implements ranch.KeyBinder.
func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Key: ranch.KeyUp, Handler: func() { app.move(-1) }},
		{Key: ranch.KeyK, Handler: func() { app.move(-1) }},
		{Key: ranch.KeyDown, Handler: func() { app.move(1) }},
		{Key: ranch.KeyJ, Handler: func() { app.move(1) }},
		{Key: ranch.KeySpace, Handler: app.toggleCurrent},
		{Key: ranch.KeyEnter, Handler: app.enter},
		{Key: ranch.KeyI, Handler: app.startEditing},
		{Key: ranch.KeyTab, Handler: app.leaveEditing},
		{Key: ranch.KeyEsc, Handler: app.leaveEditing},
		{Key: ranch.KeyD, Handler: app.deleteCurrent},
		{Key: ranch.KeyDelete, Handler: app.deleteCurrent},
	}
}

// Render implements ranch.Component. It shows the list, a session clock, and a
// hint that gets shorter when the window is narrow.
func (app *App) Render() ranch.Element {
	tasks := ranch.UseState(&app.State.Tasks)
	cursor := ranch.UseState(&app.State.Cursor)
	seconds := ranch.UseState(&app.State.Seconds)
	draft := ranch.UseState(&app.State.Draft)
	editing := ranch.UseState(&app.State.Editing)
	window := ranch.TerminalSize()

	header := []ranch.Element{
		ranch.Text{
			Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
			Child: "ranch tasks",
		},
	}
	if window.Width >= 40 {
		header = append(header, ranch.Text{
			Style: ranch.TextStyle{Dim: true},
			Child: fmt.Sprintf("up %02d:%02d", seconds/60, seconds%60),
		})
	}

	maxTasks := window.Height - 8
	if window.Height >= 9 {
		maxTasks = window.Height - 10
	}
	maxTasks = max(maxTasks, 1)
	if cursor < app.scroll {
		app.scroll = cursor
	}
	if cursor >= app.scroll+maxTasks {
		app.scroll = cursor - maxTasks + 1
	}
	if limit := len(tasks) - maxTasks; app.scroll > limit {
		app.scroll = limit
	}
	if app.scroll < 0 {
		app.scroll = 0
	}
	end := min(app.scroll+maxTasks, len(tasks))

	rows := make([]ranch.Element, 0, end-app.scroll)
	for i := app.scroll; i < end; i++ {
		task := tasks[i]
		index := i
		marker, style := "[ ]", ranch.TextStyle{Color: ranch.ColorBrightBlack}
		rowStyle := ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: 1}
		if task.Done {
			marker, style = "[x]", ranch.TextStyle{Color: ranch.ColorGreen, Dim: true, Strike: true}
		}
		if i == cursor {
			rowStyle.Background = ranch.ColorHex("#30343B")
			if !task.Done {
				style.Bold = true
			}
		}
		rows = append(rows, ranch.Box{
			Style:   rowStyle,
			OnClick: func() { app.toggle(index) },
			Children: []ranch.Element{
				ranch.Text{Style: style, Child: marker},
				ranch.Text{Style: style, Child: task.Label},
			},
		})
	}

	children := []ranch.Element{
		ranch.Box{
			Style:    ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: 2},
			Children: header,
		},
		ranch.Input{
			Style: ranch.InputStyle{
				Color:       ranch.ColorWhite,
				Background:  ranch.ColorHex("#1E232C"),
				Placeholder: ranch.ColorBrightBlack,
				Cursor:      ranch.ColorBrightCyan,
			},
			Value:       draft,
			Placeholder: "new task",
			Focused:     editing,
			OnChange:    app.draftChanged,
			OnClick:     app.focusDraft,
		},
		ranch.Box{
			Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
			Children: rows,
		},
	}
	if window.Height >= 9 {
		hint := "i inserts, j/k move, space toggles, d deletes, q quits"
		if editing {
			hint = "enter adds, tab or esc leaves insert mode"
		} else if app.Mouse && window.Width >= 60 {
			hint = "i inserts, j/k move, click a row, drag copies, d deletes, q quits"
		} else if app.Mouse {
			hint = "i inserts, j/k move, drag copies, d deletes, q quits"
		} else if window.Width >= 60 {
			hint = "i inserts, j/k move, d deletes, q quits (--mouse for clicks)"
		}
		children = append(children, ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: hint})
	}

	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
			Color:   ranch.ColorBrightBlack,
		},
		Children: children,
	}
}

func main() {
	alt := flag.Bool("alt", false, "draw on the alternate screen buffer")
	mouse := flag.Bool("mouse", false, "enable clicks and app-owned selection")
	flag.Parse()

	mode := ranch.InlineRenderer
	if *alt {
		mode = ranch.AltRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode: mode,
		MaxFPS:     60,
		CtrlCExit:  true,
		Mouse:      *mouse,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
	defer render.Close()

	app := NewApp()
	app.Mouse = *mouse
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}
