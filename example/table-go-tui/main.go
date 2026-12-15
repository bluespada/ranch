// Command table-go-tui is a ranch Table example. It lists Go terminal UI
// options with a star rating from experience, ranks Bubble Tea first, and roasts
// ranch at the bottom.
//
// Press up/down or j/k to move, space to cycle the table border variant, and q,
// Q, or Esc to quit. Run with --mouse to select a row by clicking it, and --alt
// to draw on the alternate screen.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/bluespada/ranch"
)

// Option is one row of the comparison table.
type Option struct {
	Name      string
	Focus     string
	Rendering string
	BestFor   string
	Rating    int
}

// options holds the rows, best rated first and ranch last.
var options = []Option{
	{
		Name:      "Bubble Tea",
		Focus:     "Elm architecture, commands",
		Rendering: "alternate or inline",
		BestFor:   "everything, honestly",
		Rating:    5,
	},
	{
		Name:      "tview",
		Focus:     "widgets, forms, layouts",
		Rendering: "alternate",
		BestFor:   "fast form-heavy layouts",
		Rating:    4,
	},
	{
		Name:      "tcell",
		Focus:     "cell buffer primitives",
		Rendering: "alternate",
		BestFor:   "low-level terminal control",
		Rating:    4,
	},
	{
		Name:      "termui",
		Focus:     "charts and gauges",
		Rendering: "alternate",
		BestFor:   "terminal dashboards",
		Rating:    3,
	},
	{
		Name:      "gocui",
		Focus:     "views and keybindings",
		Rendering: "alternate",
		BestFor:   "small focused tools",
		Rating:    3,
	},
	{
		Name:      "ranch",
		Focus:     "cell-buffer diff, hooks, frame skipping, regret",
		Rendering: "inline and alternate",
		BestFor:   "none - use bubbletea instead :v",
		Rating:    1,
	},
}

// stars renders a 1 to 5 rating as filled and empty stars.
func stars(rating int) string {
	rating = min(max(rating, 0), 5)
	return strings.Repeat("★", rating) + strings.Repeat("☆", 5-rating)
}

// ratingColor picks a color for a rating.
func ratingColor(rating int) ranch.Color {
	switch {
	case rating >= 5:
		return ranch.ColorGreen
	case rating == 4:
		return ranch.ColorBrightCyan
	case rating == 3:
		return ranch.ColorYellow
	default:
		return ranch.ColorRed
	}
}

// AppState is the component state. Embedding ranch.State turns it into an
// actor: mutations are queued and applied on the render goroutine before each
// frame.
type AppState struct {
	ranch.State
	Cursor  int
	Variant ranch.TableVariant
}

// App is the application component.
type App struct {
	ranch.StateSet
	State AppState
	Mouse bool
}

// NewApp returns the application with the top rated row selected.
func NewApp() *App {
	app := &App{}
	app.Use(&app.State)
	return app
}

// ApplyStateUpdates applies the mutations the state actor queued.
func (app *App) ApplyStateUpdates() {
	app.State.Apply()
}

// move shifts the selected row, wrapping at both ends.
func (app *App) move(delta int) {
	app.State.Update(func() {
		count := len(options)
		app.State.Cursor = (app.State.Cursor + delta + count) % count
	})
}

// cycleVariant moves to the next table border variant.
func (app *App) cycleVariant() {
	app.State.Update(func() {
		switch app.State.Variant {
		case ranch.TableVariantNone:
			app.State.Variant = ranch.TableVariantHorizontal
		case ranch.TableVariantHorizontal:
			app.State.Variant = ranch.TableVariantGrid
		default:
			app.State.Variant = ranch.TableVariantNone
		}
	})
}

// variantName labels the current border variant in the header.
func variantName(variant ranch.TableVariant) string {
	switch variant {
	case ranch.TableVariantHorizontal:
		return "horizontal"
	case ranch.TableVariantGrid:
		return "grid"
	default:
		return "none"
	}
}

// selectRow selects a row clicked by the pointer.
func (app *App) selectRow(index int) {
	app.State.Update(func() {
		if index < 0 || index >= len(options) {
			return
		}
		app.State.Cursor = index
	})
}

// Keybinds implements ranch.KeyBinder.
func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Key: ranch.KeyUp, Handler: func() { app.move(-1) }},
		{Key: ranch.KeyK, Handler: func() { app.move(-1) }},
		{Key: ranch.KeyDown, Handler: func() { app.move(1) }},
		{Key: ranch.KeyJ, Handler: func() { app.move(1) }},
		{Key: ranch.KeySpace, Handler: app.cycleVariant},
		{Keys: []ranch.KeyCode{ranch.KeyQ, 'Q', ranch.KeyEsc}, Handler: ranch.Quit},
	}
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	cursor := ranch.UseState(&app.State.Cursor)
	variant := ranch.UseState(&app.State.Variant)
	if cursor < 0 || cursor >= len(options) {
		cursor = 0
	}
	selected := options[cursor]

	accent := ranch.ColorBrightCyan
	hint := "up/down or j/k moves, space border, q quits (--mouse to click)"
	if app.Mouse {
		hint = "click a row, up/down moves, space border, q quits"
	}

	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderNone{},
		},
		Children: []ranch.Element{
			ranch.Box{
				Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: 2},
				Children: []ranch.Element{
					ranch.Text{
						Style: ranch.TextStyle{Bold: true, Color: accent},
						Child: "Go TUI options",
					},
					ranch.Text{
						Style: ranch.TextStyle{Dim: true},
						Child: fmt.Sprintf("selected: %s  border: %s", selected.Name, variantName(variant)),
					},
				},
			},
			ranch.Table[Option]{
				Columns: []ranch.Column[Option]{
					{
						Title: "OPTION",
						Width: 12,
						Cell: func(option Option, _ int) ranch.Element {
							style := ranch.TextStyle{}
							if option.Name == "ranch" {
								style.Color = ranch.ColorRed
							}
							if option.Name == "Bubble Tea" {
								style.Bold = true
								style.Color = accent
							}
							return ranch.Text{Style: style, Child: option.Name}
						},
					},
					{
						Title: "RATING",
						Width: 6,
						Cell: func(option Option, _ int) ranch.Element {
							return ranch.Text{
								Style: ranch.TextStyle{Color: ratingColor(option.Rating)},
								Child: stars(option.Rating),
							}
						},
					},
					{
						Title: "FOCUS",
						Width: 38,
						Cell: func(option Option, _ int) ranch.Element {
							return ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: option.Focus}
						},
					},
					{
						Title: "RENDERING",
						Width: 20,
						Cell: func(option Option, _ int) ranch.Element {
							return ranch.Text{Child: option.Rendering}
						},
					},
					{
						Title: "BEST FOR",
						Width: 30,
						Cell: func(option Option, _ int) ranch.Element {
							style := ranch.TextStyle{}
							if option.Name == "ranch" {
								style.Color = ranch.ColorRed
							}
							return ranch.Text{Style: style, Child: option.BestFor}
						},
					},
				},
				Rows:     options,
				Selected: cursor,
				OnSelect: app.selectRow,
				Footer: []ranch.Element{
					ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: fmt.Sprintf("%d options", len(options))},
					nil,
					ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "ratings are opinions"},
				},
				Style: ranch.TableStyle{
					Variant:            variant,
					Responsive:         true,
					HeaderBold:         true,
					HeaderColor:        ranch.ColorBrightBlack,
					SelectedColor:      ranch.ColorBrightWhite,
					SelectedBackground: ranch.ColorHex("#30343B"),
					FooterColor:        ranch.ColorBrightBlack,
					SeparatorColor:     ranch.ColorBrightBlack,
					BorderColor:        ranch.ColorBrightBlack,
				},
			},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: hint,
			},
		},
	}
}

func main() {
	alt := flag.Bool("alt", false, "draw on the alternate screen buffer")
	mouse := flag.Bool("mouse", false, "enable clicking a row")
	flag.Parse()

	mode := ranch.InlineRenderer
	if *alt {
		mode = ranch.AltRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode: mode,
		MaxFPS:     30,
		CtrlCExit:  true,
		Mouse:      *mouse,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "table-go-tui:", err)
		os.Exit(1)
	}
	defer render.Close()

	app := NewApp()
	app.Mouse = *mouse
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "table-go-tui:", err)
		os.Exit(1)
	}
}
