// Command sheeplexer embeds pty-backed shells in a split view.
//
// It draws only on the alternate screen. Ctrl+B is the prefix: c makes a tab,
// n and p switch tabs, a autotiles a new pane based on the focused pane's
// shape, v splits side by side, h splits top and bottom, x closes the focused
// pane or tab, o or the arrows move focus, PgUp/PgDn scroll the focused pane,
// and q quits. Ctrl+C is sent to the focused pane. Each pane is an independent
// component with its own state, pty session, scrollback, and screen contents
// that survive resizes. The pointer focuses a pane on click and drags a divider;
// the wheel scrolls the pane under it, and a pane whose shell exits closes
// itself, with a fresh shell replacing it when it is the only pane left.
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
	ranch.State
	Tab    int
	Focus  int
	Prefix bool
	Draw   int
}

// tile is one node of a tab's split tree. A leaf holds one pane; a split node
// places its two children side by side when vertical is true (a vertical
// divider) or stacks them when false (a horizontal divider). split is the first
// child's size in cells along the split axis, zero for half. w and h are the
// leaf's last laid-out box size, which autotile reads to pick a direction.
type tile struct {
	pane     *pane
	first    *tile
	second   *tile
	vertical bool
	split    int
	// splitFirst is the first child's last laid-out extent, and splitLow and
	// splitHigh are the last drag clamp bounds. The engine keeps the divider
	// handler grabbed on press across frames, so drag state lives here instead
	// of in the closure.
	splitFirst int
	splitLow   int
	splitHigh  int
	w, h       int
}

// tab is one group of panes with its own focus and split tree.
type tab struct {
	root  *tile
	panes []*pane
	focus int
}

// App owns the tabs, panes, and split tree.
type App struct {
	ranch.StateSet
	State   AppState
	runtime *ranch.Runtime
	tabs    []*tab
	shell   string
	// spawnMu guards closed and pending panes while shell creation runs off the
	// render goroutine.
	spawnMu sync.Mutex
	closed  bool
	pending map[*pane]struct{}
}

// NewApp prepares the app; OnMount starts the first shell pane.
func NewApp(render *ranch.Runtime, shell string) *App {
	app := &App{runtime: render, shell: shell}
	app.Use(&app.State)
	return app
}

// OnMount starts the first shell pane off the render goroutine.
func (app *App) OnMount() {
	app.spawnPane("1", func(p *pane) bool {
		app.tabs = []*tab{{root: &tile{pane: p}, panes: []*pane{p}}}
		app.State.Tab = 0
		app.State.Focus = 0
		app.State.Prefix = false
		return true
	})
}

// spawnPane starts a shell on a worker goroutine and attaches the ready pane
// through a state mutation on the render goroutine.
func (app *App) spawnPane(title string, attach func(*pane) bool) {
	go func() {
		p := newPane(title, app.shell)
		if app.runtime != nil {
			app.runtime.BindState(&p.State)
		}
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
		app.State.Update(func() {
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
			if !attach(p) {
				p.close()
				return
			}
			app.watch(p)
			app.State.Draw++
		})
	}()
}

func (app *App) currentTab() *tab {
	if len(app.tabs) == 0 {
		return &tab{}
	}
	index := clamp(app.State.Tab, 0, len(app.tabs)-1)
	return app.tabs[index]
}

func (app *App) currentPanes() []*pane {
	return app.currentTab().panes
}

// saveActive stores the active tab's focus before switching away.
func (app *App) saveActive() {
	app.currentTab().focus = app.State.Focus
}

// watch forwards pty output into the screen and wakes the frame loop.
func (app *App) watch(p *pane) {
	if p.session == nil {
		return
	}
	go func() {
		buffer := make([]byte, 32*1024)
		for {
			n, err := p.session.Read(buffer)
			if n > 0 {
				if replies := p.screen.Feed(buffer[:n]); len(replies) > 0 && p.session != nil {
					_ = p.session.Write(replies)
				}
				p.State.Update(func() { p.State.Draw++ })
			}
			if err != nil {
				app.State.Update(func() {
					if !app.removePane(p) {
						app.respawnPane(p)
					}
					app.State.Draw++
				})
				return
			}
		}
	}()
}

// ApplyStateUpdates applies queued mutations for every pane. The root App state
// is registered through StateSet, so the runtime applies it before this runs.
func (app *App) ApplyStateUpdates() {
	for _, t := range app.tabs {
		for _, p := range t.panes {
			p.State.Apply()
		}
	}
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

// autotile splits the focused pane along its longer visual axis. Terminal cells
// are about twice as tall as wide, so a pane wider than twice its height splits
// side by side and a taller pane stacks. Explicit v and h still pick a side.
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
	app.spawnPane("", func(p *pane) bool {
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
		app.State.Focus = len(t.panes) - 1
		app.State.Prefix = false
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
	app.spawnPane("1", func(p *pane) bool {
		app.tabs = append(app.tabs, &tab{root: &tile{pane: p}, panes: []*pane{p}})
		app.State.Tab = len(app.tabs) - 1
		app.State.Focus = 0
		app.State.Prefix = false
		return true
	})
}

func (app *App) switchTab(delta int) {
	app.saveActive()
	count := len(app.tabs)
	if count == 0 {
		return
	}
	next := (clamp(app.State.Tab, 0, count-1) + delta + count) % count
	t := app.tabs[next]
	app.State.Update(func() {
		app.State.Tab = next
		app.State.Focus = t.focus
		app.State.Prefix = false
	})
}

func (app *App) closePane() {
	app.State.Update(func() {
		app.State.Prefix = false
		if p := app.active(); p != nil {
			app.removePane(p)
		}
		app.State.Draw++
	})
}

// removePane closes one pane and drops it from its tab. A tab with no panes
// left is removed, and the next tab becomes active. It reports false when the
// pane is the only one left in the whole app, so the app keeps one window.
func (app *App) removePane(p *pane) bool {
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
	active := clamp(app.State.Tab, 0, len(app.tabs)-1)
	if len(t.panes) > 0 {
		if tabIndex == active {
			if app.State.Focus >= len(t.panes) {
				app.State.Focus = len(t.panes) - 1
			}
			if app.State.Focus > paneIndex {
				app.State.Focus--
			}
			app.State.Focus = clamp(app.State.Focus, 0, len(t.panes)-1)
		}
		return true
	}
	app.tabs = append(app.tabs[:tabIndex], app.tabs[tabIndex+1:]...)
	if tabIndex < app.State.Tab {
		app.State.Tab--
	}
	app.State.Tab = clamp(app.State.Tab, 0, len(app.tabs)-1)
	if tabIndex == active {
		next := app.tabs[app.State.Tab]
		app.State.Focus = clamp(next.focus, 0, max(len(next.panes)-1, 0))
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
			app.spawnPane("1", func(next *pane) bool {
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
	app.State.Update(func() {
		count := len(app.currentPanes())
		if count == 0 {
			return
		}
		app.State.Focus = (clamp(app.State.Focus, 0, count-1) + delta + count) % count
		app.State.Prefix = false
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

func (app *App) active() *pane {
	panes := app.currentPanes()
	if len(panes) == 0 {
		return nil
	}
	index := clamp(app.State.Focus, 0, len(panes)-1)
	return panes[index]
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
	app.State.Update(func() { app.State.Prefix = !app.State.Prefix })
}

// command runs action when the prefix is active, otherwise forwards key bytes.
func (app *App) command(action func(), fallback func()) {
	if app.State.Prefix {
		action()
		return
	}
	fallback()
}

func (app *App) OnKeyPress(key ranch.Key) {
	if key.Kind == ranch.KeyRelease {
		return
	}
	if app.State.Prefix {
		app.State.Update(func() { app.State.Prefix = false })
	}
	app.forward(encodeKey(key))
}

// Keybinds implements ranch.KeyBinder.
func (app *App) Keybinds() []ranch.Keybind {
	forwardKey := func(code ranch.KeyCode) func() {
		return func() { app.forwardCode(code) }
	}
	return []ranch.Keybind{
		{Mods: ranch.ModCtrl, Key: ranch.KeyB, Handler: app.togglePrefix},
		{Key: ranch.KeyA, Handler: func() {
			app.command(app.autotile, func() { app.forwardText("a") })
		}},
		{Key: ranch.KeyV, Handler: func() {
			app.command(func() { app.split(true) }, func() { app.forwardText("v") })
		}},
		{Key: ranch.KeyH, Handler: func() {
			app.command(func() { app.split(false) }, func() { app.forwardText("h") })
		}},
		{Key: ranch.KeyC, Handler: func() {
			app.command(app.newTab, func() { app.forwardText("c") })
		}},
		{Key: ranch.KeyN, Handler: func() {
			app.command(func() { app.switchTab(1) }, func() { app.forwardText("n") })
		}},
		{Key: ranch.KeyP, Handler: func() {
			app.command(func() { app.switchTab(-1) }, func() { app.forwardText("p") })
		}},
		{Key: ranch.KeyX, Handler: func() {
			app.command(app.closePane, func() { app.forwardText("x") })
		}},
		{Key: ranch.KeyO, Handler: func() {
			app.command(func() { app.moveFocus(1) }, func() { app.forwardText("o") })
		}},
		{Key: ranch.KeyTab, Handler: func() {
			app.command(func() { app.moveFocus(1) }, func() { app.forwardText("\t") })
		}},
		{Key: ranch.KeyLeft, Handler: func() {
			app.command(func() { app.moveFocus(-1) }, forwardKey(ranch.KeyLeft))
		}},
		{Key: ranch.KeyRight, Handler: func() {
			app.command(func() { app.moveFocus(1) }, forwardKey(ranch.KeyRight))
		}},
		{Key: ranch.KeyUp, Handler: func() {
			app.command(func() { app.moveFocus(-1) }, forwardKey(ranch.KeyUp))
		}},
		{Key: ranch.KeyDown, Handler: func() {
			app.command(func() { app.moveFocus(1) }, forwardKey(ranch.KeyDown))
		}},
		{Key: ranch.KeyPgUp, Handler: func() {
			app.command(func() { app.scrollActive(1) }, forwardKey(ranch.KeyPgUp))
		}},
		{Key: ranch.KeyPgDown, Handler: func() {
			app.command(func() { app.scrollActive(-1) }, forwardKey(ranch.KeyPgDown))
		}},
		{Key: ranch.KeyHome, Handler: func() {
			app.command(func() { app.scrollActiveTo(true) }, forwardKey(ranch.KeyHome))
		}},
		{Key: ranch.KeyEnd, Handler: func() {
			app.command(func() { app.scrollActiveTo(false) }, forwardKey(ranch.KeyEnd))
		}},
		{Key: ranch.KeyQ, Handler: func() {
			app.command(ranch.Quit, func() { app.forwardText("q") })
		}},
		{Key: ranch.KeyCode('Q'), Handler: func() {
			app.command(ranch.Quit, func() { app.forwardText("Q") })
		}},
		{Key: ranch.KeyEsc, Handler: func() {
			app.command(func() { app.togglePrefix() }, func() { app.forwardText("\x1b") })
		}},
	}
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	tabIndex := ranch.UseState(&app.State.Tab)
	focus := ranch.UseState(&app.State.Focus)
	prefix := ranch.UseState(&app.State.Prefix)
	_ = ranch.UseState(&app.State.Draw)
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
			Padding:    ranch.StylePadding{Left: 1},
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

// dividerColor is the accent when the focused pane touches the divider, and
// the inactive gray otherwise.
func dividerColor(accent bool) ranch.Color {
	if accent {
		return ranch.ColorHex(borderActive)
	}
	return ranch.ColorHex(borderInactive)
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
		node.splitFirst, node.splitLow, node.splitHigh = first, low, high
		e1, t1 := app.layoutTile(node.first, first, height, focus, paneEdges{
			left: edges.left, top: edges.top, bottom: edges.bottom,
		})
		e2, t2 := app.layoutTile(node.second, second, height, focus, paneEdges{
			right: edges.right, top: edges.top, bottom: edges.bottom,
		})
		accent := (t1.inside && t1.edges.right) || (t2.inside && t2.edges.left)
		divider := dividerView{
			vertical: true,
			color:    dividerColor(accent),
			edges:    ranch.ResizeRight,
			onResize: func(delta ranch.Size) {
				app.dragSplit(node, delta.Width)
			},
		}
		var touch focusTouch
		if t1.inside {
			touch = focusTouch{inside: true, edges: paneEdges{left: t1.edges.left, top: t1.edges.top, bottom: t1.edges.bottom}}
		} else if t2.inside {
			touch = focusTouch{inside: true, edges: paneEdges{right: t2.edges.right, top: t2.edges.top, bottom: t2.edges.bottom}}
		}
		return ranch.Box{Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow}, Children: []ranch.Element{e1, divider, e2}}, touch
	}
	first, second, low, high := splitExtent(height, leafCount(node.first), leafCount(node.second), node.split, minPaneHeight)
	node.splitFirst, node.splitLow, node.splitHigh = first, low, high
	e1, t1 := app.layoutTile(node.first, width, first, focus, paneEdges{
		left: edges.left, right: edges.right, top: edges.top,
	})
	e2, t2 := app.layoutTile(node.second, width, second, focus, paneEdges{
		left: edges.left, right: edges.right, bottom: edges.bottom,
	})
	accent := (t1.inside && t1.edges.bottom) || (t2.inside && t2.edges.top)
	divider := dividerView{
		vertical: false,
		color:    dividerColor(accent),
		edges:    ranch.ResizeBottom,
		onResize: func(delta ranch.Size) {
			app.dragSplit(node, delta.Height)
		},
	}
	var touch focusTouch
	if t1.inside {
		touch = focusTouch{inside: true, edges: paneEdges{left: t1.edges.left, right: t1.edges.right, top: t1.edges.top}}
	} else if t2.inside {
		touch = focusTouch{inside: true, edges: paneEdges{left: t2.edges.left, right: t2.edges.right, bottom: t2.edges.bottom}}
	}
	return ranch.Box{Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol}, Children: []ranch.Element{e1, divider, e2}}, touch
}

// dragSplit moves a split by delta cells from its last laid-out first extent.
func (app *App) dragSplit(node *tile, delta int) {
	if node == nil || delta == 0 {
		return
	}
	app.State.Update(func() {
		target := clamp(node.splitFirst+delta, node.splitLow, node.splitHigh)
		node.split = target
		node.splitFirst = target
		app.State.Draw++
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
			app.State.Update(func() {
				if i := app.currentTab().indexOf(p); i >= 0 {
					app.State.Focus = i
				}
			})
		},
		Children: []ranch.Element{
			ranch.Text{Style: titleStyle, Child: title},
			p.view,
		},
	}
}

func main() {
	shell := flag.String("shell", defaultShell(), "shell to run in each pane")
	flag.Parse()

	render, err := ranch.New(ranch.Options{
		ScreenMode: ranch.AltRenderer,
		MaxFPS:     60,
		CtrlCExit:  false,
		Mouse:      true,
		Hover:      true,
		WheelLines: 0,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "sheeplexer:", err)
		os.Exit(1)
	}
	defer render.Close()

	app := NewApp(render, *shell)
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
