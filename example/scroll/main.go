// Command scroll shows 100 rows through a 10-row window. Keys and the wheel
// move the same store value.
//
// j/k scroll, PgUp/PgDn page, Home/End jump, b cycles bar style, and q quits.
// Pass --mouse for the wheel and clickable bar.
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

// AppState is the component state. ScrollBar is the bar style the view draws,
// cycled by the b key.
type AppState struct {
	ScrollBar ranch.ScrollBarStyle
}

// App is the application component.
type App struct {
	Store  *ranch.Store[AppState]
	Offset *ranch.Store[int]
	items  []string
	rows   []ranch.Element
}

// NewApp returns the application with a numbered row list.
func NewApp() *App {
	app := &App{
		Store:  ranch.NewStore(AppState{ScrollBar: ranch.ScrollBarThin}),
		Offset: ranch.NewStore(0),
		items:  make([]string, itemCount),
	}
	app.rows = make([]ranch.Element, itemCount)
	for i := range app.items {
		app.items[i] = fmt.Sprintf("row %03d", i+1)
		app.rows[i] = ranch.Text{Child: app.items[i]}
	}
	return app
}

// maxOffset reports the last offset that still fills the window.
func (app *App) maxOffset() int {
	return max(len(app.items)-visibleRows, 0)
}

// scroll moves the offset by delta rows, clamped to the content.
func (app *App) scroll(delta int) {
	app.Offset.Update(func(offset *int) {
		*offset = min(max(*offset+delta, 0), app.maxOffset())
	})
}

// jump sets the offset directly from Home or End.
func (app *App) jump(offset int) {
	app.Offset.Update(func(current *int) {
		*current = min(max(offset, 0), app.maxOffset())
	})
}

// cycleScrollBar advances the scrollbar style to the next variant, wrapping
// after ScrollBarRail.
func (app *App) cycleScrollBar() {
	app.Store.Update(func(state *AppState) {
		state.ScrollBar++
		if state.ScrollBar > ranch.ScrollBarRail {
			state.ScrollBar = ranch.ScrollBarNone
		}
	})
}

// barName reports the label of a scrollbar style for the header line.
func barName(bar ranch.ScrollBarStyle) string {
	switch bar {
	case ranch.ScrollBarThin:
		return "thin"
	case ranch.ScrollBarBox:
		return "box"
	case ranch.ScrollBarRail:
		return "rail"
	default:
		return "none"
	}
}

// OnKey implements ranch.KeyHandler.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyUp, ranch.KeyK:
		app.scroll(-1)
	case ranch.KeyDown, ranch.KeyJ:
		app.scroll(1)
	case ranch.KeyPgUp:
		app.scroll(-visibleRows)
	case ranch.KeyPgDown:
		app.scroll(visibleRows)
	case ranch.KeyHome:
		app.jump(0)
	case ranch.KeyEnd:
		app.jump(app.maxOffset())
	case ranch.KeyB:
		app.cycleScrollBar()
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	offset := ranch.Use(app.Offset, func(value *int) int { return *value })
	offset = min(max(offset, 0), app.maxOffset())
	bar := ranch.Use(app.Store, func(state *AppState) ranch.ScrollBarStyle { return state.ScrollBar })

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
				Child: fmt.Sprintf("rows %d-%d of %d · bar %s", offset+1, last, len(app.items), barName(bar)),
			},
		},
	}

	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
			Color:   ranch.ColorBrightBlack,
		},
		Children: []ranch.Element{
			header,
			ranch.ScrollView{
				Style: ranch.ScrollStyle{
					Height:         visibleRows,
					ScrollBar:      bar,
					ScrollBarColor: ranch.ColorBrightCyan,
				},
				Offset: app.Offset,
				Child: ranch.Box{
					Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
					Children: app.rows,
				},
			},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "j/k or arrows scroll · PgUp/PgDn page · Home/End jump · b bar style · q quits (--mouse for wheel)",
			},
		},
	}
}

func main() {
	mouse := flag.Bool("mouse", false, "enable wheel scrolling")
	flag.Parse()

	render, err := ranch.New(ranch.Options{
		ScreenMode:   ranch.InlineRenderer,
		MaxFPS:       30,
		DisableMouse: !*mouse,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "scroll:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()

	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "scroll:", err)
		os.Exit(1)
	}
}
