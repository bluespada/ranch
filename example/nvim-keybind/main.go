// Command nvim-keybind is a small text editor with line numbers, a modal
// cursor, and h/j/k/l movement. Normal mode moves with h/j/k/l, i or a enters
// insert mode, Esc returns to normal mode, and Esc in normal mode quits.
// Ctrl+Space toggles between the painted cursor cell and the terminal's native
// cursor.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/bluespada/ranch"
)

const (
	modeNormal = "NORMAL"
	modeInsert = "INSERT"
)

// State is the application state.
type State struct {
	Value  string
	Cursor ranch.InputCursor
	Mode   string
	Native bool
}

// App is the application component.
type App struct {
	Store  *ranch.Store[State]
	cursor ranch.InputCursor
	mode   string
}

// NewApp returns the editor with a few sample lines in normal mode.
func NewApp() *App {
	state := State{
		Value: "func main() {\n    println(\"hello\")\n    println(\"ranch\")\n}\n",
		Mode:  modeNormal,
	}
	return &App{
		Store:  ranch.NewStore(state),
		cursor: state.Cursor,
		mode:   state.Mode,
	}
}

func (app *App) setMode(mode string) {
	app.mode = mode
	app.Store.Update(func(s *State) { s.Mode = mode })
}

// OnKey implements ranch.KeyHandler. The focused input handles printable keys
// first, so normal-mode keys are consumed by cursorKey.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease {
		return false
	}
	if key.Mods == ranch.ModCtrl && key.Code == ranch.KeySpace {
		app.Store.Update(func(s *State) { s.Native = !s.Native })
		return true
	}
	if key.Code == ranch.KeyEsc {
		ranch.Quit()
		return true
	}
	return false
}

// cursorKey implements the editor keybinds. It runs only for a controlled
// cursor, so the app owns the caret and Input.CursorNative follows it.
func (app *App) cursorKey(key ranch.Key, x, y int) (int, int, error) {
	if key.Mods&ranch.ModCtrl != 0 {
		return 0, 0, errors.New("leave Ctrl combinations to the application")
	}
	if app.mode == modeInsert {
		if key.Code == ranch.KeyEsc {
			app.setMode(modeNormal)
			return x, y, nil
		}
		return 0, 0, errors.New("let the input edit")
	}
	switch key.Code {
	case 'h':
		return x - 1, y, nil
	case 'l':
		return x + 1, y, nil
	case 'j':
		return x, y + 1, nil
	case 'k':
		return x, y - 1, nil
	case '0':
		return 0, y, nil
	case '$':
		return 1 << 20, y, nil
	case 'i':
		app.setMode(modeInsert)
		return x, y, nil
	case 'a':
		app.setMode(modeInsert)
		return x + 1, y, nil
	case 'q':
		ranch.Quit()
		return x, y, nil
	case ranch.KeyEsc:
		return 0, 0, errors.New("leave Esc to the application")
	}
	return x, y, nil
}

// visibleLines reports the line number gutter text, the first visible line
// index, and the editor height. It mirrors Input's multi-line scroll window.
func visibleLines(value string, cursor ranch.InputCursor, maxLine int) (string, int, int) {
	lines := strings.Split(value, "\n")
	total := len(lines)
	height := max(min(total, maxLine), 1)
	top := 0
	if total > height {
		top = min(max(cursor.Y-height+1, 0), total-height)
	}
	digits := len(strconv.Itoa(total))
	var b strings.Builder
	for i := top; i < top+height; i++ {
		if i > top {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%*d", digits, i+1)
	}
	return b.String(), top, height
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	state := ranch.Use(app.Store, func(s *State) State { return *s })
	size := ranch.TerminalSize()
	width := size.Width
	if width <= 0 {
		width = 80
	}
	width = max(min(width, 80), 30)
	maxLine := max(size.Height-8, 3)
	gutter, _, _ := visibleLines(state.Value, state.Cursor, maxLine)

	cursor := "painted cell"
	if state.Native {
		cursor = "native terminal cursor"
	}
	status := fmt.Sprintf("%s  ln %d, col %d  cursor: %s",
		state.Mode, state.Cursor.Y+1, state.Cursor.X+1, cursor)

	return ranch.Box{
		Style: ranch.BoxStyle{
			Width:   width,
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.Padding{Left: 1, Right: 1},
			Border:  ranch.BorderOutline{},
		},
		Children: []ranch.Element{
			ranch.Text{Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan}, Child: "nvim-keybind"},
			ranch.Box{
				Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: 1},
				Children: []ranch.Element{
					ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: gutter},
					ranch.Input{
						Value:    state.Value,
						Focused:  true,
						Cursor:   &app.cursor,
						OnChange: func(value string) { app.Store.Update(func(s *State) { s.Value = value }) },
						OnCursorChange: func(cursor ranch.InputCursor) {
							app.Store.Update(func(s *State) { s.Cursor = cursor })
						},
						Style: ranch.InputStyle{
							InputType:     ranch.InputTypeMultiLine,
							MaxLine:       maxLine,
							CursorNative:  state.Native,
							Color:         ranch.ColorBrightWhite,
							CurPosHandler: app.cursorKey,
						},
					},
				},
			},
			ranch.Separator{},
			ranch.Text{Child: status},
			ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "h/j/k/l move  i insert  Esc normal/quit  Ctrl+Space cursor"},
		},
	}
}

func main() {
	render, err := ranch.New(ranch.Options{ScreenMode: ranch.AltRenderer, MaxFPS: 30})
	if err != nil {
		fmt.Fprintln(os.Stderr, "nvim-keybind:", err)
		os.Exit(1)
	}
	defer render.Close()

	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "nvim-keybind:", err)
		os.Exit(1)
	}
}
