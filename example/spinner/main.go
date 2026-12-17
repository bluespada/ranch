// Command spinner shows six terminal spinner styles in a borderless grid. Each
// spinner is a ranch.Animate element cycling through its frames on the engine
// frame clock, so the application starts no timer.
//
// Press q, Q, or Esc to quit.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// spinnerStyle is one named spinner.
type spinnerStyle struct {
	name       string
	frames     string
	durationMs int
	color      ranch.Color
	children   []ranch.Element
}

// cardBackground is the card fill shared by every spinner.
var cardBackground = ranch.ColorHex("#1E232C")

// The frame sets are runes, not bytes: every frame is one cell wide. The frame
// children are built once at startup rather than on every animated frame.
var spinnerStyles = buildSpinnerStyles([]spinnerStyle{
	{name: "braille", frames: "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏", durationMs: 800, color: ranch.ColorBrightCyan},
	{name: "claude", frames: "·✢✳✶✻✽✽✻✶✳✢·", durationMs: 1440, color: ranch.ColorHex("#D97757")},
	{name: "codex", frames: "● ", durationMs: 2000, color: ranch.ColorGreen},
	{name: "moon", frames: "◐◓◑◒", durationMs: 480, color: ranch.ColorYellow},
	{name: "pulse", frames: "▁▃▄▅▆▇█▇▆▅▄▃", durationMs: 720, color: ranch.ColorMagenta},
	{name: "ascii", frames: "|/-\\", durationMs: 400, color: ranch.ColorBlue},
})

func buildSpinnerStyles(styles []spinnerStyle) []spinnerStyle {
	for i := range styles {
		styles[i].children = frameElements(styles[i])
	}
	return styles
}

// frameElements returns the spinner frames as Text elements in the style color.
func frameElements(s spinnerStyle) []ranch.Element {
	runes := []rune(s.frames)
	children := make([]ranch.Element, len(runes))
	for i, r := range runes {
		children[i] = ranch.Text{
			Style: ranch.TextStyle{Bold: true, Color: s.color},
			Child: string(r),
		}
	}
	return children
}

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

// App is a stateless component. Each Animate keeps the frame loop drawing while
// it is on screen.
type App struct{}

// Keybinds implements ranch.KeyBinder. CtrlCExit is enabled in main; this app
// also binds q, Q, and Esc so the documented keys quit.
func (app App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Keys: []ranch.KeyCode{ranch.KeyQ, 'Q', ranch.KeyEsc}, Handler: ranch.Quit},
	}
}

// Render implements ranch.Component.
func (app App) Render() ranch.Element {
	window := ranch.TerminalSize()
	count := columns(window.Width)
	const gap = 1
	const padding = 2
	available := max(window.Width-padding-(count-1)*gap, count)
	cardWidth := max(available/count, 12)

	rows := make([]ranch.Element, 0, (len(spinnerStyles)+count-1)/count)
	for start := 0; start < len(spinnerStyles); start += count {
		children := make([]ranch.Element, 0, count)
		for i := 0; i < count && start+i < len(spinnerStyles); i++ {
			style := spinnerStyles[start+i]
			children = append(children, ranch.Box{
				Style: ranch.BoxStyle{
					Width:      cardWidth,
					Height:     3,
					Padding:    ranch.StylePadding{Left: 1, Right: 1},
					Background: cardBackground,
				},
				Children: []ranch.Element{
					ranch.Text{Style: ranch.TextStyle{Bold: true, Color: style.color}, Child: style.name},
					ranch.Box{
						Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: 1},
						Children: []ranch.Element{
							ranch.Animate{
								Children:   style.children,
								DurationMs: style.durationMs,
								Transition: ranch.TransitionTween,
							},
							ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "working…"},
						},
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
			Padding: ranch.StylePadding{Top: 1, Bottom: 1, Left: 1, Right: 1},
		},
		Children: []ranch.Element{
			ranch.Text{Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan}, Child: "ranch spinner styles"},
			ranch.Box{
				Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Gap: gap},
				Children: rows,
			},
			ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "borderless grid · q, Q or Esc quits"},
		},
	}
}

func main() {
	alt := flag.Bool("alt", false, "draw on the alternate screen")
	flag.Parse()
	mode := ranch.InlineRenderer
	if *alt {
		mode = ranch.AltRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode: mode,
		MaxFPS:     30,
		CtrlCExit:  true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "spinner:", err)
		os.Exit(1)
	}
	defer render.Close()

	if err := render.Render(App{}); err != nil {
		fmt.Fprintln(os.Stderr, "spinner:", err)
		os.Exit(1)
	}
}
