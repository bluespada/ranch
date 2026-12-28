// Command markdown-stream streams Markdown into a prepared view. A timer advances
// the source, a worker parses and lays it out, and a custom element paints it.
//
// It draws on the alternate screen with a scrolling viewport by default. With
// -inline it draws inline.
//
// Drag to copy text. Press s to speed up, r to restart, j/k to scroll, and q, Q,
// or Esc to quit.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bluespada/ranch"
)

const (
	streamTick  = 25 * time.Millisecond
	streamChunk = 3
)

// AppState holds the stream progress and whether the view follows the tail.
type AppState struct {
	Progress int
	Done     bool
	Follow   bool
	Notice   string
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
	Store     *ranch.Store[AppState]
	Scroll    *ranch.Store[int]
	alt       bool
	ctx       context.Context
	cancel    context.CancelFunc
	maxOffset int
	pageRows  int
	// followTarget is the offset Render steers to while following the tail.
	followTarget atomic.Int64
	programmatic atomic.Bool
	cancelScroll func()

	// parseMu guards the handoff between Render and the parse worker.
	parseMu        sync.Mutex
	parseDone      parseKey
	parseRequested parseKey
	parseContent   *markdownContent
	parseWake      chan struct{}
}

// NewApp returns the application. alt selects the scrolling layout.
func NewApp(alt bool) *App {
	app := &App{
		Store:          ranch.NewStore(AppState{Follow: true}),
		Scroll:         ranch.NewStore(0),
		alt:            alt,
		parseDone:      parseKey{shown: -1, width: -1},
		parseRequested: parseKey{shown: -1, width: -1},
		parseContent:   &markdownContent{layouts: make(map[int][]mdLine)},
		parseWake:      make(chan struct{}, 1),
	}
	app.followTarget.Store(-1)
	app.cancelScroll = app.Scroll.Subscribe(func() {
		if app.programmatic.Load() {
			return
		}
		offset := int64(app.Scroll.Get())
		if target := app.followTarget.Load(); target >= 0 && offset == target {
			return
		}
		if app.Store.Get().Follow {
			app.Store.Update(func(state *AppState) { state.Follow = false })
		}
		app.followTarget.Store(-1)
	})
	return app
}

// OnMount starts the timer that feeds the stream and the Markdown parse worker.
func (app *App) OnMount() {
	app.ctx, app.cancel = context.WithCancel(context.Background())
	ranch.Go(func() { app.parseLoop(app.ctx) })
	ranch.Go(func() {
		ticker := time.NewTicker(streamTick)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				app.Store.Update(func(state *AppState) {
					if remaining := len(sampleRunes) - state.Progress; remaining > 0 {
						step := streamStep(state.SpeedLevel, remaining)
						state.Progress = min(state.Progress+step, len(sampleRunes))
						state.Done = state.Progress >= len(sampleRunes)
					}
				})
			case <-app.ctx.Done():
				return
			}
		}
	})
}

// contentFor returns the latest prepared snapshot without blocking on parsing.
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

// parseLoop prepares layouts and queues a state update for the frame loop.
func (app *App) parseLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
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
			app.Store.Update(func(state *AppState) {
				state.ParseVersion++
			})
			if next == target {
				break
			}
		}
	}
}

// candidateWidths lists the widths that hit a prepared layout.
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

// OnUnmount stops the timer goroutine and releases the scroll listener.
func (app *App) OnUnmount() {
	if app.cancelScroll != nil {
		app.cancelScroll()
	}
	if app.cancel != nil {
		app.cancel()
	}
}

// boostSpeed multiplies the stream speed by 10 with no upper bound.
func (app *App) boostSpeed() {
	app.Store.Update(func(state *AppState) {
		state.SpeedLevel++
	})
}

// streamStep reports how many runes one tick advances, capped at remaining.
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
	app.Store.Update(func(state *AppState) {
		state.Progress = 0
		state.Done = false
		state.Follow = true
		state.Notice = ""
		state.SpeedLevel = 0
	})
	app.programmatic.Store(true)
	app.Scroll.Set(0)
	app.programmatic.Store(false)
	app.followTarget.Store(-1)
}

// scroll moves the view by delta rows and stops following the tail.
func (app *App) scroll(delta int) {
	offset := app.Scroll.Get()
	if app.Store.Get().Follow {
		offset = app.maxOffset
	}
	offset = min(max(offset+delta, 0), app.maxOffset)
	app.Store.Update(func(state *AppState) {
		state.Follow = offset >= app.maxOffset
	})
	app.programmatic.Store(true)
	app.Scroll.Set(offset)
	app.programmatic.Store(false)
	app.followTarget.Store(-1)
}

// copySelection sends the drag selection to the clipboard off the render path.
func (app *App) copySelection(text string) {
	if text == "" {
		return
	}
	ranch.Go(func() {
		err := copyToClipboard(text)
		if app.ctx != nil {
			select {
			case <-app.ctx.Done():
				return
			default:
			}
		}
		app.Store.Update(func(state *AppState) {
			if err != nil {
				state.Notice = "copy failed"
				return
			}
			state.Notice = fmt.Sprintf("copied %d chars", len([]rune(text)))
		})
	})
}

// OnKey implements ranch.KeyHandler.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyS:
		app.boostSpeed()
	case ranch.KeyR:
		app.restart()
	case ranch.KeyDown, ranch.KeyJ:
		if !app.alt {
			return false
		}
		app.scroll(1)
	case ranch.KeyUp, ranch.KeyK:
		if !app.alt {
			return false
		}
		app.scroll(-1)
	case ranch.KeyPgDown:
		if !app.alt {
			return false
		}
		app.scroll(app.pageRows)
	case ranch.KeyPgUp:
		if !app.alt {
			return false
		}
		app.scroll(-app.pageRows)
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	progress := ranch.Use(app.Store, func(state *AppState) int { return state.Progress })
	done := ranch.Use(app.Store, func(state *AppState) bool { return state.Done })
	notice := ranch.Use(app.Store, func(state *AppState) string { return state.Notice })
	speedLevel := ranch.Use(app.Store, func(state *AppState) int { return state.SpeedLevel })
	_ = ranch.Use(app.Store, func(state *AppState) int { return state.ParseVersion })
	if speedLevel < 0 {
		speedLevel = 0
	}
	speed := speedLabel(speedLevel)
	window := ranch.TerminalSize()

	shown := min(max(progress, 0), len(sampleRunes))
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
	var header ranch.Element
	if window.Width < 50 {
		header = ranch.Box{
			Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol},
			Children: []ranch.Element{
				ranch.Text{Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan}, Child: "markdown-stream"},
				ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: status},
			},
		}
	} else {
		header = ranch.Box{
			Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Justify: ranch.JustifySpaceBetween},
			Children: []ranch.Element{
				ranch.Text{
					Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
					Child: "markdown-stream",
				},
				ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: status},
			},
		}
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
				Padding: ranch.Padding{Top: 1, Bottom: 1, Left: 2, Right: 2},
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

	storedOffset := ranch.Use(app.Scroll, func(offset *int) int { return *offset })
	follow := ranch.Use(app.Store, func(state *AppState) bool { return state.Follow })

	innerWidth := max(window.Width-4, 16)
	footerText := "drag to copy · s speed up 10x · r restart · j/k scroll · PgUp/PgDn page · q quits"
	headerRows := 1
	if window.Width < 50 {
		headerRows = 2
	}
	footerRows := max((ranch.StringWidth(footerText)+innerWidth-1)/innerWidth, 1)
	visibleRows := max(window.Height-headerRows-footerRows-4, 3)
	visibleRows = min(visibleRows, 14)
	app.pageRows = visibleRows
	contentHeight := md.height(innerWidth)
	if contentHeight > visibleRows {
		contentHeight = md.height(max(innerWidth-1, 12))
	}
	maxOffset := max(contentHeight-visibleRows, 0)
	app.maxOffset = maxOffset
	if follow {
		app.followTarget.Store(int64(maxOffset))
		if storedOffset != maxOffset {
			app.programmatic.Store(true)
			app.Scroll.Set(maxOffset)
			app.programmatic.Store(false)
		}
	} else {
		app.followTarget.Store(-1)
	}

	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.Padding{Top: 1, Bottom: 1, Left: 2, Right: 2},
		},
		Children: []ranch.Element{
			header,
			ranch.ScrollView{
				Style: ranch.ScrollStyle{
					Height:              visibleRows,
					ScrollBar:           ranch.ScrollBarThin,
					ScrollBarColor:      ranch.ColorHex("#7AA2F7"),
					ScrollBarTrackColor: ranch.ColorHex("#3B4261"),
					HideAfter:           800 * time.Millisecond,
				},
				Offset: app.Scroll,
				Child:  transcript,
			},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: footerText,
			},
		},
	}
}

func main() {
	inline := flag.Bool("inline", false, "draw inline instead of on the alternate screen")
	flag.Parse()
	mode := ranch.AltRenderer
	if *inline {
		mode = ranch.InlineRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode:   mode,
		MaxFPS:       30,
		DisableMouse: *inline,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "markdown-stream:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()

	if err := render.Render(NewApp(!*inline)); err != nil {
		fmt.Fprintln(os.Stderr, "markdown-stream:", err)
		os.Exit(1)
	}
}
