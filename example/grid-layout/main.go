// Command grid-layout is a small Box layout example. It builds a responsive grid
// from nested rows and columns: the root stacks a header, the grid, and a hint,
// and each grid row splits its cards across the width.
//
// Resize the terminal to change the column count. Press q, Q, or Esc to quit.
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// card is one panel in the grid.
type card struct {
	title string
	body  string
	color ranch.Color
}

// cards fill the grid. Six cards divide evenly across one, two, or three columns.
var cards = []card{
	{title: "Rows", body: "StyleFlexRow places children left to right.", color: ranch.ColorBrightCyan},
	{title: "Columns", body: "StyleFlexCol stacks children top to bottom.", color: ranch.ColorGreen},
	{title: "Gap", body: "Gap keeps empty cells between children.", color: ranch.ColorYellow},
	{title: "Padding", body: "Padding sits inside the card.", color: ranch.ColorMagenta},
	{title: "Sizing", body: "Width and Height fix an outer size.", color: ranch.ColorBlue},
	{title: "Alignment", body: "Align places children across the other axis.", color: ranch.ColorRed},
}

// App holds the fixed title in a store. Render reads it through ranch.Use so
// the frame records a dependency that stays unchanged while the terminal is
// idle.
type App struct {
	Store *ranch.Store[string]
}

// cardBackground is the card fill shared by every grid card.
var cardBackground = ranch.ColorHex("#1E232C")

// columns reports how many cards fit on one row.
func columns(width int) int {
	switch {
	case width >= 72:
		return 3
	case width >= 42:
		return 2
	default:
		return 1
	}
}

// OnKey implements ranch.KeyHandler. Ctrl+C exits by default; this app also
// binds q, Q, and Esc so the documented keys quit.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
		return true
	}
	return false
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	title := ranch.Use(app.Store, func(value *string) string { return *value })
	window := ranch.TerminalSize()
	count := columns(window.Width)

	// The root spends one cell of padding on each side and one gap between each
	// pair of columns.
	const horizontalPadding = 2
	const gap = 1
	available := max(window.Width-horizontalPadding-(count-1)*gap, count)
	cardWidth := max(available/count, 10)
	const cardHeight = 5

	rows := make([]ranch.Element, 0, len(cards)/count+1)
	for start := 0; start < len(cards); start += count {
		children := make([]ranch.Element, 0, count)
		for i := 0; i < count && start+i < len(cards); i++ {
			item := cards[start+i]
			children = append(children, ranch.Box{
				Style: ranch.BoxStyle{
					Width:      cardWidth,
					Height:     cardHeight,
					Padding:    ranch.Padding{Left: 1, Right: 1},
					Background: cardBackground,
					Color:      item.color,
				},
				Children: []ranch.Element{
					ranch.Text{
						Style: ranch.TextStyle{Bold: true, Color: item.color},
						Child: item.title,
					},
					ranch.Text{
						Style: ranch.TextStyle{Dim: true},
						Child: item.body,
					},
				},
			})
		}
		rows = append(rows, ranch.Box{
			Style:    ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: gap},
			Children: children,
		})
	}

	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.Padding{Top: 1, Bottom: 1, Left: 1, Right: 1},
		},
		Children: []ranch.Element{
			ranch.Box{
				Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Justify: ranch.JustifySpaceBetween},
				Children: []ranch.Element{
					ranch.Text{
						Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
						Child: title,
					},
					ranch.Text{
						Style: ranch.TextStyle{Dim: true},
						Child: fmt.Sprintf("%d columns", count),
					},
				},
			},
			ranch.Box{
				Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Gap: gap},
				Children: rows,
			},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "resize the terminal to change columns · q, Q or Esc quits",
			},
		},
	}
}

func main() {
	render, err := ranch.New(ranch.Options{
		ScreenMode: ranch.InlineRenderer,
		MaxFPS:     30,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "grid-layout:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()

	app := &App{Store: ranch.NewStore("ranch grid layout")}
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "grid-layout:", err)
		os.Exit(1)
	}
}
