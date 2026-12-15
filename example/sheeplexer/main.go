// Command sheeplexer embeds pty-backed shells in a split view.
//
// It draws only on the alternate screen. Ctrl+B is the prefix: c makes a tab,
// n and p switch tabs, v splits side by side, h splits top and bottom, x closes
// the focused pane or tab, o or the arrows move focus, and Ctrl+C exits. The
// pointer focuses a pane on click and drags a divider; a pane whose shell exits
// closes itself.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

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
	Tab      int
	Focus    int
	Prefix   bool
	Split    int
	Vertical bool
	Draw     int
}

// tab is one group of panes with its own focus and split layout.
type tab struct {
	panes    []*pane
	focus    int
	split    int
	vertical bool
}

// App owns the tabs, panes, and split layout.
type App struct {
	ranch.StateSet
	State AppState
	tabs  []*tab
	shell string
	// splitSize and splitMax are refreshed during Render so a divider drag can
	// clamp against the current layout.
	splitSize int
	splitMax  int
}

// NewApp starts with one shell pane.
func NewApp(shell string) *App {
	app := &App{shell: shell}
	app.Use(&app.State)
	first := newPane("1", shell)
	app.tabs = []*tab{{panes: []*pane{first}, vertical: true}}
	app.watch(first)
	return app
}

func (app *App) currentTab() *tab {
	if len(app.tabs) == 0 {
		app.tabs = []*tab{{vertical: true}}
	}
	index := clamp(app.State.Tab, 0, len(app.tabs)-1)
	return app.tabs[index]
}

func (app *App) currentPanes() []*pane {
	return app.currentTab().panes
}

// saveActive stores the active tab's layout state before switching away.
func (app *App) saveActive() {
	t := app.currentTab()
	t.focus = app.State.Focus
	t.split = app.State.Split
	t.vertical = app.State.Vertical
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
				p.screen.Feed(buffer[:n])
				app.State.Update(func() { app.State.Draw++ })
			}
			if err != nil {
				app.State.Update(func() {
					if !app.removePane(p) {
						p.screen.Feed([]byte("\r\n[process exited]\r\n"))
					}
					app.State.Draw++
				})
				return
			}
		}
	}()
}

// ApplyStateUpdates applies queued mutations.
func (app *App) ApplyStateUpdates() {
	app.State.Apply()
}

// OnUnmount closes every pty session.
func (app *App) OnUnmount() {
	for _, t := range app.tabs {
		for _, p := range t.panes {
			p.session.Close()
		}
	}
}

func (app *App) addPane() {
	panes := app.currentPanes()
	if len(panes) >= 4 {
		return
	}
	p := newPane(fmt.Sprintf("%d", len(panes)+1), app.shell)
	panes = append(panes, p)
	app.currentTab().panes = panes
	app.watch(p)
	app.State.Update(func() {
		app.State.Focus = len(panes) - 1
		app.State.Split = 0
		app.State.Prefix = false
	})
}

func (app *App) split(vertical bool) {
	app.State.Update(func() {
		app.State.Vertical = vertical
		app.State.Split = 0
	})
	app.addPane()
}

func (app *App) newTab() {
	app.saveActive()
	p := newPane("1", app.shell)
	app.tabs = append(app.tabs, &tab{panes: []*pane{p}, vertical: true})
	app.watch(p)
	app.State.Update(func() {
		app.State.Tab = len(app.tabs) - 1
		app.State.Focus = 0
		app.State.Split = 0
		app.State.Vertical = true
		app.State.Prefix = false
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
		app.State.Split = t.split
		app.State.Vertical = t.vertical
		app.State.Prefix = false
	})
}

func (app *App) closePane() {
	app.State.Update(func() {
		app.State.Prefix = false
		if p := app.active(); p != nil {
			app.removePane(p)
		}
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
	if p.session != nil {
		p.session.Close()
	}
	t.panes = append(t.panes[:paneIndex], t.panes[paneIndex+1:]...)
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
		app.State.Split = next.split
		app.State.Vertical = next.vertical
	}
	return true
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
	if p := app.active(); p != nil && p.session != nil {
		_ = p.session.Write(data)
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
		{Key: ranch.KeyQ, Handler: func() {
			app.command(func() { app.togglePrefix() }, func() { app.forwardText("q") })
		}},
		{Key: ranch.KeyCode('Q'), Handler: func() {
			app.command(func() { app.togglePrefix() }, func() { app.forwardText("Q") })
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
	split := ranch.UseState(&app.State.Split)
	vertical := ranch.UseState(&app.State.Vertical)
	_ = ranch.UseState(&app.State.Draw)
	window := ranch.TerminalSize()
	width := max(window.Width, 1)
	height := max(window.Height, 2)
	bodyHeight := height - 1
	panes := app.currentPanes()
	if len(panes) == 0 {
		return ranch.Text{Child: "no panes"}
	}
	focus = clamp(focus, 0, len(panes)-1)

	body := app.layoutPanes(panes, width, bodyHeight, focus, split, vertical)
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
	hint := fmt.Sprintf(" %s | tabs %s | c new  n/p tab  v side  h stack  x close  o/arrows focus  ctrl+c quit", prefixLabel, strings.Join(tabList, " "))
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

// dividerColor is the accent of the focused pane when the divider touches it,
// and the inactive gray otherwise.
func dividerColor(focus, index int) ranch.Color {
	if focus == index || focus == index+1 {
		return ranch.ColorHex(borderActive)
	}
	return ranch.ColorHex(borderInactive)
}

func (app *App) layoutPanes(panes []*pane, width, height, focus, split int, vertical bool) ranch.Element {
	if len(panes) == 1 {
		return app.paneBox(panes, 0, width, height, focus, paneEdges{left: true, right: true, top: true, bottom: true})
	}
	seams := len(panes) - 1
	if vertical {
		available := max(width-seams, len(panes)*4)
		first := split
		if first == 0 {
			first = available / 2
		}
		first = clamp(first, 8, max(available-8*(len(panes)-1), 8))
		app.splitSize, app.splitMax = first, available
		rest := available - first
		children := make([]ranch.Element, 0, len(panes)*2-1)
		for i := range panes {
			paneWidth := first
			if i > 0 {
				paneWidth = rest / (len(panes) - 1)
				if i == len(panes)-1 {
					paneWidth += rest % (len(panes) - 1)
				}
			}
			children = append(children, app.paneBox(panes, i, paneWidth, height, focus, paneEdges{
				left:   i == 0,
				right:  i == len(panes)-1,
				top:    true,
				bottom: true,
			}))
			if i < len(panes)-1 {
				children = append(children, dividerView{
					vertical: true,
					color:    dividerColor(focus, i),
					edges:    ranch.ResizeRight,
					onResize: func(delta ranch.Size) {
						app.State.Update(func() {
							app.State.Split = clamp(app.splitSize+delta.Width, 8, max(app.splitMax-8*(len(panes)-1), 8))
						})
					},
				})
			}
		}
		return ranch.Box{Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow}, Children: children}
	}
	available := max(height-seams, len(panes)*3)
	first := split
	if first == 0 {
		first = available / 2
	}
	first = clamp(first, 3, max(available-3*(len(panes)-1), 3))
	app.splitSize, app.splitMax = first, available
	rest := available - first
	children := make([]ranch.Element, 0, len(panes)*2-1)
	for i := range panes {
		paneHeight := first
		if i > 0 {
			paneHeight = rest / (len(panes) - 1)
			if i == len(panes)-1 {
				paneHeight += rest % (len(panes) - 1)
			}
		}
		children = append(children, app.paneBox(panes, i, width, paneHeight, focus, paneEdges{
			left:   true,
			right:  true,
			top:    i == 0,
			bottom: i == len(panes)-1,
		}))
		if i < len(panes)-1 {
			children = append(children, dividerView{
				vertical: false,
				color:    dividerColor(focus, i),
				edges:    ranch.ResizeBottom,
				onResize: func(delta ranch.Size) {
					app.State.Update(func() {
						app.State.Split = clamp(app.splitSize+delta.Height, 3, max(app.splitMax-3*(len(panes)-1), 3))
					})
				},
			})
		}
	}
	return ranch.Box{Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol}, Children: children}
}

func (app *App) paneBox(panes []*pane, index, width, height, focus int, edges paneEdges) ranch.Element {
	p := panes[index]
	accent := ranch.ColorHex(borderInactive)
	titleStyle := ranch.TextStyle{Dim: true}
	if index == focus {
		accent = ranch.ColorHex(borderActive)
		titleStyle = ranch.TextStyle{Bold: true, Color: accent}
	}
	title := " " + p.title
	if index == focus {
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
			app.State.Update(func() { app.State.Focus = index })
		},
		Children: []ranch.Element{
			ranch.Text{Style: titleStyle, Child: title},
			terminalView{screen: p.screen, session: p.session},
		},
	}
}

func main() {
	shell := flag.String("shell", defaultShell(), "shell to run in each pane")
	flag.Parse()

	render, err := ranch.New(ranch.Options{
		ScreenMode: ranch.AltRenderer,
		MaxFPS:     60,
		CtrlCExit:  true,
		Mouse:      true,
		Hover:      true,
		WheelLines: 0,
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
