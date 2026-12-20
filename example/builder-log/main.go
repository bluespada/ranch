// Command builder-log builds a 400-row log tree every frame with the flat
// Builder, showing the reusable tree path for large lists.
//
// PgUp/PgDn and the wheel scroll the alternate screen, and q, Q, or Esc quits.
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// App is the application component. One Builder is reused for every frame.
type App struct {
	builder *ranch.Builder
	lines   []string
}

// NewApp returns the application with 400 log lines.
func NewApp() *App {
	lines := make([]string, 400)
	for i := range lines {
		lines[i] = fmt.Sprintf("2026-12-20T12:00:%02d worker: processed job %03d", i%60, i+1)
	}
	return &App{builder: ranch.NewBuilder(420), lines: lines}
}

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

// Render implements ranch.Component. Reset keeps the builder storage, so a
// steady rebuild, measure, and paint does not allocate.
func (app *App) Render() ranch.Element {
	b := app.builder
	b.Reset()
	b.OpenBox(ranch.BoxStyle{Flex: ranch.StyleFlexCol, Padding: ranch.Padding{Left: 1}})
	for _, line := range app.lines {
		b.AddText(ranch.BuilderTextConfig{Text: line})
	}
	b.Close()
	return b.Root()
}

func main() {
	render, err := ranch.New(ranch.Options{ScreenMode: ranch.AltRenderer, MaxFPS: 30})
	if err != nil {
		fmt.Fprintln(os.Stderr, "builder-log:", err)
		os.Exit(1)
	}
	defer render.Close()
	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "builder-log:", err)
		os.Exit(1)
	}
}
