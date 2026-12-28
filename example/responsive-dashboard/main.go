// Command responsive-dashboard switches between a two-column layout and a
// stacked layout with LayoutBuilder and Constraints.
//
// Resize the terminal to see the layout change, and press q, Q, or Esc to quit.
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// App is the application component.
type App struct{}

// OnKey implements ranch.KeyHandler.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

func panel(title string, grow int) ranch.Element {
	return ranch.Box{
		Style: ranch.BoxStyle{
			Grow:    grow,
			Flex:    ranch.StyleFlexCol,
			Padding: ranch.Padding{Left: 1, Right: 1},
			Border:  ranch.BorderOutline{},
			Color:   ranch.ColorBrightBlack,
		},
		Children: []ranch.Element{
			ranch.Text{Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan}, Child: title},
			ranch.Text{Child: "content for " + title},
		},
	}
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	size := ranch.TerminalSize()
	return ranch.LayoutBuilder{Build: func(c ranch.Constraints) ranch.Element {
		width := c.MaxWidth
		if width <= 0 {
			width = size.Width
		}
		if width >= 70 {
			return ranch.Box{
				Style: ranch.BoxStyle{
					Width:  width,
					Flex:   ranch.StyleFlexRow,
					Gap:    1,
					Border: ranch.BorderOutline{},
				},
				Children: []ranch.Element{
					panel("sidebar", 1),
					panel("main", 2),
				},
			}
		}
		return ranch.Box{
			Style: ranch.BoxStyle{
				Width:  width,
				Flex:   ranch.StyleFlexCol,
				Gap:    1,
				Border: ranch.BorderOutline{},
			},
			Children: []ranch.Element{
				panel("sidebar", 1),
				panel("main", 1),
			},
		}
	}}
}

func main() {
	render, err := ranch.New(ranch.Options{ScreenMode: ranch.AltRenderer, MaxFPS: 30})
	if err != nil {
		fmt.Fprintln(os.Stderr, "responsive-dashboard:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()
	if err := render.Render(&App{}); err != nil {
		fmt.Fprintln(os.Stderr, "responsive-dashboard:", err)
		os.Exit(1)
	}
}
