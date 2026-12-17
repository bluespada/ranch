// Command markdown-stream simulates a streaming Markdown response. A timer
// advances a target position in the source, and the rendered text eases toward
// it. A worker goroutine parses the streaming source into blocks and lays them
// out off the render path, and a custom element paints the prepared lines. The
// parser handles headings, bold and italic text, inline code, links, lists,
// quotes, rules, fenced code, and pipe tables.
//
// By default the frame draws inline and grows with the transcript, so the
// terminal owns scrollback and no scrollbar is shown. Run with -alt to draw on
// the alternate screen with a scrolling viewport whose scrollbar auto-hides
// after the scroll stops.
//
// Drag on the transcript to select text and copy it to the clipboard. Touch
// wl-copy, xclip, or xsel copies on Linux, pbcopy copies on macOS, and copying
// does nothing on Windows. Press s to multiply the stream speed by 10 on every
// press with no upper bound, r to restart, j/k or the arrow keys to scroll in
// -alt, PgUp/PgDn to page, and q, Q, or Esc to quit.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"sync"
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
	// SpeedLevel is the base-10 exponent of the stream speed: 0 is 1x, 1 is
	// 10x, 2 is 100x, with no upper bound.
	SpeedLevel int
	// ParseVersion increments when the background parser publishes a new
	// prepared Markdown snapshot, waking the frame loop to draw it.
	ParseVersion int
}

// parseKey identifies one prepared Markdown snapshot by the number of source
// runes revealed and the terminal width it was laid out for.
type parseKey struct {
	shown int
	width int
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

	// parseMu guards the background Markdown parser handoff. Render publishes
	// the snapshot the frame paints and requests the newest key without blocking;
	// the worker parses and lays out off the render goroutine.
	parseMu        sync.Mutex
	parseDone      parseKey
	parseRequested parseKey
	parseContent   *markdownContent
	parseWake      chan struct{}
}

// NewApp returns the application. alt selects the scrolling alternate-screen
// layout; the default inline layout shows the whole transcript.
func NewApp(alt bool) *App {
	app := &App{
		alt:            alt,
		State:          AppState{Follow: true, BarTicks: barHideTicks},
		parseDone:      parseKey{shown: -1, width: -1},
		parseRequested: parseKey{shown: -1, width: -1},
		parseContent:   &markdownContent{layouts: make(map[int][]mdLine)},
		parseWake:      make(chan struct{}, 1),
	}
	app.Use(&app.State)
	return app
}

// OnMount starts the timer that feeds the stream and the Markdown parse worker.
func (app *App) OnMount() {
	app.done = make(chan struct{})
	go app.parseLoop()
	go func() {
		ticker := time.NewTicker(streamTick)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				app.State.Update(func() {
					advanced := false
					if remaining := len(sampleRunes) - app.State.Progress; remaining > 0 {
						step := streamStep(app.State.SpeedLevel, remaining)
						app.State.Progress = min(app.State.Progress+step, len(sampleRunes))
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

// contentFor returns the latest prepared Markdown snapshot for the frame and
// requests the key it should show. It never blocks on parsing; Render can use
// the previous snapshot until the worker publishes the new one.
func (app *App) contentFor(key parseKey) *markdownContent {
	app.parseMu.Lock()
	if app.parseDone != key && app.parseRequested != key {
		app.parseRequested = key
		select {
		case app.parseWake <- struct{}{}:
		default:
		}
	}
	content := app.parseContent
	app.parseMu.Unlock()
	return content
}

// parseLoop parses the revealed source and precomputes the layouts Render and
// Paint use, then queues a state update so the frame loop paints the snapshot.
func (app *App) parseLoop() {
	for {
		select {
		case <-app.done:
			return
		case <-app.parseWake:
		}
		for {
			app.parseMu.Lock()
			target := app.parseRequested
			if target == app.parseDone {
				app.parseMu.Unlock()
				break
			}
			app.parseMu.Unlock()

			shown := min(max(target.shown, 0), len(sampleRunes))
			blocks := parseMarkdown(string(sampleRunes[:shown]))
			content := &markdownContent{blocks: blocks, layouts: make(map[int][]mdLine)}
			for _, width := range candidateWidths(target.width) {
				content.layouts[width] = layoutMarkdown(blocks, width)
			}

			app.parseMu.Lock()
			app.parseDone = target
			app.parseContent = content
			next := app.parseRequested
			app.parseMu.Unlock()
			app.State.Update(func() {
				app.State.ParseVersion++
			})
			if next == target {
				break
			}
		}
	}
}

// candidateWidths lists the transcript widths Render and layout may ask for at
// the given terminal width, so the common paints hit a prepared layout.
func candidateWidths(windowWidth int) []int {
	inner := max(windowWidth-4, 1)
	altInner := max(windowWidth-4, 16)
	candidates := []int{inner, max(inner-1, 1), altInner, max(altInner-1, 12)}
	widths := candidates[:0]
	for _, width := range candidates {
		if width <= 0 {
			continue
		}
		duplicate := false
		for _, seen := range widths {
			if seen == width {
				duplicate = true
				break
			}
		}
		if !duplicate {
			widths = append(widths, width)
		}
	}
	return widths
}

// OnUnmount stops the timer goroutine.
func (app *App) OnUnmount() {
	if app.done != nil {
		close(app.done)
	}
}

// boostSpeed multiplies the stream speed by 10 with no upper bound.
func (app *App) boostSpeed() {
	app.State.Update(func() {
		app.State.SpeedLevel++
	})
}

// streamStep reports how many runes one tick advances at speedLevel, capped at
// the remaining source so a large exponent never overflows the step or runs
// past the end.
func streamStep(speedLevel, remaining int) int {
	if remaining <= 0 {
		return 0
	}
	step := min(streamChunk, remaining)
	for range max(speedLevel, 0) {
		if step >= remaining {
			return remaining
		}
		if step > remaining/10 {
			return remaining
		}
		step *= 10
	}
	return min(step, remaining)
}

// speedLabel formats a speed level as 1x, 10x, 100x, or 10^N x for large N.
func speedLabel(speedLevel int) string {
	if speedLevel <= 0 {
		return "1x"
	}
	if speedLevel <= 6 {
		factor := 1
		for range speedLevel {
			factor *= 10
		}
		return fmt.Sprintf("%dx", factor)
	}
	return fmt.Sprintf("10^%dx", speedLevel)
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
		app.State.SpeedLevel = 0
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

// copySelection sends the drag selection to the system clipboard on a worker
// goroutine, so a slow clipboard command cannot block the frame loop.
func (app *App) copySelection(text string) {
	if text == "" {
		return
	}
	go func() {
		err := copyToClipboard(text)
		app.State.Update(func() {
			if err != nil {
				app.State.Notice = "copy failed"
				return
			}
			app.State.Notice = fmt.Sprintf("copied %d chars", len([]rune(text)))
		})
	}()
}

// Keybinds implements ranch.KeyBinder.
func (app *App) Keybinds() []ranch.Keybind {
	binds := []ranch.Keybind{
		{Key: ranch.KeyS, Handler: app.boostSpeed},
		{Key: ranch.KeyR, Handler: app.restart},
	}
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
// instant jump when the stream is at the start after a restart. Each speed
// level shortens the tween tenfold so the reveal keeps up with the faster
// target, down to a one millisecond floor.
func easeTransition(progress, speedLevel int) ranch.Transition {
	if progress == 0 {
		return ranch.Transition{Type: ranch.TransitionInstant}
	}
	duration := 120 * time.Millisecond
	for range max(speedLevel, 0) {
		if duration <= time.Millisecond {
			break
		}
		duration /= 10
	}
	if duration < time.Millisecond {
		duration = time.Millisecond
	}
	return ranch.Transition{
		Type:     ranch.TransitionTween,
		Duration: duration,
		Ease:     ranch.EaseOut,
	}
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	progress := ranch.UseState(&app.State.Progress)
	done := ranch.UseState(&app.State.Done)
	notice := ranch.UseState(&app.State.Notice)
	speedLevel := ranch.UseState(&app.State.SpeedLevel)
	_ = ranch.UseState(&app.State.ParseVersion)
	if speedLevel < 0 {
		speedLevel = 0
	}
	speed := speedLabel(speedLevel)
	window := ranch.TerminalSize()

	transition := easeTransition(progress, speedLevel)
	reveal := ranch.UseMotion(&app.reveal, float64(progress), transition)
	shown := min(max(int(math.Round(reveal)), 0), len(sampleRunes))
	content := app.contentFor(parseKey{shown: shown, width: window.Width})
	md := markdownView{content: content}

	percent := 0
	if len(sampleRunes) > 0 {
		percent = progress * 100 / len(sampleRunes)
	}
	status := fmt.Sprintf("streaming %d%% · %s", percent, speed)
	if done {
		status = fmt.Sprintf("done · %d blocks · %s", len(content.blocks), speed)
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
					Child: "drag to copy · s speed up 10x · r restart · q quits",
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
	scroll := ranch.UseMotion(&app.scrollMotion, float64(targetOffset), easeTransition(progress, 0))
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
				Child: "drag to copy · s speed up 10x · r restart · j/k scroll · PgUp/PgDn page · q quits",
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
		Mouse:      *alt,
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
