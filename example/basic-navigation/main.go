// Command basic-navigation demonstrates page and modal routes with the mouse.
//
// Pushing a page creates a new SimplePage with its own count. Click Push,
// ShowModal, or Pop to change routes. esc pops and q quits.
//
// It draws inline by default. Pass -alt for the alternate screen.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// AppState is the state owned by the base App page.
type AppState struct {
	Count  int
	Status string
}

// App is the root component and the base page under the route stack.
type App struct {
	Store *ranch.Store[AppState]
}

// NewApp returns the base page with its initial state.
func NewApp() *App {
	return &App{Store: ranch.NewStore(AppState{})}
}

// setStatus records the result returned by a closed route.
func (app *App) setStatus(status string) {
	app.Store.Update(func(state *AppState) {
		state.Status = status
	})
}

// increment changes the base page counter.
func (app *App) increment() {
	app.Store.Update(func(state *AppState) {
		state.Count++
	})
}

// pushPage demonstrates Push with a fresh SimplePage component.
func (app *App) pushPage() {
	page := NewSimplePage("SimplePage via Push", func(result any) {
		app.setStatus(fmt.Sprintf("SimplePage closed with %v", result))
	})
	ranch.Push(page, "pushed page")
}

// openModal demonstrates ShowModal with a fresh ModalPage component.
func (app *App) openModal() {
	ranch.ShowModal(ranch.Modal{
		Content: NewModalPage(),
		Payload: "modal payload",
		OnClose: func(result any) {
			app.setStatus(fmt.Sprintf("ModalPage closed with %v", result))
		},
	})
}

// OnKey implements ranch.KeyHandler. These global keys work on every page.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyEsc:
		ranch.Pop("closed")
	case ranch.KeyQ, 'Q':
		ranch.Quit()
	default:
		return false
	}
	return true
}

// Render implements ranch.Component. This tree is the base page.
func (app *App) Render() ranch.Element {
	count := ranch.Use(app.Store, func(state *AppState) int { return state.Count })
	status := ranch.Use(app.Store, func(state *AppState) string { return state.Status })
	if status == "" {
		status = "ready"
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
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
			button("Push: open a SimplePage", app.pushPage),
			button("ShowModal: open a ModalPage", app.openModal),
			button("Increment base counter", app.increment),
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "click a button · esc closes the top route · q quits",
			},
		},
	}
}

// SimplePageState belongs to one SimplePage instance.
type SimplePageState struct {
	Count  int
	Status string
}

// SimplePage is a pushed page component with its own state and lifecycle.
type SimplePage struct {
	Store    *ranch.Store[SimplePageState]
	Title    string
	onClosed func(result any)
}

// NewSimplePage returns a SimplePage whose popped result is passed to onClosed.
func NewSimplePage(title string, onClosed func(result any)) *SimplePage {
	return &SimplePage{
		Store:    ranch.NewStore(SimplePageState{}),
		Title:    title,
		onClosed: onClosed,
	}
}

// OnResult runs when this page is popped, forwarding the result to its opener.
func (p *SimplePage) OnResult(result any) {
	if p.onClosed != nil {
		p.onClosed(result)
	}
}

// setStatus records the result returned by a child route.
func (p *SimplePage) setStatus(status string) {
	p.Store.Update(func(state *SimplePageState) {
		state.Status = status
	})
}

// increment changes only this SimplePage's counter.
func (p *SimplePage) increment() {
	p.Store.Update(func(state *SimplePageState) {
		state.Count++
	})
}

// pushAnother pushes a new SimplePage component over this one.
func (p *SimplePage) pushAnother() {
	ranch.Push(NewSimplePage("SimplePage pushed from SimplePage", func(result any) {
		p.setStatus(fmt.Sprintf("child SimplePage closed with %v", result))
	}), "nested page")
}

// openModal opens a new ModalPage component over this page.
func (p *SimplePage) openModal() {
	ranch.ShowModal(ranch.Modal{
		Content: NewModalPage(),
		Payload: "modal from SimplePage",
		OnClose: func(result any) {
			p.setStatus(fmt.Sprintf("ModalPage closed with %v", result))
		},
	})
}

// OnKey implements ranch.KeyHandler for this page.
func (p *SimplePage) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyEsc:
		ranch.Pop("closed")
	case ranch.KeyQ, 'Q':
		ranch.Quit()
	default:
		return false
	}
	return true
}

// Render implements ranch.Component.
func (p *SimplePage) Render() ranch.Element {
	count := ranch.Use(p.Store, func(state *SimplePageState) int { return state.Count })
	status := ranch.Use(p.Store, func(state *SimplePageState) string { return state.Status })
	payload, _ := ranch.NavPayload().(string)
	if status == "" {
		status = "ready"
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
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
			button("Push: push another SimplePage", p.pushAnother),
			button("ShowModal: open a ModalPage", p.openModal),
			button("Pop: close this page", func() {
				ranch.Pop("page closed")
			}),
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "each SimplePage owns its own counter · esc closes the top route · q quits",
			},
		},
	}
}

// ModalPageState belongs to one ModalPage instance.
type ModalPageState struct {
	Count int
}

// ModalPage is a modal route component with its own state.
type ModalPage struct {
	Store *ranch.Store[ModalPageState]
}

// NewModalPage returns a ModalPage with its state ready.
func NewModalPage() *ModalPage {
	return &ModalPage{Store: ranch.NewStore(ModalPageState{})}
}

// increment changes only this ModalPage's counter.
func (m *ModalPage) increment() {
	m.Store.Update(func(state *ModalPageState) {
		state.Count++
	})
}

// Render implements ranch.Component.
func (m *ModalPage) Render() ranch.Element {
	count := ranch.Use(m.Store, func(state *ModalPageState) int { return state.Count })
	payload, _ := ranch.NavPayload().(string)
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexCol,
			Gap:        1,
			Width:      44,
			Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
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
			button("Pop: close this modal", func() {
				ranch.Pop("modal closed")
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
			Padding:    ranch.Padding{Left: 1, Right: 1},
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
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "basic-navigation:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()

	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "basic-navigation:", err)
		os.Exit(1)
	}
}
