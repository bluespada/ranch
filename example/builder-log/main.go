// Command builder-log is a log viewer over one billion generated lines. The
// viewport is a ListView with a fixed RowHeight, so only the rows on screen
// are built and the scroll extent is Count × RowHeight. The frame chrome is
// rebuilt every frame with one reused flat Builder.
//
// j/k or Up/Down scroll one line, PgUp/PgDn page, g/G or Home/End jump to the
// ends, the wheel and scrollbar drag move the view, and q, Q, or Esc quits.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/bluespada/ranch"
)

// totalLines is the generated log size. No line is stored; Row builds one on
// demand from its index.
const totalLines = 1_000_000_000

var logEpoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

var (
	levelDebug = logLevel{name: "DEBUG", color: ranch.ColorBrightBlack}
	levelInfo  = logLevel{name: "INFO", color: ranch.ColorGreen}
	levelWarn  = logLevel{name: "WARN", color: ranch.ColorYellow}
	levelError = logLevel{name: "ERROR", color: ranch.ColorRed, bold: true}
)

var logSources = [...]string{
	"api-gateway", "auth", "cache", "db-pool", "queue", "scheduler", "worker",
}

type logLevel struct {
	name  string
	color ranch.Color
	bold  bool
}

// App is the application component. One Builder is reused for every frame.
type App struct {
	builder  *ranch.Builder
	offset   *ranch.Store[int]
	viewport int
	width    int
}

// NewApp returns the viewer at the top of the log.
func NewApp() *App {
	return &App{
		builder:  ranch.NewBuilder(16),
		offset:   ranch.NewStore(0),
		viewport: 1,
	}
}

// OnKey implements ranch.KeyHandler. An uppercase letter arrives as its
// lowercase key code with ModShift and an uppercase Text value.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease {
		return false
	}
	if key.Mods&(ranch.ModAlt|ranch.ModCtrl|ranch.ModSuper) != 0 {
		return false
	}
	page := max(app.viewport-1, 1)
	switch key.Code {
	case ranch.KeyDown, ranch.KeyJ:
		app.scrollBy(1)
	case ranch.KeyUp, ranch.KeyK:
		app.scrollBy(-1)
	case ranch.KeyPgDown:
		app.scrollBy(page)
	case ranch.KeyPgUp:
		app.scrollBy(-page)
	case ranch.KeyHome:
		app.scrollTo(0)
	case ranch.KeyEnd:
		app.scrollTo(maxOffset(app.viewport))
	case ranch.KeyG:
		if key.Mods.Contains(ranch.ModShift) || key.Text == "G" {
			app.scrollTo(maxOffset(app.viewport))
		} else {
			app.scrollTo(0)
		}
	case ranch.KeyQ, ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

func (app *App) scrollBy(delta int) {
	app.offset.Update(func(offset *int) {
		*offset = clampOffset(*offset+delta, app.viewport)
	})
}

func (app *App) scrollTo(offset int) {
	app.offset.Update(func(current *int) {
		*current = clampOffset(offset, app.viewport)
	})
}

func maxOffset(viewport int) int {
	return max(totalLines-max(viewport, 1), 0)
}

func clampOffset(offset, viewport int) int {
	if offset < 0 {
		return 0
	}
	return min(offset, maxOffset(viewport))
}

// Render implements ranch.Component. Reset keeps the builder storage, so a
// steady rebuild, measure, and paint does not allocate the chrome nodes.
func (app *App) Render() ranch.Element {
	offset := ranch.Use(app.offset, func(value *int) int { return *value })
	size := ranch.TerminalSize()
	width := max(size.Width, 30)
	height := max(size.Height, 8)
	listWidth := max(width-4, 10)
	listHeight := max(height-5, 1)
	app.viewport = listHeight
	app.width = listWidth

	offset = clampOffset(offset, listHeight)
	limit := maxOffset(listHeight)
	percent := 0.0
	if limit > 0 {
		percent = float64(offset) / float64(limit) * 100
	}
	first := min(offset+1, totalLines)
	last := min(offset+listHeight, totalLines)
	status := fmt.Sprintf("lines %s–%s of %s  ·  %.2f%%",
		formatCount(first), formatCount(last), formatCount(totalLines), percent)
	header := fmt.Sprintf("ranch logviewer  ·  /var/log/ranch/app.log  ·  %s lines",
		formatCount(totalLines))
	keys := "j/k line · PgUp/PgDn page · g/G ends · wheel/drag scroll · q quit"
	clip := ranch.TextStyle{Wrap: ranch.WrapStyle{Overflow: ranch.TextOverflowClip}}

	view := ranch.ListView{
		Style: ranch.ScrollStyle{
			Width:               listWidth,
			Height:              listHeight,
			ScrollBar:           ranch.ScrollBarThin,
			ScrollBarColor:      ranch.ColorBrightCyan,
			ScrollBarTrackColor: ranch.ColorBrightBlack,
		},
		Count: totalLines,
		// The whole log is addressable: the default MaxHeight bounds rows a
		// list must build, while this view paints only the rows on screen from
		// its fixed RowHeight.
		Limit:     totalLines,
		RowHeight: 1,
		Row:       app.row,
		Offset:    app.offset,
	}

	b := app.builder
	b.Reset()
	b.OpenBox(ranch.BoxStyle{
		Flex:    ranch.StyleFlexCol,
		Width:   width,
		Height:  height,
		Border:  ranch.BorderOutline{},
		Color:   ranch.ColorBrightBlack,
		Padding: ranch.Padding{Left: 1, Right: 1},
	})
	headerStyle := clip
	headerStyle.Bold = true
	headerStyle.Color = ranch.ColorBrightCyan
	b.AddText(ranch.BuilderTextConfig{Text: header, Style: headerStyle})
	b.AddCustom(view)
	statusStyle := clip
	statusStyle.Color = ranch.ColorBrightBlack
	b.AddText(ranch.BuilderTextConfig{Text: status, Style: statusStyle})
	b.AddText(ranch.BuilderTextConfig{Text: keys, Style: clip})
	b.Close()
	return b.Root()
}

// row builds one log line. ListView calls it only for rows near the viewport.
func (app *App) row(i int) ranch.Element {
	if i < 0 || i >= totalLines {
		return nil
	}
	level := levelFor(i)
	source := logSources[i%len(logSources)]
	spans := []ranch.Span{
		{Text: app.timestamp(i), Style: ranch.TextStyle{Color: ranch.ColorBrightBlack}},
		{Text: "  "},
		{Text: fmt.Sprintf("%-5s", level.name), Style: ranch.TextStyle{Color: level.color, Bold: level.bold}},
		{Text: "  "},
		{Text: fmt.Sprintf("%-12s", source), Style: ranch.TextStyle{Color: ranch.ColorCyan}},
		{Text: "  "},
		{Text: messageFor(level, i)},
	}
	return ranch.Spans{Lines: [][]ranch.Span{spans}}
}

func (app *App) timestamp(i int) string {
	stamp := logEpoch.Add(time.Duration(i) * 137 * time.Millisecond)
	if app.width >= 100 {
		return stamp.Format("2006-01-02 15:04:05.000")
	}
	return stamp.Format("15:04:05.000")
}

func levelFor(i int) logLevel {
	n := i + 1
	switch {
	case n%97 == 0:
		return levelError
	case n%23 == 0:
		return levelWarn
	case n%5 == 0:
		return levelDebug
	default:
		return levelInfo
	}
}

func messageFor(level logLevel, i int) string {
	seed := (i%1_000_000)*31 + 7
	switch level.name {
	case "ERROR":
		switch i % 5 {
		case 0:
			return fmt.Sprintf("upstream timeout after %dms (attempt %d)", 250+(seed%9)*125, 1+seed%4)
		case 1:
			return fmt.Sprintf("failed to write segment %d: io timeout", seed%8192)
		case 2:
			return fmt.Sprintf("db-pool host-%02d refused connection", seed%32)
		case 3:
			return fmt.Sprintf("recovered panic in worker-%02d: invalid job", seed%64)
		default:
			return fmt.Sprintf("queue ack failed for batch %d", seed%100000)
		}
	case "WARN":
		switch i % 5 {
		case 0:
			return fmt.Sprintf("slow query took %dms on shard-%02d", 120+seed%800, seed%16)
		case 1:
			return fmt.Sprintf("retry %d for request %d", 1+seed%4, seed%100000)
		case 2:
			return fmt.Sprintf("queue depth %d above soft limit", 500+seed%4500)
		case 3:
			return fmt.Sprintf("cache hit rate %.1f%% below target", 45+float64(seed%2000)/100)
		default:
			return fmt.Sprintf("connection pool at %d%% capacity", 70+seed%30)
		}
	case "DEBUG":
		switch i % 5 {
		case 0:
			return fmt.Sprintf("resolved route %d in 0.%dms", seed%1000, seed%10)
		case 1:
			return fmt.Sprintf("cache lookup miss key=session:%x", seed%0xFFFF)
		case 2:
			return fmt.Sprintf("state transition %d -> %d", seed%32, seed%32)
		case 3:
			return fmt.Sprintf("flush batch rows=%d bytes=%d", 1+seed%500, 512+seed%8192)
		default:
			return fmt.Sprintf("worker heartbeat took %dms", 1+seed%9)
		}
	default:
		switch i % 5 {
		case 0:
			return fmt.Sprintf("request completed status=200 path=/api/v1/orders/%d", seed%100000)
		case 1:
			return fmt.Sprintf("worker processed batch %d in %dms", seed%100000, 4+seed%60)
		case 2:
			return fmt.Sprintf("cache warmed %d keys for shard-%02d", 100+seed%900, seed%16)
		case 3:
			return fmt.Sprintf("connection pool healthy idle=%d active=%d", seed%40, seed%16)
		default:
			return fmt.Sprintf("heartbeat ok peers=%d latency=%dms", 1+seed%5, 1+seed%20)
		}
	}
}

func formatCount(n int) string {
	digits := strconv.Itoa(n)
	if len(digits) <= 3 {
		return digits
	}
	var b strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func main() {
	render, err := ranch.New(ranch.Options{ScreenMode: ranch.AltRenderer, MaxFPS: 30, DisableMouse: false})
	if err != nil {
		fmt.Fprintln(os.Stderr, "builder-log:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()
	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "builder-log:", err)
		os.Exit(1)
	}
}
