//go:build linux

package main

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/bluespada/ranch"
)

// fitEllipsis clips text to width cells and marks the cut with an ellipsis.
func fitEllipsis(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if ranch.StringWidth(text) <= width {
		return text
	}
	if width == 1 {
		return "…"
	}
	var b strings.Builder
	used := 0
	for _, r := range text {
		w := ranch.RuneWidth(r)
		if used+w > width-1 {
			break
		}
		b.WriteRune(r)
		used += w
	}
	b.WriteRune('…')
	return b.String()
}

func padText(text string, width int) string {
	if w := ranch.StringWidth(text); w < width {
		return text + strings.Repeat(" ", width-w)
	}
	return text
}

// ---- files: a two-pane file manager ----

var benchFileNames = buildBenchFileNames()

func buildBenchFileNames() []string {
	base := []string{
		"README.md",
		"main.go",
		"日本語の資料.txt",
		"🎉-release-notes.md",
		"cafe\u0301-notes.md",
		"very-long-file-name-with-many-segments-0123456789.txt",
	}
	names := make([]string, 0, 200)
	for i := 0; i < 200; i++ {
		names = append(names, fmt.Sprintf("%03d-%s", i, base[i%len(base)]))
	}
	return names
}

func filePreviewLines(name string, index int) []string {
	lines := make([]string, 0, 41)
	lines = append(lines, "preview: "+name)
	for i := 0; i < 40; i++ {
		switch i {
		case 3:
			lines = append(lines, "wide: 日本語テキスト and 🎉 emoji preview line")
		case 4:
			lines = append(lines, "long: "+strings.Repeat("preview ", 20)+"tail")
		default:
			lines = append(lines, fmt.Sprintf("line %02d of %03d: content for %s", i, index, name))
		}
	}
	return lines
}

type filesState struct {
	Cursor int
}

type filesApp struct {
	Store    *ranch.Store[filesState]
	Offset   *ranch.Store[int]
	viewRows int
}

func newFilesApp() *filesApp {
	app := &filesApp{Offset: ranch.NewStore(0)}
	app.Store = ranch.NewStore(filesState{})
	return app
}

func (a *filesApp) syncOffset() {
	if a.Offset == nil {
		return
	}
	cursor := a.Store.Get().Cursor
	rows := max(a.viewRows, 1)
	offset := a.Offset.Get()
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+rows {
		offset = cursor - rows + 1
	}
	offset = min(max(offset, 0), max(len(benchFileNames)-rows, 0))
	if offset != a.Offset.Get() {
		a.Offset.Set(offset)
	}
}

func (a *filesApp) move(delta int) {
	a.Store.Update(func(state *filesState) {
		state.Cursor = min(max(state.Cursor+delta, 0), len(benchFileNames)-1)
	})
	a.syncOffset()
}

func (a *filesApp) jump(cursor int) {
	a.Store.Update(func(state *filesState) {
		state.Cursor = min(max(cursor, 0), len(benchFileNames)-1)
	})
	a.syncOffset()
}

func (a *filesApp) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease || key.Mods.Contains(ranch.ModCtrl) || key.Mods.Contains(ranch.ModAlt) {
		return false
	}
	switch key.Code {
	case ranch.KeyDown, ranch.KeyJ:
		a.move(1)
	case ranch.KeyUp, ranch.KeyK:
		a.move(-1)
	case ranch.KeyG:
		if key.Text == "G" || key.Mods.Contains(ranch.ModShift) {
			a.jump(len(benchFileNames) - 1)
		} else {
			a.jump(0)
		}
	case ranch.KeyHome:
		a.jump(0)
	case ranch.KeyEnd:
		a.jump(len(benchFileNames) - 1)
	default:
		return false
	}
	return true
}

func (a *filesApp) Render() ranch.Element {
	cursor := ranch.Use(a.Store, func(state *filesState) int { return state.Cursor })
	offset := ranch.Use(a.Offset, func(value *int) int { return *value })
	size := ranch.TerminalSize()
	width, height := max(size.Width, 20), max(size.Height, 4)
	cursor = min(max(cursor, 0), len(benchFileNames)-1)
	bodyRows := max(height-2, 1)
	a.viewRows = bodyRows
	leftWidth := min(max(width/3, 20), 34)
	rightWidth := max(width-leftWidth-1, 1)
	selected := benchFileNames[cursor]

	header := ranch.Text{
		Style: ranch.TextStyle{Bold: true},
		Child: fitText(fmt.Sprintf("files count=%d cursor=%d offset=%d selected=%s", len(benchFileNames), cursor, offset, selected), width),
	}

	left := ranch.ListView{
		Style:     ranch.ScrollStyle{Width: leftWidth, Height: bodyRows, ScrollBar: ranch.ScrollBarThin},
		Count:     len(benchFileNames),
		RowHeight: 1,
		Offset:    a.Offset,
		Row: func(i int) ranch.Element {
			marker := "  "
			if i == cursor {
				marker = "> "
			}
			name := fitEllipsis(benchFileNames[i], max(leftWidth-3, 1))
			return ranch.Text{Child: marker + name}
		},
	}

	preview := filePreviewLines(selected, cursor)
	innerRows := max(bodyRows-2, 1)
	previewChildren := make([]ranch.Element, 0, min(len(preview), innerRows))
	for _, line := range preview {
		if len(previewChildren) >= innerRows {
			break
		}
		previewChildren = append(previewChildren, ranch.Text{
			Style: ranch.TextStyle{Wrap: ranch.WrapStyle{Overflow: ranch.TextOverflowClip}},
			Child: line,
		})
	}
	right := ranch.Box{
		Style: ranch.BoxStyle{
			Width:   rightWidth,
			Height:  bodyRows,
			Flex:    ranch.StyleFlexCol,
			Border:  ranch.BorderOutline{},
			Padding: ranch.Padding{Left: 1, Right: 1},
		},
		Children: previewChildren,
	}

	body := ranch.Box{
		Style:    ranch.BoxStyle{Width: width, Height: bodyRows},
		Children: []ranch.Element{ranch.Split{Axis: ranch.SplitHorizontal, Size: leftWidth, Min: 16, Max: 44, First: left, Second: right}},
	}

	footer := ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: fitText("j/k move  g/G top/end  q quit", width)}

	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: width, Height: height},
		Children: []ranch.Element{header, body, footer},
	}
}

// ---- editor: a syntax-highlighted text editor with a line-number gutter ----

var benchEditorLines = buildEditorLines()

func buildEditorLines() []string {
	lines := make([]string, 300)
	for i := range lines {
		switch i % 7 {
		case 0:
			lines[i] = fmt.Sprintf("func worker%02d(ctx context.Context) error {", i)
		case 1:
			lines[i] = fmt.Sprintf("    if err := step%02d(ctx); err != nil {", i)
		case 2:
			lines[i] = `        return fmt.Errorf("worker step failed: %w", err)`
		case 3:
			lines[i] = "    }"
		case 4:
			lines[i] = fmt.Sprintf("    log.Printf(\"worker %d done 日本語コメント\")", i)
		case 5:
			lines[i] = "    return nil"
		default:
			lines[i] = "}"
		}
	}
	return lines
}

type editorState struct {
	Lines    []string
	Line     int
	Col      int
	Insert   bool
	Revision int
}

type editorApp struct {
	Store    *ranch.Store[editorState]
	Offset   *ranch.Store[int]
	viewRows int
}

func newEditorApp() *editorApp {
	app := &editorApp{Offset: ranch.NewStore(0)}
	app.Store = ranch.NewStore(editorState{Lines: buildEditorLines()})
	return app
}

func (a *editorApp) syncOffset() {
	state := a.Store.Get()
	cursor := state.Line
	rows := max(a.viewRows, 1)
	offset := a.Offset.Get()
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+rows {
		offset = cursor - rows + 1
	}
	offset = min(max(offset, 0), max(len(state.Lines)-rows, 0))
	if offset != a.Offset.Get() {
		a.Offset.Set(offset)
	}
}

func (a *editorApp) moveLine(delta int) {
	a.Store.Update(func(state *editorState) {
		state.Line = min(max(state.Line+delta, 0), len(state.Lines)-1)
		runes := []rune(state.Lines[state.Line])
		state.Col = min(max(state.Col, 0), len(runes))
	})
	a.syncOffset()
}

func (a *editorApp) jumpLine(line int) {
	a.Store.Update(func(state *editorState) {
		if line < 0 {
			line = len(state.Lines) - 1
		}
		state.Line = min(max(line, 0), len(state.Lines)-1)
		runes := []rune(state.Lines[state.Line])
		state.Col = min(max(state.Col, 0), len(runes))
	})
	a.syncOffset()
}

func (a *editorApp) moveCol(delta int) {
	a.Store.Update(func(state *editorState) {
		runes := []rune(state.Lines[state.Line])
		state.Col = min(max(state.Col+delta, 0), len(runes))
	})
}

func (a *editorApp) setInsert(insert bool) {
	a.Store.Update(func(state *editorState) { state.Insert = insert })
}

func (a *editorApp) insertText(text string) {
	if text == "" {
		return
	}
	a.Store.Update(func(state *editorState) {
		runes := []rune(state.Lines[state.Line])
		col := min(max(state.Col, 0), len(runes))
		added := []rune(text)
		next := make([]rune, 0, len(runes)+len(added))
		next = append(next, runes[:col]...)
		next = append(next, added...)
		next = append(next, runes[col:]...)
		state.Lines[state.Line] = string(next)
		state.Col = col + len(added)
		state.Revision++
	})
}

func (a *editorApp) backspace() {
	a.Store.Update(func(state *editorState) {
		runes := []rune(state.Lines[state.Line])
		col := min(max(state.Col, 0), len(runes))
		if col == 0 {
			return
		}
		next := append(runes[:col-1], runes[col:]...)
		state.Lines[state.Line] = string(next)
		state.Col = col - 1
		state.Revision++
	})
}

func (a *editorApp) newline() {
	a.Store.Update(func(state *editorState) {
		runes := []rune(state.Lines[state.Line])
		col := min(max(state.Col, 0), len(runes))
		head := string(runes[:col])
		tail := string(runes[col:])
		next := make([]string, 0, len(state.Lines)+1)
		next = append(next, state.Lines[:state.Line]...)
		next = append(next, head, tail)
		next = append(next, state.Lines[state.Line+1:]...)
		state.Lines = next
		state.Line++
		state.Col = 0
		state.Revision++
	})
	a.syncOffset()
}

func (a *editorApp) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease {
		return false
	}
	if key.Mods.Contains(ranch.ModCtrl) || key.Mods.Contains(ranch.ModAlt) {
		return false
	}
	if a.Store.Get().Insert {
		switch key.Code {
		case ranch.KeyEsc:
			a.setInsert(false)
		case ranch.KeyBackspace:
			a.backspace()
		case ranch.KeyEnter:
			a.newline()
		case ranch.KeyLeft:
			a.moveCol(-1)
		case ranch.KeyRight:
			a.moveCol(1)
		case ranch.KeyUp:
			a.moveLine(-1)
		case ranch.KeyDown:
			a.moveLine(1)
		default:
			if key.Text != "" && key.Code >= 0x20 {
				a.insertText(key.Text)
			} else {
				return false
			}
		}
		return true
	}
	switch key.Code {
	case ranch.KeyDown, ranch.KeyJ:
		a.moveLine(1)
	case ranch.KeyUp, ranch.KeyK:
		a.moveLine(-1)
	case ranch.KeyLeft, ranch.KeyH:
		a.moveCol(-1)
	case ranch.KeyRight, ranch.KeyL:
		a.moveCol(1)
	case ranch.KeyG:
		if key.Text == "G" || key.Mods.Contains(ranch.ModShift) {
			a.jumpLine(-1)
		} else {
			a.jumpLine(0)
		}
	case ranch.KeyHome:
		a.jumpLine(0)
	case ranch.KeyEnd:
		a.jumpLine(-1)
	case ranch.KeyI:
		a.setInsert(true)
	default:
		return false
	}
	return true
}

func (a *editorApp) Render() ranch.Element {
	line := ranch.Use(a.Store, func(current *editorState) int { return current.Line })
	col := ranch.Use(a.Store, func(current *editorState) int { return current.Col })
	insert := ranch.Use(a.Store, func(current *editorState) bool { return current.Insert })
	_ = ranch.Use(a.Store, func(current *editorState) int { return current.Revision })
	offset := ranch.Use(a.Offset, func(value *int) int { return *value })
	size := ranch.TerminalSize()
	width, height := max(size.Width, 20), max(size.Height, 4)
	bodyRows := max(height-2, 1)
	a.viewRows = bodyRows
	lines := a.Store.Get().Lines
	mode := "normal"
	if insert {
		mode = "insert"
	}
	header := ranch.Text{
		Style: ranch.TextStyle{Bold: true},
		Child: fitText(fmt.Sprintf("editor lines=%d line=%d col=%d top=%d mode=%s", len(lines), line, col, offset, mode), width),
	}
	list := ranch.ListView{
		Style:     ranch.ScrollStyle{Width: width, Height: bodyRows},
		Count:     len(lines),
		RowHeight: 1,
		Offset:    a.Offset,
		Row: func(i int) ranch.Element {
			text := ""
			if i >= 0 && i < len(lines) {
				text = lines[i]
			}
			gutter := fmt.Sprintf("%4d │ ", i+1)
			return ranch.Spans{
				Lines: [][]ranch.Span{{
					{Text: gutter, Style: ranch.TextStyle{Dim: true}},
					{Text: text},
				}},
			}
		},
	}
	footer := ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: fitText("i insert  esc normal  j/k move  g/G top/end  q quit", width)}
	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: width, Height: height},
		Children: []ranch.Element{header, list, footer},
	}
}

// ---- dashboard: a process and CPU monitor ----

const (
	dashboardProcCount = 120
	dashboardCoreCount = 8
	dashboardBarWidth  = 16
)

var benchProcNames = []string{
	"ranchd", "waybar", "tmux", "nvim", "go", "postgres", "redis", "dockerd",
	"containerd", "node", "bun", "python", "cargo", "rustc", "cron", "systemd",
}

type dashboardState struct {
	Tick   int
	Cursor int
}

type dashboardProc struct {
	PID  int
	Name string
	CPU  int
	Mem  float64
}

type dashboardApp struct {
	Store    *ranch.Store[dashboardState]
	Offset   *ranch.Store[int]
	stop     chan struct{}
	once     sync.Once
	viewRows int
}

func newDashboardApp() *dashboardApp {
	app := &dashboardApp{Offset: ranch.NewStore(0), stop: make(chan struct{})}
	app.Store = ranch.NewStore(dashboardState{})
	return app
}

func (a *dashboardApp) OnMount() {
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				a.Store.Update(func(state *dashboardState) { state.Tick++ })
			case <-a.stop:
				return
			}
		}
	}()
}

func (a *dashboardApp) OnUnmount() {
	a.once.Do(func() { close(a.stop) })
}

func dashboardProcs(tick int) []dashboardProc {
	procs := make([]dashboardProc, dashboardProcCount)
	for i := range procs {
		procs[i] = dashboardProc{
			PID:  1000 + i,
			Name: benchProcNames[i%len(benchProcNames)],
			CPU:  (i*7 + tick*13) % 100,
			Mem:  float64((i*11+tick*3)%4096) / 40.0,
		}
	}
	return procs
}

func dashboardCoreRow(core, tick int) (string, int) {
	pct := (core*17 + tick*7) % 101
	filled := pct * dashboardBarWidth / 100
	bar := strings.Repeat("█", filled) + strings.Repeat("░", dashboardBarWidth-filled)
	return fmt.Sprintf("cpu%d [%s] %02d%%", core, bar, pct), pct
}

func (a *dashboardApp) syncOffset() {
	cursor := a.Store.Get().Cursor
	rows := max(a.viewRows, 1)
	offset := a.Offset.Get()
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+rows {
		offset = cursor - rows + 1
	}
	offset = min(max(offset, 0), max(dashboardProcCount-rows, 0))
	if offset != a.Offset.Get() {
		a.Offset.Set(offset)
	}
}

func (a *dashboardApp) move(delta int) {
	a.Store.Update(func(state *dashboardState) {
		state.Cursor = min(max(state.Cursor+delta, 0), dashboardProcCount-1)
	})
	a.syncOffset()
}

func (a *dashboardApp) jump(cursor int) {
	a.Store.Update(func(state *dashboardState) {
		state.Cursor = min(max(cursor, 0), dashboardProcCount-1)
	})
	a.syncOffset()
}

func (a *dashboardApp) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease || key.Mods.Contains(ranch.ModCtrl) || key.Mods.Contains(ranch.ModAlt) {
		return false
	}
	switch key.Code {
	case ranch.KeyDown, ranch.KeyJ:
		a.move(1)
	case ranch.KeyUp, ranch.KeyK:
		a.move(-1)
	case ranch.KeyG:
		if key.Text == "G" || key.Mods.Contains(ranch.ModShift) {
			a.jump(dashboardProcCount - 1)
		} else {
			a.jump(0)
		}
	case ranch.KeyHome:
		a.jump(0)
	case ranch.KeyEnd:
		a.jump(dashboardProcCount - 1)
	default:
		return false
	}
	return true
}

func (a *dashboardApp) Render() ranch.Element {
	tick := ranch.Use(a.Store, func(state *dashboardState) int { return state.Tick })
	cursor := ranch.Use(a.Store, func(state *dashboardState) int { return state.Cursor })
	offset := ranch.Use(a.Offset, func(value *int) int { return *value })
	size := ranch.TerminalSize()
	width, height := max(size.Width, 50), max(size.Height, 6)
	bodyRows := max(height-2, 1)
	leftWidth := 28
	rightWidth := max(width-leftWidth-1, 1)
	listRows := max(bodyRows-1, 1)
	a.viewRows = listRows
	cursor = min(max(cursor, 0), dashboardProcCount-1)
	procs := dashboardProcs(tick)
	selectedPID := procs[cursor].PID

	header := ranch.Text{
		Style: ranch.TextStyle{Bold: true},
		Child: fitText(fmt.Sprintf("dashboard tick=%d cursor=%d selected_pid=%d offset=%d", tick, cursor, selectedPID, offset), width),
	}

	cores := make([]ranch.Element, 0, dashboardCoreCount)
	for core := 0; core < dashboardCoreCount && core < bodyRows; core++ {
		row, pct := dashboardCoreRow(core, tick)
		rowStyle := ranch.TextStyle{Color: ranch.ColorGreen}
		if pct >= 70 {
			rowStyle.Color = ranch.ColorRed
		} else if pct >= 40 {
			rowStyle.Color = ranch.ColorYellow
		}
		cores = append(cores, ranch.Text{Style: rowStyle, Child: row})
	}
	left := ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: leftWidth, Height: bodyRows},
		Children: cores,
	}

	colHeader := ranch.Text{Style: ranch.TextStyle{Dim: true, Bold: true}, Child: fitText("  PID  COMMAND      CPU%  MEM%", rightWidth)}
	list := ranch.ListView{
		Style:     ranch.ScrollStyle{Width: rightWidth, Height: listRows, ScrollBar: ranch.ScrollBarThin},
		Count:     len(procs),
		RowHeight: 1,
		Offset:    a.Offset,
		Row: func(i int) ranch.Element {
			marker := "  "
			if i == cursor {
				marker = "> "
			}
			proc := procs[i]
			text := fmt.Sprintf("%s%04d %-10s %3d%% %4.1f%%", marker, proc.PID, proc.Name, proc.CPU, proc.Mem)
			return ranch.Text{Child: fitText(text, rightWidth)}
		},
	}
	right := ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: rightWidth, Height: bodyRows},
		Children: []ranch.Element{colHeader, list},
	}

	body := ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: 1, Width: width, Height: bodyRows},
		Children: []ranch.Element{left, right},
	}
	footer := ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: fitText("j/k select  g/G top/end  q quit", width)}

	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: width, Height: height},
		Children: []ranch.Element{header, body, footer},
	}
}

// ---- palette: a command palette driven by ListView's built-in cursor keys ----

var benchPaletteCommands = buildPaletteCommands()

func buildPaletteCommands() []string {
	verbs := []string{"open", "close", "search", "replace", "format", "build", "test", "deploy"}
	nouns := []string{"file", "project", "buffer", "symbol", "branch", "container", "release", "config"}
	commands := make([]string, 0, 80)
	for i := 0; i < 80; i++ {
		commands = append(commands, fmt.Sprintf("%s-%s-%02d", verbs[i%len(verbs)], nouns[(i/8)%len(nouns)], i))
	}
	return commands
}

type paletteApp struct {
	Cursor *ranch.Store[int]
	Offset *ranch.Store[int]
}

func newPaletteApp() *paletteApp {
	return &paletteApp{Cursor: ranch.NewStore(0), Offset: ranch.NewStore(0)}
}

func (a *paletteApp) Render() ranch.Element {
	cursor := ranch.Use(a.Cursor, func(value *int) int { return *value })
	offset := ranch.Use(a.Offset, func(value *int) int { return *value })
	size := ranch.TerminalSize()
	width, height := max(size.Width, 40), max(size.Height, 12)
	listHeight := 8
	header := ranch.Text{
		Style: ranch.TextStyle{Bold: true},
		Child: fitText(fmt.Sprintf("palette cursor=%d offset=%d items=%d", cursor, offset, len(benchPaletteCommands)), width),
	}
	list := ranch.ListView{
		Style:        ranch.ScrollStyle{Width: min(width-2, 60), Height: listHeight, ScrollBar: ranch.ScrollBarThin},
		Count:        len(benchPaletteCommands),
		RowHeight:    1,
		Cursor:       a.Cursor,
		Offset:       a.Offset,
		CenterCursor: true,
		Row: func(i int) ranch.Element {
			marker := "  "
			if i == a.Cursor.Get() {
				marker = "> "
			}
			return ranch.Text{Child: marker + benchPaletteCommands[i]}
		},
	}
	pane := ranch.Box{
		Style:    ranch.BoxStyle{Width: min(width, 62), Height: listHeight + 2, Border: ranch.BorderOutline{}},
		Children: []ranch.Element{list},
	}
	footer := ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: fitText("up/down select  enter run  esc close", width)}
	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: width, Height: height},
		Children: []ranch.Element{header, pane, footer},
	}
}

// ---- autoscroll: a pager that advances its offset from a ticker ----

type autoscrollApp struct {
	rt     *ranch.Runtime
	Title  *ranch.Store[string]
	Offset *ranch.Store[int]
	stop   chan struct{}
	once   sync.Once
}

func newAutoscrollApp(rt *ranch.Runtime) *autoscrollApp {
	app := &autoscrollApp{
		rt:     rt,
		Title:  ranch.NewStore("release notes"),
		Offset: ranch.NewStore(0),
		stop:   make(chan struct{}),
	}
	return app
}

const autoscrollLineCount = 100

func (a *autoscrollApp) OnMount() {
	go func() {
		// Hold the first tick until the parent has sampled the initial screen.
		select {
		case <-time.After(150 * time.Millisecond):
		case <-a.stop:
			return
		}
		ticker := time.NewTicker(15 * time.Millisecond)
		defer ticker.Stop()
		for i := 0; i < 12; i++ {
			select {
			case <-ticker.C:
				a.Offset.Set(a.Offset.Get() + 1)
				if a.rt != nil {
					a.rt.Wake()
				}
			case <-a.stop:
				return
			}
		}
	}()
}

func (a *autoscrollApp) OnUnmount() {
	a.once.Do(func() { close(a.stop) })
}

func (a *autoscrollApp) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease || key.Mods != 0 {
		return false
	}
	switch key.Code {
	case ranch.KeyJ:
		a.Offset.Set(a.Offset.Get() + 1)
	case ranch.KeyK:
		a.Offset.Set(max(a.Offset.Get()-1, 0))
	default:
		return false
	}
	return true
}

func (a *autoscrollApp) Render() ranch.Element {
	title := ranch.Use(a.Title, func(value *string) string { return *value })
	offset := a.Offset.Get()
	size := ranch.TerminalSize()
	width, height := max(size.Width, 30), max(size.Height, 8)
	bodyRows := max(height-2, 1)
	header := ranch.Text{
		Style: ranch.TextStyle{Bold: true},
		Child: fitText(fmt.Sprintf("autoscroll title=%s offset=%d lines=%d", title, offset, autoscrollLineCount), width),
	}
	list := ranch.ListView{
		Style:     ranch.ScrollStyle{Width: width, Height: bodyRows},
		Count:     autoscrollLineCount,
		RowHeight: 1,
		Offset:    a.Offset,
		Row:       func(i int) ranch.Element { return ranch.Text{Child: fmt.Sprintf("row %03d %s", i, title)} },
	}
	footer := ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: fitText("ticker advances the offset; j/k move it", width)}
	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: width, Height: height},
		Children: []ranch.Element{header, list, footer},
	}
}

// ---- modal: a deployment list with a filter modal and focused input ----

var benchDeployNames = buildDeployNames()

func buildDeployNames() []string {
	prefixes := []string{"api-gateway", "billing-worker", "web-frontend", "db-migrate", "search-indexer", "auth-proxy"}
	names := make([]string, 0, 60)
	for i := 0; i < 60; i++ {
		names = append(names, fmt.Sprintf("%s-%02d", prefixes[i%len(prefixes)], i))
	}
	return names
}

func filteredDeploys(filter string) []string {
	if filter == "" {
		return benchDeployNames
	}
	query := strings.ToLower(filter)
	out := make([]string, 0, len(benchDeployNames))
	for _, name := range benchDeployNames {
		if strings.Contains(strings.ToLower(name), query) {
			out = append(out, name)
		}
	}
	return out
}

type modalState struct {
	Filter string
	Cursor int
}

type modalApp struct {
	Store    *ranch.Store[modalState]
	Offset   *ranch.Store[int]
	viewRows int
}

func newModalApp() *modalApp {
	app := &modalApp{Offset: ranch.NewStore(0)}
	app.Store = ranch.NewStore(modalState{})
	return app
}

type filterModal struct {
	Store    *ranch.Store[modalState]
	Original string
}

func (m *filterModal) cancel() {
	m.Store.Update(func(state *modalState) {
		state.Filter = m.Original
		state.Cursor = 0
	})
}

func (m *filterModal) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyEnter:
		ranch.Pop(nil)
	case ranch.KeyEsc:
		m.cancel()
		ranch.Pop(nil)
	default:
		// Consume navigation and modifier keys so they do not reach the list.
	}
	return true
}

func (m *filterModal) Render() ranch.Element {
	filter := ranch.Use(m.Store, func(state *modalState) string { return state.Filter })
	return ranch.Box{
		Style: ranch.BoxStyle{
			Width:   44,
			Padding: ranch.Padding{Left: 1, Right: 1},
			Border:  ranch.BorderOutline{},
		},
		Children: []ranch.Element{
			ranch.Text{Style: ranch.TextStyle{Bold: true}, Child: "filter deployments"},
			ranch.Input{
				Value:       filter,
				Placeholder: "type to filter",
				Focused:     true,
				OnChange: func(value string) {
					m.Store.Update(func(state *modalState) {
						state.Filter = value
						state.Cursor = 0
					})
				},
			},
			ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "enter apply  esc cancel"},
		},
	}
}

func (a *modalApp) syncOffset(items int) {
	cursor := a.Store.Get().Cursor
	rows := max(a.viewRows, 1)
	offset := a.Offset.Get()
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+rows {
		offset = cursor - rows + 1
	}
	offset = min(max(offset, 0), max(items-rows, 0))
	if offset != a.Offset.Get() {
		a.Offset.Set(offset)
	}
}

func (a *modalApp) move(delta int) {
	items := len(filteredDeploys(a.Store.Get().Filter))
	a.Store.Update(func(state *modalState) {
		state.Cursor = min(max(state.Cursor+delta, 0), max(items-1, 0))
	})
	a.syncOffset(items)
}

func (a *modalApp) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease {
		return false
	}
	if key.Mods.Contains(ranch.ModCtrl) || key.Mods.Contains(ranch.ModAlt) {
		return false
	}
	switch key.Code {
	case ranch.KeyDown, ranch.KeyJ:
		a.move(1)
	case ranch.KeyUp, ranch.KeyK:
		a.move(-1)
	case ranch.KeyG:
		if key.Text == "G" || key.Mods.Contains(ranch.ModShift) {
			items := len(filteredDeploys(a.Store.Get().Filter))
			a.Store.Update(func(state *modalState) { state.Cursor = max(items-1, 0) })
			a.syncOffset(items)
		} else {
			a.Store.Update(func(state *modalState) { state.Cursor = 0 })
			a.syncOffset(len(filteredDeploys(a.Store.Get().Filter)))
		}
	case '/':
		ranch.ShowModal(ranch.Modal{Content: &filterModal{Store: a.Store, Original: a.Store.Get().Filter}})
	default:
		return false
	}
	return true
}

func (a *modalApp) Render() ranch.Element {
	filter := ranch.Use(a.Store, func(state *modalState) string { return state.Filter })
	cursor := ranch.Use(a.Store, func(state *modalState) int { return state.Cursor })
	_ = ranch.Use(a.Offset, func(value *int) int { return *value })
	size := ranch.TerminalSize()
	width, height := max(size.Width, 40), max(size.Height, 6)
	bodyRows := max(height-2, 1)
	a.viewRows = bodyRows
	items := filteredDeploys(filter)
	cursor = min(max(cursor, 0), max(len(items)-1, 0))
	shown := ""
	if cursor < len(items) {
		shown = items[cursor]
	}

	header := ranch.Text{
		Style: ranch.TextStyle{Bold: true},
		Child: fitText(fmt.Sprintf("deploy filter=%q cursor=%d shown=%d total=%d selected=%s", filter, cursor, len(items), len(benchDeployNames), shown), width),
	}

	var content ranch.Element
	if len(items) == 0 {
		content = ranch.Box{
			Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: width, Height: bodyRows},
			Children: []ranch.Element{ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "no matches for " + filter}},
		}
	} else {
		content = ranch.ListView{
			Style:     ranch.ScrollStyle{Width: width, Height: bodyRows, ScrollBar: ranch.ScrollBarThin},
			Count:     len(items),
			RowHeight: 1,
			Offset:    a.Offset,
			Row: func(i int) ranch.Element {
				marker := "  "
				if i == cursor {
					marker = "> "
				}
				return ranch.Text{Child: marker + items[i]}
			},
		}
	}
	footer := ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: fitText("j/k move  / filter  q quit", width)}
	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: width, Height: height},
		Children: []ranch.Element{header, content, footer},
	}
}
