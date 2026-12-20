package main

import (
	"sync/atomic"
	"time"

	"github.com/bluespada/ranch"
)

// PaneState is one pane component's own state. Draw counts pty output and
// changes, making a frame redraw when this pane has new content. Following is
// true while the view sits on the live tail.
type PaneState struct {
	Draw      int
	Following bool
}

// pane is one independent terminal component: it owns its pty session, its
// emulated screen, its scrollback view, and its redraw state.
type pane struct {
	Store        *ranch.Store[PaneState]
	Offset       *ranch.Store[int]
	title        string
	screen       *Screen
	session      *ptySession
	programmatic atomic.Bool
	followTarget atomic.Int64
	cancelOffset func()
	// viewportW and viewportH are the pane's content size, laid out by the
	// parent and read by the scope build to size the screen and pty.
	viewportW int
	viewportH int
}

func newPane(title, shell string) *pane {
	p := &pane{
		title:     title,
		screen:    newScreen(80, 24),
		viewportW: 80,
		viewportH: 24,
	}
	p.Store = ranch.NewStore(PaneState{Following: true})
	p.Offset = ranch.NewStore(0)
	p.followTarget.Store(-1)
	p.cancelOffset = p.Offset.Subscribe(func() {
		if p.programmatic.Load() {
			return
		}
		offset := int64(p.Offset.Get())
		target := int64(p.screen.ScrollbackLen() + 1)
		if offset == target {
			if !p.Store.Get().Following {
				p.Store.Update(func(state *PaneState) { state.Following = true })
			}
			p.followTarget.Store(target)
			return
		}
		if p.Store.Get().Following {
			p.Store.Update(func(state *PaneState) { state.Following = false })
		}
		p.followTarget.Store(-1)
	})
	session, err := startPTY(shell, nil, 24, 80)
	if err != nil {
		p.screen.Feed([]byte("cannot start shell: " + err.Error() + "\r\n"))
		return p
	}
	p.session = session
	return p
}

// paneContentWidth reports the terminal columns inside a pane frame, with one
// column reserved for the scrollbar.
func paneContentWidth(width int, edges paneEdges) int {
	cols := width
	if edges.left {
		cols--
	}
	if edges.right {
		cols--
	}
	return max(cols-1, 1)
}

// paneContentHeight reports the terminal rows inside a pane frame below the
// title row.
func paneContentHeight(height int, edges paneEdges) int {
	rows := height
	if edges.top {
		rows--
	}
	if edges.bottom {
		rows--
	}
	return max(rows-1, 1)
}

// setViewport records the laid-out content size and asks the pane scope to
// rebuild when it changes, so the screen and pty resize outside Measure and
// Paint.
func (p *pane) setViewport(width, height int) {
	if width == p.viewportW && height == p.viewportH {
		return
	}
	p.viewportW, p.viewportH = width, height
	p.Store.Update(func(state *PaneState) { state.Draw++ })
}

// setOffset writes the scroll offset without stopping follow mode.
func (p *pane) setOffset(offset int) {
	if p.Offset.Get() == offset {
		return
	}
	p.programmatic.Store(true)
	p.Offset.Set(offset)
	p.programmatic.Store(false)
}

// Render implements ranch.Component. The pane draws its scrollable terminal
// window; the parent supplies the surrounding frame and focus styling.
func (p *pane) Render() ranch.Element {
	_ = ranch.Use(p.Store, func(state *PaneState) int { return state.Draw })
	following := ranch.Use(p.Store, func(state *PaneState) bool { return state.Following })
	offset := ranch.Use(p.Offset, func(value *int) int { return *value })

	if p.viewportW > 0 && p.viewportH > 0 && p.screen.Resize(p.viewportW, p.viewportH) && p.session != nil {
		_ = p.session.Resize(p.viewportH, p.viewportW)
	}

	hist := p.screen.ScrollbackLen()
	alt := p.screen.AltActive()
	target := hist + 1
	if alt || following {
		p.followTarget.Store(int64(target))
		if offset != target {
			p.setOffset(target)
			offset = target
		}
	} else {
		p.followTarget.Store(-1)
		offset = min(max(offset, 0), target)
	}
	return ranch.ScrollView{
		Style: ranch.ScrollStyle{
			ScrollBar:           ranch.ScrollBarThin,
			ScrollBarColor:      ranch.ColorHex(borderActive),
			ScrollBarTrackColor: ranch.ColorHex(borderInactive),
			HideAfter:           600 * time.Millisecond,
		},
		Offset: p.Offset,
		Child: terminalView{
			screen: p.screen,
			top:    offset,
			rows:   p.viewportH,
		},
	}
}

// write sends data to the pty and returns the view to the live tail. Typing
// while scrolled back should not leave the prompt out of view.
func (p *pane) write(data []byte) {
	if len(data) == 0 {
		return
	}
	if !p.Store.Get().Following {
		p.Store.Update(func(state *PaneState) { state.Following = true })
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
	hist := p.screen.ScrollbackLen()
	if p.screen.AltActive() {
		p.scrollTail()
		return
	}
	offset := p.Offset.Get()
	scroll := clamp(hist+1-offset+delta, 0, hist)
	next := hist + 1 - scroll
	following := scroll == 0
	p.setOffset(next)
	if following {
		p.followTarget.Store(int64(next))
	} else {
		p.followTarget.Store(-1)
	}
	p.Store.Update(func(state *PaneState) { state.Following = following })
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
	hist := p.screen.ScrollbackLen()
	p.setOffset(1)
	p.followTarget.Store(-1)
	p.Store.Update(func(state *PaneState) { state.Following = hist == 0 })
}

// scrollTail jumps back to the live tail.
func (p *pane) scrollTail() {
	hist := p.screen.ScrollbackLen()
	target := hist + 1
	p.followTarget.Store(int64(target))
	p.setOffset(target)
	p.Store.Update(func(state *PaneState) { state.Following = true })
}

// close ends the pane's pty session and releases its resources.
func (p *pane) close() {
	if p.cancelOffset != nil {
		p.cancelOffset()
	}
	if p.session != nil {
		p.session.Close()
	}
}
