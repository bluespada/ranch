// Command todos is a small task-list example. It draws a task list: a background
// ticker updates a session clock, i enters insert mode for the input, tab or esc
// leaves it, keys move and toggle tasks, and with --mouse a click toggles a row
// while a drag copies the selection through OnSelect.
//
// The default is inline drawing, which keeps the shell history above the frame.
// Run it with --alt to draw on the alternate screen buffer instead.
package main

import (
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"math"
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
	Scroll  int
}

// App is the application component.
type App struct {
	ranch.StateSet
	State AppState
	// Mouse reports whether the example asked for pointer events, which changes
	// the hint and enables clicks and selection.
	Mouse bool
	// Out receives raw terminal sequences such as the OSC 52 clipboard write. It
	// matches Options.Out so a redirected output stream carries them too.
	Out  io.Writer
	done chan struct{}
	// visible is the number of task rows that fit on screen, refreshed during
	// Render so a key or wheel handler can clamp the scroll offset.
	visible int
	// scrollMotion is the animated scroll offset, written by UseMotion during
	// Render.
	scrollMotion float64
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

// move moves the cursor, wrapping at both ends, and keeps it inside the scroll
// window.
func (app *App) move(delta int) {
	app.State.Update(func() {
		count := len(app.State.Tasks)
		if count == 0 {
			return
		}
		app.State.Cursor = (app.State.Cursor + delta + count) % count
		app.syncScroll(&app.State)
	})
}

// syncScroll clamps the scroll offset and moves it so the cursor stays visible.
func (app *App) syncScroll(state *AppState) {
	visible := max(app.visible, 1)
	if state.Cursor < state.Scroll {
		state.Scroll = state.Cursor
	}
	if state.Cursor >= state.Scroll+visible {
		state.Scroll = state.Cursor - visible + 1
	}
	state.Scroll = min(max(state.Scroll, 0), max(len(state.Tasks)-visible, 0))
}

// scrollBy moves the scroll window by delta rows, positive down. It also keeps
// the cursor inside the window.
func (app *App) scrollBy(delta int) {
	app.State.Update(func() {
		visible := max(app.visible, 1)
		state := &app.State
		state.Scroll = min(max(state.Scroll+delta, 0), max(len(state.Tasks)-visible, 0))
		if state.Cursor < state.Scroll {
			state.Cursor = state.Scroll
		}
		if state.Cursor >= state.Scroll+visible {
			state.Cursor = state.Scroll + visible - 1
		}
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
		app.syncScroll(&app.State)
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
		app.syncScroll(&app.State)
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

// copySelection sends the drag selection to the terminal clipboard with OSC 52.
// Copying is the application's decision; ranch only reports the selected text.
func (app *App) copySelection(text string) {
	if text == "" {
		return
	}
	out := app.Out
	if out == nil {
		out = os.Stdout
	}
	fmt.Fprintf(out, "\x1b]52;c;%s\a", base64.StdEncoding.EncodeToString([]byte(text)))
}

// Keybinds implements ranch.KeyBinder. List navigation is ignored while the
// input owns focus, so key presses only edit the draft.
func (app *App) Keybinds() []ranch.Keybind {
	if app.State.Editing {
		return nil
	}
	return []ranch.Keybind{
		{Keys: []ranch.KeyCode{ranch.KeyUp, ranch.KeyK}, Handler: func() { app.move(-1) }},
		{Keys: []ranch.KeyCode{ranch.KeyDown, ranch.KeyJ}, Handler: func() { app.move(1) }},
		{Key: ranch.KeySpace, Handler: app.toggleCurrent},
		{Key: ranch.KeyEnter, Handler: app.enter},
		{Key: ranch.KeyI, Handler: app.startEditing},
		{Key: ranch.KeyTab, Handler: app.leaveEditing},
		{Key: ranch.KeyEsc, Handler: app.leaveEditing},
		{Keys: []ranch.KeyCode{ranch.KeyD, ranch.KeyDelete}, Handler: app.deleteCurrent},
		{Keys: []ranch.KeyCode{ranch.KeyQ, 'Q'}, Handler: ranch.Quit},
	}
}

// OnKeyPress handles enter, tab, and esc while the input owns focus. Other
// keys the input does not consume, such as up and down, do nothing.
func (app *App) OnKeyPress(key ranch.Key) {
	if !app.State.Editing {
		return
	}
	switch key.Code {
	case ranch.KeyEnter:
		app.enter()
	case ranch.KeyTab, ranch.KeyEsc:
		app.leaveEditing()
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
	scroll := ranch.UseState(&app.State.Scroll)
	window := ranch.TerminalSize()

	// The frame has 4 rows of chrome (border and padding), header, a bordered
	// input (3 rows), one gap between each pair of children, and the hint when
	// it is shown.
	hintShown := window.Height >= 13
	chrome := 10
	if hintShown {
		chrome = 12
	}
	visible := max(window.Height-chrome, 1)
	app.visible = visible
	viewHeight := min(max(len(tasks), 1), visible)
	animated := ranch.UseMotion(&app.scrollMotion, float64(scroll), ranch.Transition{
		Type:     ranch.TransitionTween,
		Duration: 100 * time.Millisecond,
		Ease:     ranch.EaseOut,
	})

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

	rows := make([]ranch.Element, 0, len(tasks))
	for i, task := range tasks {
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
			Style:    rowStyle,
			OnClick:  func() { app.toggle(index) },
			OnSelect: app.copySelection,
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
		ranch.Box{
			Style: ranch.BoxStyle{
				Border:  ranch.BorderOutline{Variant: ranch.BorderVariantRounded},
				Color:   ranch.ColorBrightBlack,
				Padding: ranch.StylePadding{Left: 1, Right: 1},
			},
			Children: []ranch.Element{
				ranch.Input{
					Style: ranch.InputStyle{
						Color:       ranch.ColorWhite,
						Placeholder: ranch.ColorBrightBlack,
						Cursor:      ranch.ColorBrightCyan,
					},
					Value:       draft,
					Placeholder: "new task",
					Focused:     editing,
					OnChange:    app.draftChanged,
					OnClick:     app.focusDraft,
				},
			},
		},
		ranch.ScrollView{
			Style: ranch.ScrollStyle{
				Height:     viewHeight,
				ShrinkWrap: true,
			},
			Offset:   int(math.Round(animated)),
			OnScroll: app.scrollBy,
			Child: ranch.Box{
				Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
				Children: rows,
			},
		},
	}
	if hintShown {
		hint := "i inserts, j/k move, space toggles, d deletes, q quits"
		if editing {
			hint = "enter adds, left/right move, tab or esc leaves insert mode"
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
	out := io.Writer(os.Stdout)
	render, err := ranch.New(ranch.Options{
		ScreenMode: mode,
		MaxFPS:     60,
		CtrlCExit:  true,
		Mouse:      *mouse,
		Out:        out,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "todos:", err)
		os.Exit(1)
	}
	defer render.Close()

	app := NewApp()
	app.Mouse = *mouse
	app.Out = out
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "todos:", err)
		os.Exit(1)
	}
}
