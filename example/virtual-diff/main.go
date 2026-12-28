// Command virtual-diff shows a diff viewer with one virtual item per hunk.
// ScrollView asks the virtual child for each visible hunk and paints only that
// window.
//
// j/k scroll, PgUp/PgDn page, and q, Q, or Esc quit.
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// Hunk is one diff block.
type Hunk struct {
	Header string
	Lines  []string
}

// DiffView implements ranch.Virtual over a slice of hunks.
type DiffView struct {
	Hunks  []Hunk
	OnCopy func(string)
}

// ItemCount implements ranch.Virtual.
func (d *DiffView) ItemCount() int { return len(d.Hunks) }

// Measure implements ranch.Element. ScrollView paints the visible items itself.
func (d *DiffView) Measure(ranch.Constraints) ranch.Size { return ranch.Size{} }

// Paint implements ranch.Element. ScrollView paints the visible items itself.
func (d *DiffView) Paint(*ranch.Painter) {}

// ItemExtent implements ranch.Virtual. A hunk is its header row plus one row per
// line, so the scroll extent is known without measuring any hunk.
func (d *DiffView) ItemExtent(i int) int {
	if i < 0 || i >= len(d.Hunks) {
		return 0
	}
	return 1 + len(d.Hunks[i].Lines)
}

// Item implements ranch.Virtual.
func (d *DiffView) Item(i int) ranch.Element {
	if i < 0 || i >= len(d.Hunks) {
		return nil
	}
	hunk := d.Hunks[i]
	lines := make([][]ranch.Span, 0, len(hunk.Lines)+1)
	lines = append(lines, []ranch.Span{{Text: hunk.Header, Style: ranch.TextStyle{Color: ranch.ColorBrightCyan, Bold: true}}})
	for _, line := range hunk.Lines {
		style := ranch.TextStyle{}
		if len(line) > 0 {
			switch line[0] {
			case '+':
				style.Color = ranch.ColorGreen
			case '-':
				style.Color = ranch.ColorRed
			default:
				style.Color = ranch.ColorBrightBlack
			}
		}
		lines = append(lines, []ranch.Span{{Text: line, Style: style}})
	}
	return ranch.Box{
		OnSelect: d.OnCopy,
		Children: []ranch.Element{ranch.Spans{Lines: lines}},
	}
}

// App is the application component.
type App struct {
	Offset *ranch.Store[int]
	Notice *ranch.Store[string]
	view   *DiffView
}

// NewApp returns a diff with four hunks.
func NewApp() *App {
	app := &App{
		Offset: ranch.NewStore(0),
		Notice: ranch.NewStore(""),
	}
	app.view = &DiffView{Hunks: []Hunk{
		{Header: "@@ -1,4 +1,4 @@ app.go", Lines: []string{
			" func main() {", "-    oldCall()", "+    newCall()", " }",
		}},
		{Header: "@@ -18,3 +18,4 @@ engine.go", Lines: []string{
			" func draw() {", "+    measure()", "     paint()", " }",
		}},
		{Header: "@@ -40,2 +40,2 @@ view.go", Lines: []string{
			"-    color := gray", "+    color := cyan", " }",
		}},
		{Header: "@@ -70,3 +70,3 @@ store.go", Lines: []string{
			"     mu.Lock()", "-    value = next", "+    value = clone(next)", " }",
		}},
	}}
	app.view.OnCopy = func(text string) {
		app.Notice.Set(fmt.Sprintf("selected %d bytes", len(text)))
	}
	return app
}

// OnKey implements ranch.KeyHandler.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyDown, ranch.KeyJ:
		app.Offset.Update(func(offset *int) { *offset++ })
	case ranch.KeyUp, ranch.KeyK:
		app.Offset.Update(func(offset *int) { *offset = max(*offset-1, 0) })
	case ranch.KeyPgDown:
		app.Offset.Update(func(offset *int) { *offset += 10 })
	case ranch.KeyPgUp:
		app.Offset.Update(func(offset *int) { *offset = max(*offset-10, 0) })
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	notice := ranch.Use(app.Notice, func(value *string) string { return *value })
	header := ranch.Text{Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan}, Child: "virtual diff"}
	footer := ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "j/k scroll, drag to select, q quits  " + notice}
	return ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol, Gap: 1, Padding: ranch.Padding{Top: 1, Left: 2, Right: 2}, Border: ranch.BorderOutline{}},
		Children: []ranch.Element{
			header,
			ranch.ScrollView{
				Style:  ranch.ScrollStyle{Width: 64, Height: 14, ScrollBar: ranch.ScrollBarThin},
				Offset: app.Offset,
				Child:  app.view,
			},
			footer,
		},
	}
}

func main() {
	render, err := ranch.New(ranch.Options{ScreenMode: ranch.AltRenderer, MaxFPS: 30})
	if err != nil {
		fmt.Fprintln(os.Stderr, "virtual-diff:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()
	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "virtual-diff:", err)
		os.Exit(1)
	}
}
