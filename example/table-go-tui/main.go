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
	"github.com/bluespada/ranch/pkg/element"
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
		BestFor:   "none - use bubbletea instead",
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

// AppState is the component state.
type AppState struct {
	Cursor  int
	Variant ranch.TableVariant
}

// App is the application component.
type App struct {
	Store *ranch.Store[AppState]
	Mouse bool
}

// NewApp returns the application with the top rated row selected.
func NewApp() *App {
	return &App{Store: ranch.NewStore(AppState{})}
}

// move shifts the selected row, wrapping at both ends.
func (app *App) move(delta int) {
	app.Store.Update(func(state *AppState) {
		count := len(options)
		state.Cursor = (state.Cursor + delta + count) % count
	})
}

// cycleVariant moves to the next table border variant.
func (app *App) cycleVariant() {
	app.Store.Update(func(state *AppState) {
		switch state.Variant {
		case ranch.TableVariantNone:
			state.Variant = ranch.TableVariantHorizontal
		case ranch.TableVariantHorizontal:
			state.Variant = ranch.TableVariantGrid
		default:
			state.Variant = ranch.TableVariantNone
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
	app.Store.Update(func(state *AppState) {
		if index < 0 || index >= len(options) {
			return
		}
		state.Cursor = index
	})
}

// OnKey implements ranch.KeyHandler.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyUp, ranch.KeyK:
		app.move(-1)
	case ranch.KeyDown, ranch.KeyJ:
		app.move(1)
	case ranch.KeySpace:
		app.cycleVariant()
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	cursor := ranch.Use(app.Store, func(state *AppState) int { return state.Cursor })
	variant := ranch.Use(app.Store, func(state *AppState) ranch.TableVariant { return state.Variant })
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
			Padding: ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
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
				Columns: []element.Column[Option]{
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
		ScreenMode:   mode,
		MaxFPS:       30,
		DisableMouse: !*mouse,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "table-go-tui:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()

	app := NewApp()
	app.Mouse = *mouse
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "table-go-tui:", err)
		os.Exit(1)
	}
}
