// Command basic-navigation demonstrates page and modal routes with the mouse.
//
// Mouse reporting is always enabled because OnClick only runs when
// Options.Mouse is true. SimplePage and ModalPage are separate Components with
// their own state: pushing a new page creates a new SimplePage instance, and
// closing it restores the previous page with its own count intact. Click
// NavPush to push a SimplePage, NavModal to open a ModalPage over the current
// page, NavPop to close the top route, and NavPushAndRemove to replace the
// whole stack. esc closes the top route and q quits.
//
// The default draws inline below the prompt. Pass -alt to draw on the alternate
// screen buffer.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// AppState is the state owned by the base App page.
type AppState struct {
	ranch.State
	Count  int
	Status string
}

// App is the root component. Its Render tree is the base page the route stack
// paints over, and it keeps its own counter separate from every route.
type App struct {
	ranch.StateSet
	State AppState
}

// NewApp returns the base page with its initial state.
func NewApp() *App {
	app := &App{}
	app.Use(&app.State)
	return app
}

// setStatus records the result returned by a closed route.
func (app *App) setStatus(status string) {
	app.State.Update(func() {
		app.State.Status = status
	})
}

// increment changes the base page counter.
func (app *App) increment() {
	app.State.Update(func() {
		app.State.Count++
	})
}

// pushPage demonstrates NavPush with a fresh SimplePage component.
func (app *App) pushPage() {
	go func() {
		result, err := ranch.NavPush(NewSimplePage("SimplePage via NavPush"), "pushed page")
		if err != nil {
			app.setStatus(err.Error())
			return
		}
		app.setStatus(fmt.Sprintf("SimplePage closed with %v", result))
	}()
}

// openModal demonstrates NavModal with a fresh ModalPage component.
func (app *App) openModal() {
	go func() {
		result, err := ranch.NavModal(NewModalPage(), "modal payload")
		if err != nil {
			app.setStatus(err.Error())
			return
		}
		app.setStatus(fmt.Sprintf("ModalPage closed with %v", result))
	}()
}

// replaceStack demonstrates NavPushAndRemove. Every route below the new page
// resolves with ErrRouteRemoved and leaves the stack.
func (app *App) replaceStack() {
	go func() {
		result, err := ranch.NavPushAndRemove(NewSimplePage("SimplePage via NavPushAndRemove"), "fresh stack")
		if err != nil {
			app.setStatus(err.Error())
			return
		}
		app.setStatus(fmt.Sprintf("fresh SimplePage closed with %v", result))
	}()
}

// Keybinds implements ranch.KeyBinder. These global keys work on every page.
func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Key: ranch.KeyEsc, Handler: func() { ranch.NavPop("closed") }},
		{Keys: []ranch.KeyCode{ranch.KeyQ, 'Q'}, Handler: ranch.Quit},
	}
}

// Render implements ranch.Component. This tree is the base page.
func (app *App) Render() ranch.Element {
	count := ranch.UseState(&app.State.Count)
	status := ranch.UseState(&app.State.Status)
	if status == "" {
		status = "ready"
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
			Color:   ranch.ColorBrightBlack,
		},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
				Child: "ranch basic navigation",
			},
			ranch.Text{
				Child: fmt.Sprintf("base counter: %d · last result: %s", count, status),
			},
			button("NavPush: open a SimplePage", app.pushPage),
			button("NavModal: open a ModalPage", app.openModal),
			button("NavPushAndRemove: replace the stack", app.replaceStack),
			button("Increment base counter", app.increment),
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "mouse is always enabled · click a button · esc closes · q quits",
			},
		},
	}
}

// SimplePageState belongs to one SimplePage instance, so each pushed page has
// its own counter and child-route result.
type SimplePageState struct {
	ranch.State
	Count  int
	Status string
}

// SimplePage is a pushed page component with its own state and lifecycle.
type SimplePage struct {
	ranch.StateSet
	State SimplePageState
	Title string
}

// NewSimplePage returns a SimplePage with its state registered.
func NewSimplePage(title string) *SimplePage {
	page := &SimplePage{Title: title}
	page.Use(&page.State)
	return page
}

// setStatus records the result returned by a child route.
func (p *SimplePage) setStatus(status string) {
	p.State.Update(func() {
		p.State.Status = status
	})
}

// increment changes only this SimplePage's counter.
func (p *SimplePage) increment() {
	p.State.Update(func() {
		p.State.Count++
	})
}

// pushAnother pushes a new SimplePage component over this one.
func (p *SimplePage) pushAnother() {
	go func() {
		result, err := ranch.NavPush(NewSimplePage("SimplePage pushed from SimplePage"), "nested page")
		if err != nil {
			p.setStatus(err.Error())
			return
		}
		p.setStatus(fmt.Sprintf("child SimplePage closed with %v", result))
	}()
}

// openModal opens a new ModalPage component over this page.
func (p *SimplePage) openModal() {
	go func() {
		result, err := ranch.NavModal(NewModalPage(), "modal from SimplePage")
		if err != nil {
			p.setStatus(err.Error())
			return
		}
		p.setStatus(fmt.Sprintf("ModalPage closed with %v", result))
	}()
}

// replaceStack replaces the whole stack with a fresh SimplePage.
func (p *SimplePage) replaceStack() {
	go func() {
		_, _ = ranch.NavPushAndRemove(NewSimplePage("SimplePage via NavPushAndRemove"), "fresh stack")
	}()
}

// Render implements ranch.Component.
func (p *SimplePage) Render() ranch.Element {
	count := ranch.UseState(&p.State.Count)
	status := ranch.UseState(&p.State.Status)
	payload, _ := ranch.NavPayload().(string)
	if status == "" {
		status = "ready"
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
			Color:   ranch.ColorBrightBlack,
		},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
				Child: p.Title,
			},
			ranch.Text{Child: fmt.Sprintf("payload: %s", payload)},
			ranch.Text{Child: fmt.Sprintf("this page's counter: %d", count)},
			ranch.Text{Child: fmt.Sprintf("last child result: %s", status)},
			button("Increment this page's counter", p.increment),
			button("NavPush: push another SimplePage", p.pushAnother),
			button("NavModal: open a ModalPage", p.openModal),
			button("NavPushAndRemove: replace the stack", p.replaceStack),
			button("NavPop: close this page", func() {
				ranch.NavPop("page closed")
			}),
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "each SimplePage owns its own counter · esc closes · q quits",
			},
		},
	}
}

// ModalPageState belongs to one ModalPage instance.
type ModalPageState struct {
	ranch.State
	Count int
}

// ModalPage is a modal route component with its own state.
type ModalPage struct {
	ranch.StateSet
	State ModalPageState
}

// NewModalPage returns a ModalPage with its state registered.
func NewModalPage() *ModalPage {
	page := &ModalPage{}
	page.Use(&page.State)
	return page
}

// increment changes only this ModalPage's counter.
func (m *ModalPage) increment() {
	m.State.Update(func() {
		m.State.Count++
	})
}

// Render implements ranch.Component.
func (m *ModalPage) Render() ranch.Element {
	count := ranch.UseState(&m.State.Count)
	payload, _ := ranch.NavPayload().(string)
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Gap:        1,
			Width:      44,
			Padding:    ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:     ranch.BorderOutline{},
			Color:      ranch.ColorBrightCyan,
			Background: ranch.ColorHex("#1E232C"),
		},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
				Child: "ModalPage",
			},
			ranch.Text{Child: fmt.Sprintf("payload: %s", payload)},
			ranch.Text{Child: fmt.Sprintf("this modal's counter: %d", count)},
			button("Increment this modal's counter", m.increment),
			button("NavPop: close this modal", func() {
				ranch.NavPop("modal closed")
			}),
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "the page behind cannot be clicked while this modal is open",
			},
		},
	}
}

// button draws a clickable row for an OnClick handler.
func button(label string, onClick func()) ranch.Element {
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexRow,
			Padding:    ranch.StylePadding{Left: 1, Right: 1},
			Background: ranch.ColorHex("#30343B"),
		},
		OnClick: onClick,
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
				Child: label,
			},
		},
	}
}

func main() {
	alt := flag.Bool("alt", false, "draw on the alternate screen buffer")
	flag.Parse()

	mode := ranch.InlineRenderer
	if *alt {
		mode = ranch.AltRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode: mode,
		MaxFPS:     30,
		CtrlCExit:  true,
		// OnClick handlers need pointer reporting, so mouse stays on.
		Mouse: true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "basic-navigation:", err)
		os.Exit(1)
	}
	defer render.Close()

	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "basic-navigation:", err)
		os.Exit(1)
	}
}
