// Command todos is a task-list example with a session clock and editable input.
// i inserts, tab or esc leaves the input, and j/k move. With --mouse, clicks
// toggle rows and drags copy the selection.
//
// It draws inline by default. Pass --alt for the alternate screen.
package main

import (
	"context"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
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

// State is the application state. Update mutates it under the store lock and
// wakes the frame loop.
type State struct {
	Tasks   []Task
	Cursor  int
	Seconds int
	Draft   string
	Editing bool
}

// App is the application component.
type App struct {
	Store *ranch.Store[State]
	// Scroll is the task list's scroll offset. ScrollView reads and clamps it,
	// and the list keys write it to keep the cursor visible.
	Scroll *ranch.Store[int]
	// Mouse reports whether the example asked for pointer events, which changes
	// the hint and enables clicks and selection.
	Mouse bool
	// Out receives raw terminal sequences such as the OSC 52 clipboard write. It
	// matches Options.Out so a redirected output stream carries them too.
	Out    io.Writer
	ctx    context.Context
	cancel context.CancelFunc
	// visible is the number of task rows that fit on screen, refreshed during
	// Render so a key handler can clamp the scroll offset.
	visible int
}

// NewApp returns the application with its initial task list.
func NewApp() *App {
	return &App{
		Store: ranch.NewStore(State{
			Tasks: []Task{
				{Label: "read the README"},
				{Label: "run the demo"},
				{Label: "build something small"},
				{Label: "ship it"},
			},
		}),
		Scroll: ranch.NewStore(0),
	}
}

// OnMount starts the clock that feeds the header once per second.
func (app *App) OnMount() {
	app.ctx, app.cancel = context.WithCancel(context.Background())
	ranch.Go(func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				app.Store.Update(func(s *State) {
					s.Seconds++
				})
			case <-app.ctx.Done():
				return
			}
		}
	})
}

// OnUnmount stops the goroutine started in OnMount.
func (app *App) OnUnmount() {
	if app.cancel != nil {
		app.cancel()
	}
}

// syncScroll clamps the scroll offset and moves it so the cursor stays visible.
func (app *App) syncScroll(s *State) {
	visible := max(app.visible, 1)
	offset := app.Scroll.Get()
	if s.Cursor < offset {
		offset = s.Cursor
	}
	if s.Cursor >= offset+visible {
		offset = s.Cursor - visible + 1
	}
	offset = min(max(offset, 0), max(len(s.Tasks)-visible, 0))
	if offset != app.Scroll.Get() {
		app.Scroll.Set(offset)
	}
}

// move moves the cursor, wrapping at both ends, and keeps it inside the scroll
// window.
func (app *App) move(delta int) {
	app.Store.Update(func(s *State) {
		count := len(s.Tasks)
		if count == 0 {
			return
		}
		s.Cursor = (s.Cursor + delta + count) % count
		app.syncScroll(s)
	})
}

// toggle flips one task.
func (app *App) toggle(index int) {
	app.Store.Update(func(s *State) {
		if index < 0 || index >= len(s.Tasks) {
			return
		}
		s.Tasks[index].Done = !s.Tasks[index].Done
	})
}

// toggleCurrent flips the task under the cursor.
func (app *App) toggleCurrent() {
	app.Store.Update(func(s *State) {
		if len(s.Tasks) == 0 {
			return
		}
		s.Tasks[s.Cursor].Done = !s.Tasks[s.Cursor].Done
	})
}

// deleteCurrent removes the task under the cursor. It does nothing while the
// input is focused.
func (app *App) deleteCurrent() {
	app.Store.Update(func(s *State) {
		if s.Editing || len(s.Tasks) == 0 {
			return
		}
		index := min(max(s.Cursor, 0), len(s.Tasks)-1)
		s.Tasks = append(s.Tasks[:index], s.Tasks[index+1:]...)
		if s.Cursor >= len(s.Tasks) && s.Cursor > 0 {
			s.Cursor--
		}
		app.syncScroll(s)
	})
}

// enter adds the draft while the input is focused, and toggles the selected task
// otherwise.
func (app *App) enter() {
	app.Store.Update(func(s *State) {
		if !s.Editing {
			if len(s.Tasks) == 0 {
				return
			}
			s.Tasks[s.Cursor].Done = !s.Tasks[s.Cursor].Done
			return
		}
		label := strings.TrimSpace(s.Draft)
		if label == "" {
			return
		}
		s.Tasks = append(s.Tasks, Task{Label: label})
		s.Cursor = len(s.Tasks) - 1
		s.Draft = ""
		app.syncScroll(s)
	})
}

// startEditing gives the input focus, like entering insert mode.
func (app *App) startEditing() {
	app.Store.Update(func(s *State) {
		s.Editing = true
	})
}

// leaveEditing returns focus to the task list.
func (app *App) leaveEditing() {
	app.Store.Update(func(s *State) {
		s.Editing = false
	})
}

// draftChanged stores the controlled input value.
func (app *App) draftChanged(value string) {
	app.Store.Update(func(s *State) {
		s.Draft = value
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
	_, _ = fmt.Fprintf(out, "\x1b]52;c;%s\x07", base64.StdEncoding.EncodeToString([]byte(text)))
}

// OnKey implements ranch.KeyHandler.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	if app.Store.Get().Editing {
		switch key.Code {
		case ranch.KeyEnter:
			app.enter()
		case ranch.KeyTab, ranch.KeyEsc:
			app.leaveEditing()
		default:
			return false
		}
		return true
	}
	switch key.Code {
	case ranch.KeyUp, ranch.KeyK:
		app.move(-1)
	case ranch.KeyDown, ranch.KeyJ:
		app.move(1)
	case ranch.KeySpace:
		app.toggleCurrent()
	case ranch.KeyEnter:
		app.enter()
	case ranch.KeyI:
		app.startEditing()
	case ranch.KeyTab, ranch.KeyEsc:
		app.leaveEditing()
	case ranch.KeyD, ranch.KeyDelete:
		app.deleteCurrent()
	case ranch.KeyQ, 'Q':
		ranch.Quit()
	default:
		return false
	}
	return true
}

// Render implements ranch.Component. It shows the list, a session clock, and a
// hint that gets shorter when the window is narrow.
func (app *App) Render() ranch.Element {
	tasks := ranch.Use(app.Store, func(s *State) []Task { return s.Tasks })
	cursor := ranch.Use(app.Store, func(s *State) int { return s.Cursor })
	seconds := ranch.Use(app.Store, func(s *State) int { return s.Seconds })
	draft := ranch.Use(app.Store, func(s *State) string { return s.Draft })
	editing := ranch.Use(app.Store, func(s *State) bool { return s.Editing })
	window := ranch.TerminalSize()

	// Chrome and gaps consume rows before the task list.
	hintShown := window.Height >= 13
	chrome := 10
	if hintShown {
		chrome = 12
	}
	visible := max(window.Height-chrome, 1)
	app.visible = visible
	viewHeight := min(max(len(tasks), 1), visible)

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
				Padding: ranch.Padding{Left: 1, Right: 1},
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
			Offset: app.Scroll,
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
			Padding: ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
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
		ScreenMode:   mode,
		MaxFPS:       60,
		DisableMouse: !*mouse,
		Out:          out,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "todos:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()

	app := NewApp()
	app.Mouse = *mouse
	app.Out = out
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "todos:", err)
		os.Exit(1)
	}
}
