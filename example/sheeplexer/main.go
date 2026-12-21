// Command sheeplexer embeds pty-backed shells in a split view on the alternate
// screen. Ctrl+B is the prefix: c makes a tab, n/p switch tabs, a autotiles,
// v/h split, x closes, and o or the arrows move focus. PgUp/PgDn scroll.
//
// Click to focus a pane and drag a divider. q quits.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/bluespada/ranch"
)

const barBackground = "#1E2228"

func clamp(value, low, high int) int {
	if high < low {
		high = low
	}
	return min(max(value, low), high)
}

func fitText(text string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}
	if width == 1 {
		return "…"
	}
	return string(runes[:width-1]) + "…"
}

// AppState is the component state.
type AppState struct {
	Tab    int
	Focus  int
	Prefix bool
	Draw   int
}

// tile is one node of a tab's split tree. A leaf holds one pane; a split node
// places its children side by side when vertical and stacks them otherwise.
type tile struct {
	pane     *pane
	first    *tile
	second   *tile
	vertical bool
	split    int
	w, h     int
}

// tab is one group of panes with its own focus and split tree.
type tab struct {
	root  *tile
	panes []*pane
	focus int
}

// App owns the tabs, panes, and split tree.
type App struct {
	Store *ranch.Store[AppState]
	tabs  []*tab
	shell string
	// spawnMu guards closed and pending panes while shell creation runs off the
	// render goroutine.
	spawnMu sync.Mutex
	closed  bool
	pending map[*pane]struct{}
	// opsMu guards tree operations queued by worker goroutines.
	opsMu sync.Mutex
	ops   []func(*AppState)
}

// NewApp prepares the app; OnMount starts the first shell pane.
func NewApp(shell string) *App {
	return &App{
		Store: ranch.NewStore(AppState{}),
		shell: shell,
	}
}

// OnMount starts the first shell pane off the render goroutine.
func (app *App) OnMount() {
	app.spawnPane("1", func(p *pane, state *AppState) bool {
		app.tabs = []*tab{{root: &tile{pane: p}, panes: []*pane{p}}}
		state.Tab = 0
		state.Focus = 0
		state.Prefix = false
		return true
	})
}

// spawnPane starts a shell on a worker goroutine and attaches the ready pane
// through a state mutation on the render goroutine.
func (app *App) spawnPane(title string, attach func(*pane, *AppState) bool) {
	ranch.Go(func() {
		p := newPane(title, app.shell)
		app.spawnMu.Lock()
		if app.closed {
			app.spawnMu.Unlock()
			p.close()
			return
		}
		if app.pending == nil {
			app.pending = make(map[*pane]struct{})
		}
		app.pending[p] = struct{}{}
		app.spawnMu.Unlock()
		app.queue(func(state *AppState) {
			app.spawnMu.Lock()
			if app.closed {
				delete(app.pending, p)
				app.spawnMu.Unlock()
				p.close()
				return
			}
			if _, ok := app.pending[p]; !ok {
				app.spawnMu.Unlock()
				return
			}
			delete(app.pending, p)
			app.spawnMu.Unlock()
			if !attach(p, state) {
				p.close()
				return
			}
			app.watch(p)
			state.Draw++
		})
	})
}

// queue schedules a tree mutation for the render goroutine and wakes the loop.
func (app *App) queue(fn func(*AppState)) {
	app.opsMu.Lock()
	app.ops = append(app.ops, fn)
	app.opsMu.Unlock()
	app.Store.Update(func(state *AppState) { state.Draw++ })
}

// drainOps runs queued tree mutations on the render goroutine.
func (app *App) drainOps() {
	app.opsMu.Lock()
	ops := app.ops
	app.ops = nil
	app.opsMu.Unlock()
	if len(ops) == 0 {
		return
	}
	app.Store.Update(func(state *AppState) {
		for _, op := range ops {
			op(state)
		}
		state.Draw++
	})
}

// tabAt reports the tab at index, clamped to the tab list.
func (app *App) tabAt(index int) *tab {
	if len(app.tabs) == 0 {
		return &tab{}
	}
	return app.tabs[clamp(index, 0, len(app.tabs)-1)]
}

func (app *App) currentTab() *tab {
	return app.tabAt(app.Store.Get().Tab)
}

func (app *App) currentPanes() []*pane {
	return app.currentTab().panes
}

// saveActive stores the active tab's focus before switching away.
func (app *App) saveActive() {
	app.currentTab().focus = app.Store.Get().Focus
}

// watch forwards pty output into the screen and wakes the frame loop.
func (app *App) watch(p *pane) {
	if p.session == nil {
		return
	}
	ranch.Go(func() {
		buffer := make([]byte, 32*1024)
		for {
			n, err := p.session.Read(buffer)
			if n > 0 {
				if replies := p.screen.Feed(buffer[:n]); len(replies) > 0 && p.session != nil {
					_ = p.session.Write(replies)
				}
				p.Store.Update(func(state *PaneState) { state.Draw++ })
			}
			if err != nil {
				app.queue(func(state *AppState) {
					if !app.removePane(state, p) {
						app.respawnPane(p)
					}
					state.Draw++
				})
				return
			}
		}
	})
}

// OnUnmount marks the app closed, drops pending spawns, and closes every pty
// session.
func (app *App) OnUnmount() {
	app.spawnMu.Lock()
	app.closed = true
	pending := make([]*pane, 0, len(app.pending))
	for p := range app.pending {
		pending = append(pending, p)
	}
	app.pending = nil
	app.spawnMu.Unlock()
	for _, p := range pending {
		p.close()
	}
	for _, t := range app.tabs {
		for _, p := range t.panes {
			p.close()
		}
	}
}

// autotile splits the focused pane along its longer visual axis.
func (app *App) autotile() {
	vertical := true
	t := app.currentTab()
	if target := app.active(); target != nil {
		if leaf := findTile(t.root, target); leaf != nil && leaf.w > 0 && leaf.h > 0 {
			vertical = leaf.w > leaf.h*2
		}
	}
	app.split(vertical)
}

func (app *App) split(vertical bool) {
	t := app.currentTab()
	if len(t.panes) >= 4 {
		return
	}
	target := app.active()
	if target == nil {
		return
	}
	app.spawnPane("", func(p *pane, state *AppState) bool {
		if !containsTab(app.tabs, t) || len(t.panes) >= 4 {
			return false
		}
		leaf := findTile(t.root, target)
		if leaf == nil || leaf.pane != target {
			return false
		}
		old := &tile{pane: target, w: leaf.w, h: leaf.h}
		leaf.pane = nil
		leaf.first = old
		leaf.second = &tile{pane: p}
		leaf.vertical = vertical
		leaf.split = 0
		t.panes = append(t.panes, p)
		p.title = fmt.Sprintf("%d", len(t.panes))
		state.Focus = len(t.panes) - 1
		state.Prefix = false
		return true
	})
}

func containsTab(tabs []*tab, target *tab) bool {
	for _, t := range tabs {
		if t == target {
			return true
		}
	}
	return false
}

func (app *App) newTab() {
	app.saveActive()
	app.spawnPane("1", func(p *pane, state *AppState) bool {
		app.tabs = append(app.tabs, &tab{root: &tile{pane: p}, panes: []*pane{p}})
		state.Tab = len(app.tabs) - 1
		state.Focus = 0
		state.Prefix = false
		return true
	})
}

func (app *App) switchTab(delta int) {
	app.saveActive()
	count := len(app.tabs)
	if count == 0 {
		return
	}
	next := (clamp(app.Store.Get().Tab, 0, count-1) + delta + count) % count
	t := app.tabs[next]
	app.Store.Update(func(state *AppState) {
		state.Tab = next
		state.Focus = t.focus
		state.Prefix = false
	})
}

func (app *App) closePane() {
	app.Store.Update(func(state *AppState) {
		state.Prefix = false
		if p := app.activePane(state); p != nil {
			app.removePane(state, p)
		}
		state.Draw++
	})
}

// removePane closes one pane and drops it from its tab. It reports false when
// the pane is the only one left in the app.
func (app *App) removePane(state *AppState, p *pane) bool {
	tabIndex, paneIndex := -1, -1
	for ti, t := range app.tabs {
		for pi, pane := range t.panes {
			if pane == p {
				tabIndex, paneIndex = ti, pi
				break
			}
		}
		if tabIndex >= 0 {
			break
		}
	}
	if tabIndex < 0 {
		return false
	}
	t := app.tabs[tabIndex]
	if len(t.panes) == 1 && len(app.tabs) == 1 {
		return false
	}
	p.close()
	t.panes = append(t.panes[:paneIndex], t.panes[paneIndex+1:]...)
	t.root = pruneTile(t.root, p)
	active := clamp(state.Tab, 0, len(app.tabs)-1)
	if len(t.panes) > 0 {
		if tabIndex == active {
			if state.Focus >= len(t.panes) {
				state.Focus = len(t.panes) - 1
			}
			if state.Focus > paneIndex {
				state.Focus--
			}
			state.Focus = clamp(state.Focus, 0, len(t.panes)-1)
		}
		return true
	}
	app.tabs = append(app.tabs[:tabIndex], app.tabs[tabIndex+1:]...)
	if tabIndex < state.Tab {
		state.Tab--
	}
	state.Tab = clamp(state.Tab, 0, len(app.tabs)-1)
	if tabIndex == active {
		next := app.tabs[state.Tab]
		state.Focus = clamp(next.focus, 0, max(len(next.panes)-1, 0))
	}
	return true
}

// respawnPane replaces a pane whose shell exited with a fresh shell in the same
// tab, so the app keeps a live pane when its last shell exits.
func (app *App) respawnPane(p *pane) {
	for _, t := range app.tabs {
		for i, existing := range t.panes {
			if existing != p {
				continue
			}
			tab := t
			index := i
			old := p
			app.spawnPane("1", func(next *pane, _ *AppState) bool {
				if index < 0 || index >= len(tab.panes) || tab.panes[index] != old || !containsTab(app.tabs, tab) {
					return false
				}
				old.close()
				tab.panes[index] = next
				replaceTile(tab.root, old, next)
				return true
			})
			return
		}
	}
}

func (app *App) moveFocus(delta int) {
	app.Store.Update(func(state *AppState) {
		count := len(app.tabAt(state.Tab).panes)
		if count == 0 {
			return
		}
		state.Focus = (clamp(state.Focus, 0, count-1) + delta + count) % count
		state.Prefix = false
	})
}

// scrollActive scrolls the focused pane one page, positive towards older rows.
func (app *App) scrollActive(direction int) {
	if p := app.active(); p != nil {
		p.scrollPage(direction)
	}
}

// scrollActiveTo moves the focused pane to the oldest history row (top) or the
// live tail (bottom).
func (app *App) scrollActiveTo(top bool) {
	p := app.active()
	if p == nil {
		return
	}
	if top {
		p.scrollTop()
		return
	}
	p.scrollTail()
}

func (app *App) activePane(state *AppState) *pane {
	panes := app.tabAt(state.Tab).panes
	if len(panes) == 0 {
		return nil
	}
	index := clamp(state.Focus, 0, len(panes)-1)
	return panes[index]
}

func (app *App) active() *pane {
	state := app.Store.Get()
	return app.activePane(&state)
}

func (app *App) forward(data []byte) {
	if len(data) == 0 {
		return
	}
	if p := app.active(); p != nil {
		p.write(data)
	}
}

func (app *App) forwardCode(code ranch.KeyCode) {
	app.forward(encodeCode(code))
}

func (app *App) forwardText(text string) {
	app.forward([]byte(text))
}

func (app *App) togglePrefix() {
	app.Store.Update(func(state *AppState) { state.Prefix = !state.Prefix })
}

// command runs action when the prefix is active, otherwise forwards key bytes.
func (app *App) command(action func(), fallback func()) {
	if app.Store.Get().Prefix {
		action()
		return
	}
	fallback()
}

// OnKey implements ranch.KeyHandler and forwards plain keys to the focus.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease {
		return false
	}
	if key.Mods == ranch.ModCtrl && key.Code == ranch.KeyB {
		app.togglePrefix()
		return true
	}
	forwardKey := func(code ranch.KeyCode) func() {
		return func() { app.forwardCode(code) }
	}
	if key.Mods == 0 {
		switch key.Code {
		case ranch.KeyA:
			app.command(app.autotile, func() { app.forwardText("a") })
			return true
		case ranch.KeyV:
			app.command(func() { app.split(true) }, func() { app.forwardText("v") })
			return true
		case ranch.KeyH:
			app.command(func() { app.split(false) }, func() { app.forwardText("h") })
			return true
		case ranch.KeyC:
			app.command(app.newTab, func() { app.forwardText("c") })
			return true
		case ranch.KeyN:
			app.command(func() { app.switchTab(1) }, func() { app.forwardText("n") })
			return true
		case ranch.KeyP:
			app.command(func() { app.switchTab(-1) }, func() { app.forwardText("p") })
			return true
		case ranch.KeyX:
			app.command(app.closePane, func() { app.forwardText("x") })
			return true
		case ranch.KeyO:
			app.command(func() { app.moveFocus(1) }, func() { app.forwardText("o") })
			return true
		case ranch.KeyTab:
			app.command(func() { app.moveFocus(1) }, func() { app.forwardText("\t") })
			return true
		case ranch.KeyLeft:
			app.command(func() { app.moveFocus(-1) }, forwardKey(ranch.KeyLeft))
			return true
		case ranch.KeyRight:
			app.command(func() { app.moveFocus(1) }, forwardKey(ranch.KeyRight))
			return true
		case ranch.KeyUp:
			app.command(func() { app.moveFocus(-1) }, forwardKey(ranch.KeyUp))
			return true
		case ranch.KeyDown:
			app.command(func() { app.moveFocus(1) }, forwardKey(ranch.KeyDown))
			return true
		case ranch.KeyPgUp:
			app.command(func() { app.scrollActive(1) }, forwardKey(ranch.KeyPgUp))
			return true
		case ranch.KeyPgDown:
			app.command(func() { app.scrollActive(-1) }, forwardKey(ranch.KeyPgDown))
			return true
		case ranch.KeyHome:
			app.command(func() { app.scrollActiveTo(true) }, forwardKey(ranch.KeyHome))
			return true
		case ranch.KeyEnd:
			app.command(func() { app.scrollActiveTo(false) }, forwardKey(ranch.KeyEnd))
			return true
		case ranch.KeyQ:
			app.command(ranch.Quit, func() { app.forwardText("q") })
			return true
		case ranch.KeyCode('Q'):
			app.command(ranch.Quit, func() { app.forwardText("Q") })
			return true
		case ranch.KeyEsc:
			app.command(func() { app.togglePrefix() }, func() { app.forwardText("\x1b") })
			return true
		}
	}
	if app.Store.Get().Prefix {
		app.Store.Update(func(state *AppState) { state.Prefix = false })
	}
	app.forward(encodeKey(key))
	return true
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	app.drainOps()
	tabIndex := ranch.Use(app.Store, func(state *AppState) int { return state.Tab })
	focus := ranch.Use(app.Store, func(state *AppState) int { return state.Focus })
	prefix := ranch.Use(app.Store, func(state *AppState) bool { return state.Prefix })
	_ = ranch.Use(app.Store, func(state *AppState) int { return state.Draw })
	window := ranch.TerminalSize()
	width := max(window.Width, 1)
	height := max(window.Height, 2)
	bodyHeight := height - 1
	if len(app.tabs) == 0 {
		return ranch.Text{Child: "starting shell..."}
	}
	tab := app.currentTab()
	panes := tab.panes
	if len(panes) == 0 || tab.root == nil {
		return ranch.Text{Child: "no panes"}
	}
	focus = clamp(focus, 0, len(panes)-1)
	focusPane := panes[focus]
	body, _ := app.layoutTile(tab.root, width, bodyHeight, focusPane, paneEdges{left: true, right: true, top: true, bottom: true})
	prefixLabel := "ctrl+b"
	if prefix {
		prefixLabel = "PREFIX"
	}
	tabList := make([]string, len(app.tabs))
	for i := range app.tabs {
		label := fmt.Sprintf("%d", i+1)
		if i == clamp(tabIndex, 0, len(app.tabs)-1) {
			label += "*"
		}
		tabList[i] = label
	}
	hint := fmt.Sprintf(" %s | tabs %s | c new  n/p tab  a auto  v side  h stack  x close  o/arrows focus  PgUp/PgDn scroll  q quit", prefixLabel, strings.Join(tabList, " "))
	hint = fitText(hint, max(width-1, 0))
	bottom := ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexRow,
			Background: ranch.ColorHex(barBackground),
			Padding:    ranch.Padding{Left: 1},
		},
		Children: []ranch.Element{
			ranch.Text{Style: ranch.TextStyle{Color: ranch.ColorBrightCyan, Background: ranch.ColorHex(barBackground), Bold: prefix}, Child: hint},
		},
	}
	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
		Children: []ranch.Element{body, bottom},
	}
}

const (
	borderInactive = "#3B4048"
	borderActive   = "#7AA2F7"
)

// paneEdges selects which sides of a pane draw its frame. Sides touching a
// divider are left off so the divider is the one border between two panes.
type paneEdges struct {
	left, right, top, bottom bool
}

const (
	minPaneWidth  = 8
	minPaneHeight = 3
)

// focusTouch reports whether the focused pane is inside a tile's subtree and
// which outer sides of that subtree it touches.
type focusTouch struct {
	inside bool
	edges  paneEdges
}

// layoutTile builds the element tree for one tiling tile and reports how the
// focused pane touches the tile's outer bounds.
func (app *App) layoutTile(node *tile, width, height int, focus *pane, edges paneEdges) (ranch.Element, focusTouch) {
	if node == nil {
		return ranch.Box{}, focusTouch{}
	}
	if node.pane != nil {
		node.w, node.h = width, height
		node.pane.setViewport(paneContentWidth(width, edges), paneContentHeight(height, edges))
		focused := node.pane == focus
		el := app.paneBox(node.pane, width, height, focused, edges)
		if focused {
			return el, focusTouch{inside: true, edges: paneEdges{left: true, right: true, top: true, bottom: true}}
		}
		return el, focusTouch{}
	}
	if node.vertical {
		first, second, low, high := splitExtent(width, leafCount(node.first), leafCount(node.second), node.split, minPaneWidth)
		e1, t1 := app.layoutTile(node.first, first, height, focus, paneEdges{
			left: edges.left, top: edges.top, bottom: edges.bottom,
		})
		e2, t2 := app.layoutTile(node.second, second, height, focus, paneEdges{
			right: edges.right, top: edges.top, bottom: edges.bottom,
		})
		var touch focusTouch
		if t1.inside {
			touch = focusTouch{inside: true, edges: paneEdges{left: t1.edges.left, top: t1.edges.top, bottom: t1.edges.bottom}}
		} else if t2.inside {
			touch = focusTouch{inside: true, edges: paneEdges{right: t2.edges.right, top: t2.edges.top, bottom: t2.edges.bottom}}
		}
		return ranch.Split{
			Axis:   ranch.SplitHorizontal,
			Size:   first,
			Min:    low,
			Max:    high,
			First:  e1,
			Second: e2,
			OnResize: func(size int) {
				app.setSplit(node, size)
			},
		}, touch
	}
	first, second, low, high := splitExtent(height, leafCount(node.first), leafCount(node.second), node.split, minPaneHeight)
	e1, t1 := app.layoutTile(node.first, width, first, focus, paneEdges{
		left: edges.left, right: edges.right, top: edges.top,
	})
	e2, t2 := app.layoutTile(node.second, width, second, focus, paneEdges{
		left: edges.left, right: edges.right, bottom: edges.bottom,
	})
	var touch focusTouch
	if t1.inside {
		touch = focusTouch{inside: true, edges: paneEdges{left: t1.edges.left, right: t1.edges.right, top: t1.edges.top}}
	} else if t2.inside {
		touch = focusTouch{inside: true, edges: paneEdges{left: t2.edges.left, right: t2.edges.right, bottom: t2.edges.bottom}}
	}
	return ranch.Split{
		Axis:   ranch.SplitVertical,
		Size:   first,
		Min:    low,
		Max:    high,
		First:  e1,
		Second: e2,
		OnResize: func(size int) {
			app.setSplit(node, size)
		},
	}, touch
}

// setSplit stores the first pane size reported by the Split drag.
func (app *App) setSplit(node *tile, size int) {
	if node == nil {
		return
	}
	app.Store.Update(func(state *AppState) {
		node.split = size
		state.Draw++
	})
}

// splitExtent divides total cells between two children separated by a one-cell
// divider. low and high are the clamp bounds for dragging the divider.
func splitExtent(total, firstLeaves, secondLeaves, split, minLeaf int) (first, second, low, high int) {
	available := max(total-1, 1)
	minFirst := min(max(firstLeaves*minLeaf, 1), available)
	minSecond := min(max(secondLeaves*minLeaf, 1), available)
	low = min(minFirst, available-1)
	high = max(available-minSecond, low)
	if available < 2 {
		low, high = available, available
	}
	if split == 0 {
		split = available / 2
	}
	first = clamp(split, low, high)
	second = available - first
	return first, second, low, high
}

func leafCount(node *tile) int {
	if node == nil {
		return 0
	}
	if node.pane != nil {
		return 1
	}
	return leafCount(node.first) + leafCount(node.second)
}

func findTile(node *tile, p *pane) *tile {
	if node == nil {
		return nil
	}
	if node.pane == p {
		return node
	}
	if found := findTile(node.first, p); found != nil {
		return found
	}
	return findTile(node.second, p)
}

func pruneTile(node *tile, p *pane) *tile {
	if node == nil {
		return nil
	}
	if node.pane != nil {
		if node.pane == p {
			return nil
		}
		return node
	}
	node.first = pruneTile(node.first, p)
	node.second = pruneTile(node.second, p)
	if node.first == nil {
		return node.second
	}
	if node.second == nil {
		return node.first
	}
	return node
}

func replaceTile(node *tile, old, next *pane) {
	if node == nil {
		return
	}
	if node.pane != nil {
		if node.pane == old {
			node.pane = next
		}
		return
	}
	replaceTile(node.first, old, next)
	replaceTile(node.second, old, next)
}

func (t *tab) indexOf(p *pane) int {
	for i, q := range t.panes {
		if q == p {
			return i
		}
	}
	return -1
}

func (app *App) paneBox(p *pane, width, height int, focused bool, edges paneEdges) ranch.Element {
	accent := ranch.ColorHex(borderInactive)
	titleStyle := ranch.TextStyle{Dim: true}
	if focused {
		accent = ranch.ColorHex(borderActive)
		titleStyle = ranch.TextStyle{Bold: true, Color: accent}
	}
	title := " " + p.title
	if focused {
		title += " *"
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:   ranch.StyleFlexCol,
			Width:  width,
			Height: height,
			Border: ranch.BorderOutline{Left: edges.left, Right: edges.right, Top: edges.top, Bottom: edges.bottom},
			Color:  accent,
		},
		OnClick: func() {
			app.Store.Update(func(state *AppState) {
				if i := app.tabAt(state.Tab).indexOf(p); i >= 0 {
					state.Focus = i
				}
			})
		},
		Children: []ranch.Element{
			ranch.Text{Style: titleStyle, Child: title},
			ranch.Mount(p),
		},
	}
}

func main() {
	shell := flag.String("shell", defaultShell(), "shell to run in each pane")
	flag.Parse()

	render, err := ranch.New(ranch.Options{
		ScreenMode:       ranch.AltRenderer,
		MaxFPS:           60,
		DisableCtrlCExit: true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "sheeplexer:", err)
		os.Exit(1)
	}
	defer render.Close()

	app := NewApp(*shell)
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "sheeplexer:", err)
		os.Exit(1)
	}
}

func defaultShell() string {
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	if _, err := os.Stat("/bin/sh"); err == nil {
		return "/bin/sh"
	}
	return "sh"
}
