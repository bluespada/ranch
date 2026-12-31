//go:build linux

package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/style"
)

// firstFrameApp is the smallest useful ranch app: one Builder tree with a
// header and a fixed number of static text rows. It exists to isolate
// process-startup plus first-render cost from workload behavior.
type firstFrameApp struct {
	builder *ranch.Builder
	rows    int
}

func newFirstFrameApp() *firstFrameApp {
	return &firstFrameApp{builder: ranch.NewBuilder(128), rows: 40}
}

func (a *firstFrameApp) Render() ranch.Element {
	b := a.builder
	b.Reset()
	b.OpenBox(ranch.BoxStyle{Flex: ranch.StyleFlexCol})
	b.AddText(ranch.BuilderTextConfig{Text: "firstframe ready"})
	for i := 0; i < a.rows; i++ {
		b.AddText(ranch.BuilderTextConfig{Text: "static row"})
	}
	b.Close()
	return b.Root()
}

func (a *firstFrameApp) OnKey(key ranch.Key) bool { return false }

func fitText(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if ranch.StringWidth(text) <= width {
		return text
	}
	var b strings.Builder
	used := 0
	for _, r := range text {
		w := ranch.RuneWidth(r)
		if used+w > width {
			break
		}
		b.WriteRune(r)
		used += w
	}
	return b.String()
}

// floodApp produces log lines as fast as a background goroutine can and keeps a
// bounded ring of the latest lines. Pressing j changes visible state, so input
// latency can be measured while the flood runs; p pauses production.
type floodState struct {
	Keys int
}

type floodApp struct {
	Store  *ranch.Store[floodState]
	rt     *ranch.Runtime
	paused atomic.Bool
	closed atomic.Bool
	mu     sync.Mutex
	total  uint64
	ring   [256]string
}

func newFloodApp(rt *ranch.Runtime) *floodApp {
	app := &floodApp{rt: rt}
	app.Store = ranch.NewStore(floodState{})
	return app
}

func (a *floodApp) OnMount() { go a.produce() }

func (a *floodApp) OnUnmount() { a.closed.Store(true) }

func (a *floodApp) produce() {
	for !a.closed.Load() {
		if a.paused.Load() {
			time.Sleep(time.Millisecond)
			continue
		}
		a.mu.Lock()
		base := a.total
		for i := uint64(1); i <= 64; i++ {
			n := base + i
			a.ring[n%uint64(len(a.ring))] = fmt.Sprintf("%08d 2026-01-01T00:00:00Z INFO worker=%d batch=%d payload=ranch-bench-flood-line", n, n%8, n%97)
		}
		a.total = base + 64
		a.mu.Unlock()
		if a.rt != nil {
			a.rt.Wake()
		}
		runtime.Gosched()
	}
}

func (a *floodApp) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyJ:
		a.Store.Update(func(state *floodState) { state.Keys++ })
		return true
	case ranch.KeyP:
		a.paused.Store(!a.paused.Load())
		if a.rt != nil {
			a.rt.Wake()
		}
		return true
	}
	return false
}

func (a *floodApp) Render() ranch.Element {
	size := ranch.TerminalSize()
	width, height := max(size.Width, 1), max(size.Height, 1)
	keys := ranch.Use(a.Store, func(state *floodState) int { return state.Keys })
	a.mu.Lock()
	total := a.total
	visible := max(height-1, 0)
	start := uint64(0)
	if total > uint64(visible) {
		start = total - uint64(visible)
	}
	rows := make([]string, 0, visible)
	for n := start + 1; n <= total && len(rows) < visible; n++ {
		rows = append(rows, a.ring[n%uint64(len(a.ring))])
	}
	a.mu.Unlock()
	children := make([]ranch.Element, 0, height)
	children = append(children, ranch.Text{Child: fitText(fmt.Sprintf("produced=%d keys=%d paused=%t", total, keys, a.paused.Load()), width)})
	for _, row := range rows {
		children = append(children, ranch.Text{Child: fitText(row, width)})
	}
	return ranch.Box{Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol}, Children: children}
}

// animApp advances a frame counter at 60 Hz and paints a full-viewport
// TrueColor grid from it on every frame.
type animState struct {
	Frame int
}

type animApp struct {
	Store *ranch.Store[animState]
	stop  chan struct{}
	once  sync.Once
}

func newAnimApp() *animApp {
	app := &animApp{stop: make(chan struct{})}
	app.Store = ranch.NewStore(animState{})
	return app
}

func (a *animApp) OnMount() {
	go func() {
		ticker := time.NewTicker(time.Second / 60)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				a.Store.Update(func(state *animState) { state.Frame++ })
			case <-a.stop:
				return
			}
		}
	}()
}

func (a *animApp) OnUnmount() {
	a.once.Do(func() { close(a.stop) })
}

func (a *animApp) Render() ranch.Element {
	frame := ranch.Use(a.Store, func(state *animState) int { return state.Frame })
	size := ranch.TerminalSize()
	width, height := max(size.Width, 1), max(size.Height, 1)
	header := ranch.Text{Child: fitText(fmt.Sprintf("frame=%d size=%dx%d", frame, width, height), width)}
	grid := animGrid{frame: frame, width: width, height: max(height-1, 0)}
	return ranch.Box{Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol}, Children: []ranch.Element{header, grid}}
}

type animGrid struct {
	frame         int
	width, height int
}

func (g animGrid) Measure(c ranch.Constraints) ranch.Size {
	w, h := g.width, g.height
	if c.MaxWidth > 0 {
		w = min(w, c.MaxWidth)
	}
	if c.MaxHeight > 0 {
		h = min(h, c.MaxHeight)
	}
	return ranch.Size{Width: w, Height: h}
}

func (g animGrid) Paint(p *ranch.Painter) {
	size := p.Size()
	palette := []rune(" .:-=+*#%@")
	var styles [8]style.Style
	for i := range styles {
		styles[i] = style.Style{
			Fg: style.RGB(byte(30+i*28), byte(120+i*12), byte(240-i*20)),
			Bg: style.RGB(byte(10+i*4), byte(18+i*4), byte(30+i*6)),
		}
	}
	for y := 0; y < size.Height; y++ {
		for x := 0; x < size.Width; x++ {
			idx := (x/6 + y/2 + g.frame/2) % len(styles)
			ch := palette[(x*3+y*5+g.frame)%len(palette)]
			p.Set(x, y, ch, styles[idx])
		}
	}
}

// diffApp toggles exactly one cell with key 1 or 0, and every body cell with f.
type diffState struct {
	Bit    int
	Invert int
}

type diffApp struct {
	Store *ranch.Store[diffState]
}

func newDiffApp() *diffApp {
	app := &diffApp{}
	app.Store = ranch.NewStore(diffState{})
	return app
}

func (a *diffApp) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.Key1:
		a.Store.Update(func(state *diffState) { state.Bit = 1 })
		return true
	case ranch.Key0:
		a.Store.Update(func(state *diffState) { state.Bit = 0 })
		return true
	case ranch.KeyF:
		a.Store.Update(func(state *diffState) { state.Invert ^= 1 })
		return true
	}
	return false
}

func (a *diffApp) Render() ranch.Element {
	bit := ranch.Use(a.Store, func(state *diffState) int { return state.Bit })
	invert := ranch.Use(a.Store, func(state *diffState) int { return state.Invert })
	size := ranch.TerminalSize()
	width, height := max(size.Width, 1), max(size.Height, 1)
	header := ranch.Text{Child: fitText(fmt.Sprintf("bit=%d invert=%d", bit, invert), width)}
	grid := diffGrid{invert: invert, width: width, height: max(height-1, 0)}
	return ranch.Box{Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol}, Children: []ranch.Element{header, grid}}
}

type diffGrid struct {
	invert        int
	width, height int
}

func (g diffGrid) Measure(c ranch.Constraints) ranch.Size {
	w, h := g.width, g.height
	if c.MaxWidth > 0 {
		w = min(w, c.MaxWidth)
	}
	if c.MaxHeight > 0 {
		h = min(h, c.MaxHeight)
	}
	return ranch.Size{Width: w, Height: h}
}

func (g diffGrid) Paint(p *ranch.Painter) {
	size := p.Size()
	st := style.Style{Fg: style.ANSI(10), Bg: style.ANSI(0)}
	for y := 0; y < size.Height; y++ {
		for x := 0; x < size.Width; x++ {
			r := 'a' + rune((x*3+y*7)%26)
			if g.invert == 1 {
				r = 'A' + rune((x*5+y*11)%26)
			}
			p.Set(x, y, r, st)
		}
	}
}

// unicodeApp draws fixed-width rows with CJK, ZWJ emoji, combining marks, and
// bidirectional scripts inside one bordered box.
type unicodeApp struct{}

var unicodeRows = []string{
	"unicode layout torture",
	"cjk: 日本語テキスト 中文 한국어 abc",
	"emoji: 👨‍👩‍👧‍👦 👍🏽 🇺🇸 ok",
	"combining: cafe\u0301 nai\u0308ve a\u0308 ok",
	"bidi: Hello שלום مرحبا world ok",
	"ideographs: 日本語のテキストを描画するテスト",
	"end marker: unicode check done",
}

const unicodeBoxWidth = 64

func (unicodeApp) Render() ranch.Element {
	children := make([]ranch.Element, 0, len(unicodeRows))
	for _, row := range unicodeRows {
		children = append(children, ranch.Text{Child: row})
	}
	height := len(unicodeRows) + 2
	if size := ranch.TerminalSize(); size.Height > 0 && height > size.Height {
		height = size.Height
	}
	box := ranch.Box{
		Style: ranch.BoxStyle{
			Flex:   ranch.StyleFlexCol,
			Width:  unicodeBoxWidth,
			Height: height,
			Border: ranch.BorderOutline{},
		},
		Children: children,
	}
	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Align: ranch.AlignStart},
		Children: []ranch.Element{box},
	}
}

// latencyApp counts key events so the parent can measure the time from a key
// written to the PTY to the screen showing the new count.
type latencyState struct {
	Keys int
}

type latencyApp struct {
	Store *ranch.Store[latencyState]
}

func newLatencyApp() *latencyApp {
	app := &latencyApp{}
	app.Store = ranch.NewStore(latencyState{})
	return app
}

func (a *latencyApp) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease || key.Code != ranch.KeyA {
		return false
	}
	a.Store.Update(func(state *latencyState) { state.Keys++ })
	return true
}

func (a *latencyApp) Render() ranch.Element {
	keys := ranch.Use(a.Store, func(state *latencyState) int { return state.Keys })
	size := ranch.TerminalSize()
	width := max(size.Width, 1)
	return ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol},
		Children: []ranch.Element{
			ranch.Text{Child: fitText(fmt.Sprintf("keys=%d", keys), width)},
			ranch.Text{Child: fitText(fmt.Sprintf("size=%dx%d", size.Width, size.Height), width)},
		},
	}
}

// resizeApp keeps a full-viewport border plus a 30 Hz state tick, so a resize
// storm lands on an app that is already redrawing.
type resizeState struct {
	Ticks int
}

type resizeApp struct {
	Store *ranch.Store[resizeState]
	stop  chan struct{}
	once  sync.Once
}

func newResizeApp() *resizeApp {
	app := &resizeApp{stop: make(chan struct{})}
	app.Store = ranch.NewStore(resizeState{})
	return app
}

func (a *resizeApp) OnMount() {
	go func() {
		ticker := time.NewTicker(time.Second / 30)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				a.Store.Update(func(state *resizeState) { state.Ticks++ })
			case <-a.stop:
				return
			}
		}
	}()
}

func (a *resizeApp) OnUnmount() {
	a.once.Do(func() { close(a.stop) })
}

func (a *resizeApp) Render() ranch.Element {
	ticks := ranch.Use(a.Store, func(state *resizeState) int { return state.Ticks })
	size := ranch.TerminalSize()
	width, height := max(size.Width, 1), max(size.Height, 1)
	return ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: width, Height: height, Border: ranch.BorderOutline{}},
		Children: []ranch.Element{
			ranch.Text{Child: fmt.Sprintf("size=%dx%d tick=%d", width, height, ticks)},
			ranch.Text{Child: "stable border"},
		},
	}
}

// memoryApp memory-maps a fixed-record dataset and renders only the visible
// records, so scrolling touches a constant number of pages regardless of file
// size.
type memState struct {
	Offset int
}

type memoryApp struct {
	Store      *ranch.Store[memState]
	path       string
	recordSize int
	fileSize   int64
	total      int
	data       []byte
	page       atomic.Int64
	openErr    error
}

func newMemoryApp(path string, recordSize int) *memoryApp {
	app := &memoryApp{path: path, recordSize: max(recordSize, 1)}
	app.Store = ranch.NewStore(memState{})
	return app
}

func (a *memoryApp) OnMount() {
	file, err := os.Open(a.path)
	if err != nil {
		a.openErr = err
		return
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		a.openErr = err
		return
	}
	a.fileSize = info.Size()
	a.total = int(a.fileSize) / a.recordSize
	if a.fileSize > 0 {
		data, err := syscall.Mmap(int(file.Fd()), 0, int(a.fileSize), syscall.PROT_READ, syscall.MAP_SHARED)
		if err != nil {
			a.openErr = err
		} else {
			a.data = data
		}
	}
	_ = file.Close()
}

func (a *memoryApp) OnUnmount() {
	if a.data != nil {
		_ = syscall.Munmap(a.data)
		a.data = nil
	}
}

func (a *memoryApp) clamp(offset int) int {
	rows := int(a.page.Load())
	if rows < 1 {
		rows = 1
	}
	maxOffset := max(a.total-rows, 0)
	return min(max(offset, 0), maxOffset)
}

func (a *memoryApp) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	var fn func(offset, page, total int) int
	switch key.Code {
	case ranch.KeyJ:
		fn = func(offset, _, _ int) int { return offset + 1 }
	case ranch.KeyK:
		fn = func(offset, _, _ int) int { return offset - 1 }
	case ranch.KeyD:
		fn = func(offset, page, _ int) int { return offset + max(page, 1) }
	case ranch.KeyU:
		fn = func(offset, page, _ int) int { return offset - max(page, 1) }
	case ranch.KeyG:
		fn = func(_, _, _ int) int { return 0 }
	case ranch.KeyB:
		fn = func(_, _, total int) int { return total }
	default:
		return false
	}
	a.Store.Update(func(state *memState) {
		state.Offset = a.clamp(fn(state.Offset, int(a.page.Load()), a.total))
	})
	return true
}

func (a *memoryApp) Render() ranch.Element {
	size := ranch.TerminalSize()
	width, height := max(size.Width, 1), max(size.Height, 1)
	rows := max(height-1, 1)
	a.page.Store(int64(rows))
	offset := ranch.Use(a.Store, func(state *memState) int { return state.Offset })
	if a.openErr != nil {
		return ranch.Text{Child: fitText("mem error: "+a.openErr.Error(), width)}
	}
	offset = min(max(offset, 0), max(a.total-rows, 0))
	children := make([]ranch.Element, 0, height)
	children = append(children, ranch.Text{Child: fitText(fmt.Sprintf("line=%d total=%d size=%d rec=%d", offset, a.total, a.fileSize, a.recordSize), width)})
	for y := 0; y < rows; y++ {
		idx := offset + y
		text := ""
		if idx < a.total && a.data != nil {
			start := idx * a.recordSize
			end := min(start+a.recordSize, len(a.data))
			text = strings.TrimRight(string(a.data[start:end]), "\r\n\x00 ")
		}
		children = append(children, ranch.Text{Child: fitText(fmt.Sprintf("%08d %s", idx, text), width)})
	}
	return ranch.Box{Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol}, Children: children}
}

func runChild() {
	scenario := os.Getenv("RANCH_BENCH_SCENARIO")
	rend, err := ranch.New(ranch.Options{
		ScreenMode:       ranch.AltRenderer,
		MaxFPS:           60,
		DisableCtrlCExit: true,
		DisableMouse:     true,
		DisableHover:     true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench child:", err)
		os.Exit(2)
	}
	defer func() { _ = rend.Close() }()
	stopTelemetry := startChildTelemetry(func() uint64 { return rend.Frames() })
	if stopTelemetry != nil {
		defer stopTelemetry()
	}

	var app any
	switch scenario {
	case "flood":
		app = newFloodApp(rend)
	case "animation":
		app = newAnimApp()
	case "diff":
		app = newDiffApp()
	case "unicode":
		app = unicodeApp{}
	case "latency":
		app = newLatencyApp()
	case "resize":
		app = newResizeApp()
	case "memory":
		recordSize, _ := strconv.Atoi(os.Getenv("RANCH_BENCH_RECORD"))
		if recordSize <= 0 {
			recordSize = 64
		}
		app = newMemoryApp(os.Getenv("RANCH_BENCH_DATA_FILE"), recordSize)
	case "files":
		app = newFilesApp()
	case "editor":
		app = newEditorApp()
	case "dashboard":
		app = newDashboardApp()
	case "modal":
		app = newModalApp()
	case "palette":
		app = newPaletteApp()
	case "autoscroll":
		app = newAutoscrollApp(rend)
	case "firstframe":
		app = newFirstFrameApp()
	default:
		fmt.Fprintln(os.Stderr, "bench child: unknown scenario", scenario)
		os.Exit(2)
	}
	if err := rend.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "bench child:", err)
		os.Exit(2)
	}
}
