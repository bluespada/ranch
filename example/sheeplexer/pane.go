package main

import (
	"math"

	"github.com/bluespada/ranch"
)

// PaneState is one pane component's own state. Scroll counts rows scrolled up
// from the live tail, so zero follows new output. Draw counts pty output and
// changes, making a frame redraw when this pane has new content.
type PaneState struct {
	ranch.State
	Scroll int
	Draw   int
}

// pane is one independent terminal component: it owns its pty session, its
// emulated screen, its scrollback position, and its redraw state.
type pane struct {
	State   PaneState
	title   string
	screen  *Screen
	session *ptySession
}

func newPane(title, shell string) *pane {
	p := &pane{title: title, screen: newScreen(80, 24)}
	session, err := startPTY(shell, nil, 24, 80)
	if err != nil {
		p.screen.Feed([]byte("cannot start shell: " + err.Error() + "\r\n"))
		return p
	}
	p.session = session
	return p
}

// Render implements ranch.Component. The pane draws its scrollable terminal
// window; the parent supplies the surrounding frame and focus styling.
func (p *pane) Render() ranch.Element {
	scroll := ranch.UseState(&p.State.Scroll)
	_ = ranch.UseState(&p.State.Draw)

	hist := p.screen.ScrollbackLen()
	alt := p.screen.AltActive()
	if alt {
		scroll = 0
	} else {
		scroll = clamp(scroll, 0, hist)
	}
	// The content has one reserved pad row before history so the scrollbar
	// column stays reserved even without scrollback, and the viewport starts at
	// offset hist+1 when live and at 1 at the oldest scrollback row.
	offset := hist + 1 - scroll
	return ranch.ScrollView{
		Style: ranch.ScrollStyle{
			ScrollBar:           ranch.ScrollBarThin,
			ScrollBarColor:      ranch.ColorHex(borderActive),
			ScrollBarTrackColor: ranch.ColorHex(borderInactive),
		},
		Offset:        offset,
		OnScroll:      func(delta int) { p.scrollBy(-delta) },
		OnScrollTo:    p.scrollToFraction,
		HideScrollBar: scroll == 0 || alt,
		Child: terminalView{
			screen:  p.screen,
			session: p.session,
			top:     offset,
		},
	}
}

// write sends data to the pty and returns the view to the live tail. Typing
// while scrolled back should not leave the prompt out of view.
func (p *pane) write(data []byte) {
	if len(data) == 0 {
		return
	}
	if p.State.Scroll != 0 {
		p.State.Update(func() { p.State.Scroll = 0 })
	}
	if p.session != nil {
		_ = p.session.Write(data)
	}
}

// scrollBy moves the pane viewport by delta rows, positive towards older rows.
func (p *pane) scrollBy(delta int) {
	if delta == 0 {
		return
	}
	p.State.Update(func() {
		if p.screen.AltActive() {
			p.State.Scroll = 0
			return
		}
		p.State.Scroll = clamp(p.State.Scroll+delta, 0, p.screen.ScrollbackLen())
	})
}

// scrollPage scrolls one viewport of rows, direction positive towards older
// rows, keeping two rows of context in view.
func (p *pane) scrollPage(direction int) {
	p.scrollBy(direction * max(p.screen.Rows()-2, 1))
}

// scrollTop jumps to the oldest history row.
func (p *pane) scrollTop() {
	if p.screen.AltActive() {
		return
	}
	p.State.Update(func() { p.State.Scroll = p.screen.ScrollbackLen() })
}

// scrollTail jumps back to the live tail.
func (p *pane) scrollTail() {
	p.State.Update(func() { p.State.Scroll = 0 })
}

// scrollToFraction maps a scrollbar position to a scrollback distance. The
// ScrollView track spans content offset 0 through hist+1; offset 0 is the pad
// row above the oldest history and offset hist+1 is the live tail.
func (p *pane) scrollToFraction(fraction float64) {
	p.State.Update(func() {
		if p.screen.AltActive() {
			p.State.Scroll = 0
			return
		}
		hist := p.screen.ScrollbackLen()
		offset := int(math.Round(fraction * float64(hist+1)))
		p.State.Scroll = clamp(hist+1-offset, 0, hist)
	})
}

// close ends the pane's pty session and releases its resources.
func (p *pane) close() {
	if p.session != nil {
		p.session.Close()
	}
}
