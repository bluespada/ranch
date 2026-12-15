// Command markdown-stream simulates a streaming Markdown response. A timer
// advances a target position in the source, and the rendered text eases toward
// it. A custom element parses the current source into blocks and paints them
// each frame. The parser handles headings, bold and italic text, inline code,
// links, lists, quotes, rules, fenced code, and pipe tables.
//
// By default the frame draws inline and grows with the transcript, so the
// terminal owns scrollback and no scrollbar is shown. Run with -alt to draw on
// the alternate screen with a scrolling viewport whose scrollbar auto-hides
// after the scroll stops.
//
// Drag on the transcript to select text and copy it to the clipboard. Touch
// wl-copy, xclip, or xsel copies on Linux, pbcopy copies on macOS, and copying
// does nothing on Windows. Press r to restart, j/k or the arrow keys to scroll
// in -alt, PgUp/PgDn to page, and q, Q, or Esc to quit.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/bluespada/ranch"
)

const (
	streamTick  = 25 * time.Millisecond
	streamChunk = 3
	// barHideTicks is how long the auto-hide scrollbar stays visible without a
	// scroll. The stream ticker runs every streamTick, so 32 ticks is 800ms.
	barHideTicks = 32
)

// AppState is the component state. Progress is the number of source runes
// streamed so far, and Follow keeps the view on the tail until the user scrolls
// away. BarTicks counts down to hiding the scrollbar in -alt mode.
type AppState struct {
	ranch.State
	Progress int
	Done     bool
	Offset   int
	Follow   bool
	Notice   string
	BarTicks int
}

// App is the application component.
type App struct {
	ranch.StateSet
	State        AppState
	alt          bool
	done         chan struct{}
	reveal       float64
	scrollMotion float64
	maxOffset    int
	pageRows     int
}

// NewApp returns the application. alt selects the scrolling alternate-screen
// layout; the default inline layout shows the whole transcript.
func NewApp(alt bool) *App {
	app := &App{alt: alt, State: AppState{Follow: true, BarTicks: barHideTicks}}
	app.Use(&app.State)
	return app
}

// OnMount starts the timer that feeds the stream.
func (app *App) OnMount() {
	app.done = make(chan struct{})
	go func() {
		ticker := time.NewTicker(streamTick)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				app.State.Update(func() {
					advanced := false
					if app.State.Progress < len(sampleRunes) {
						app.State.Progress = min(app.State.Progress+streamChunk, len(sampleRunes))
						app.State.Done = app.State.Progress >= len(sampleRunes)
						advanced = true
					}
					if !app.alt {
						return
					}
					if advanced && app.State.Follow {
						app.State.BarTicks = barHideTicks
					} else if app.State.BarTicks > 0 {
						app.State.BarTicks--
					}
				})
			case <-app.done:
				return
			}
		}
	}()
}

// OnUnmount stops the timer goroutine.
func (app *App) OnUnmount() {
	if app.done != nil {
		close(app.done)
	}
}

// restart clears the stream and starts it over.
func (app *App) restart() {
	app.State.Update(func() {
		app.State.Progress = 0
		app.State.Done = false
		app.State.Offset = 0
		app.State.Follow = true
		app.State.Notice = ""
		app.State.BarTicks = barHideTicks
	})
}

// scroll moves the view by delta rows and stops following once the user scrolls
// away from the tail. Scrolling also shows the auto-hide scrollbar.
func (app *App) scroll(delta int) {
	app.State.Update(func() {
		offset := app.State.Offset
		if app.State.Follow {
			offset = app.maxOffset
		}
		app.State.Offset = min(max(offset+delta, 0), app.maxOffset)
		app.State.Follow = app.State.Offset >= app.maxOffset
		app.State.BarTicks = barHideTicks
	})
}

// jump sets the offset from a fraction along the scrollbar.
func (app *App) jump(fraction float64) {
	app.State.Update(func() {
		offset := int(math.Round(fraction * float64(app.maxOffset)))
		app.State.Offset = min(max(offset, 0), app.maxOffset)
		app.State.Follow = app.State.Offset >= app.maxOffset
		app.State.BarTicks = barHideTicks
	})
}

// copySelection sends the drag selection to the system clipboard.
func (app *App) copySelection(text string) {
	if text == "" {
		return
	}
	err := copyToClipboard(text)
	app.State.Update(func() {
		if err != nil {
			app.State.Notice = "copy failed"
			return
		}
		app.State.Notice = fmt.Sprintf("copied %d chars", len([]rune(text)))
	})
}

// Keybinds implements ranch.KeyBinder.
func (app *App) Keybinds() []ranch.Keybind {
	binds := []ranch.Keybind{{Key: ranch.KeyR, Handler: app.restart}}
	if app.alt {
		binds = append(binds,
			ranch.Keybind{Keys: []ranch.KeyCode{ranch.KeyDown, ranch.KeyJ}, Handler: func() { app.scroll(1) }},
			ranch.Keybind{Keys: []ranch.KeyCode{ranch.KeyUp, ranch.KeyK}, Handler: func() { app.scroll(-1) }},
			ranch.Keybind{Key: ranch.KeyPgDown, Handler: func() { app.scroll(app.pageRows) }},
			ranch.Keybind{Key: ranch.KeyPgUp, Handler: func() { app.scroll(-app.pageRows) }},
		)
	}
	return append(binds, ranch.Keybind{Keys: []ranch.KeyCode{ranch.KeyQ, 'Q', ranch.KeyEsc}, Handler: ranch.Quit})
}

// easeTransition returns the tween used for streaming and scrolling, or an
// instant jump when the stream is at the start after a restart.
func easeTransition(progress int) ranch.Transition {
	if progress == 0 {
		return ranch.Transition{Type: ranch.TransitionInstant}
	}
	return ranch.Transition{
		Type:     ranch.TransitionTween,
		Duration: 120 * time.Millisecond,
		Ease:     ranch.EaseOut,
	}
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	progress := ranch.UseState(&app.State.Progress)
	done := ranch.UseState(&app.State.Done)
	notice := ranch.UseState(&app.State.Notice)
	window := ranch.TerminalSize()

	transition := easeTransition(progress)
	reveal := ranch.UseMotion(&app.reveal, float64(progress), transition)
	shown := min(max(int(math.Round(reveal)), 0), len(sampleRunes))
	source := string(sampleRunes[:shown])

	blocks := parseMarkdown(source)
	md := markdownView{blocks: blocks}

	percent := 0
	if len(sampleRunes) > 0 {
		percent = progress * 100 / len(sampleRunes)
	}
	status := fmt.Sprintf("streaming %d%%", percent)
	if done {
		status = fmt.Sprintf("done · %d blocks", len(blocks))
	}
	if notice != "" {
		status = notice + " · " + status
	}
	header := ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Justify: ranch.JustifySpaceBetween},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
				Child: "markdown-stream",
			},
			ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: status},
		},
	}
	transcript := ranch.Box{
		OnSelect: app.copySelection,
		Children: []ranch.Element{md},
	}

	if !app.alt {
		return ranch.Box{
			Style: ranch.BoxStyle{
				Flex:    ranch.StyleFlexCol,
				Gap:     1,
				Padding: ranch.StylePadding{Top: 1, Bottom: 1, Left: 2, Right: 2},
			},
			Children: []ranch.Element{
				header,
				transcript,
				ranch.Text{
					Style: ranch.TextStyle{Dim: true},
					Child: "drag to copy · r restart · q quits",
				},
			},
		}
	}

	storedOffset := ranch.UseState(&app.State.Offset)
	follow := ranch.UseState(&app.State.Follow)
	barTicks := ranch.UseState(&app.State.BarTicks)

	visibleRows := max(min(window.Height-6, 14), 5)
	app.pageRows = visibleRows
	innerWidth := max(window.Width-4, 16)
	contentHeight := md.height(innerWidth)
	if contentHeight > visibleRows {
		contentHeight = md.height(max(innerWidth-1, 12))
	}
	maxOffset := max(contentHeight-visibleRows, 0)
	app.maxOffset = maxOffset
	targetOffset := storedOffset
	if follow {
		targetOffset = maxOffset
	}
	targetOffset = min(max(targetOffset, 0), maxOffset)
	scroll := ranch.UseMotion(&app.scrollMotion, float64(targetOffset), transition)
	paintOffset := min(max(int(math.Round(scroll)), 0), maxOffset)

	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.StylePadding{Top: 1, Bottom: 1, Left: 2, Right: 2},
		},
		Children: []ranch.Element{
			header,
			ranch.ScrollView{
				Style: ranch.ScrollStyle{
					Height:              visibleRows,
					ScrollBar:           ranch.ScrollBarThin,
					ScrollBarColor:      ranch.ColorHex("#7AA2F7"),
					ScrollBarTrackColor: ranch.ColorHex("#3B4261"),
				},
				Offset:        paintOffset,
				OnScroll:      app.scroll,
				OnScrollTo:    app.jump,
				HideScrollBar: barTicks == 0,
				Child:         transcript,
			},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "drag to copy · r restart · j/k scroll · PgUp/PgDn page · q quits",
			},
		},
	}
}

func main() {
	alt := flag.Bool("alt", false, "draw on the alternate screen with a scrollable viewport")
	flag.Parse()
	mode := ranch.InlineRenderer
	if *alt {
		mode = ranch.AltRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode: mode,
		MaxFPS:     30,
		CtrlCExit:  true,
		Mouse:      true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "markdown-stream:", err)
		os.Exit(1)
	}
	defer render.Close()

	if err := render.Render(NewApp(*alt)); err != nil {
		fmt.Fprintln(os.Stderr, "markdown-stream:", err)
		os.Exit(1)
	}
}
