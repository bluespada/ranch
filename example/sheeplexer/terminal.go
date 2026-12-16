package main

import "github.com/bluespada/ranch/pkg/element"

// terminalView is the scrollable content of one pane. It sizes the pty screen
// to the viewport and paints the visible window from the pane's scrollback and
// active grid. top is the content row shown at the top of the viewport, in the
// layout the Screen knows: one pad row, the history rows, then the active grid.
type terminalView struct {
	screen  *Screen
	session *ptySession
	top     int
}

// Measure implements element.Element. The content is the viewport height plus
// the scrollback rows and one reserved pad row, which keeps the scrollbar
// column reserved so the terminal width does not change when history appears.
func (t terminalView) Measure(c element.Constraints) element.Size {
	width := c.MaxWidth
	if width <= 0 {
		width = 1
	}
	viewport := c.Env.Element.Height
	if viewport <= 0 {
		viewport = t.screen.Rows()
	}
	return element.Size{
		Width:  width,
		Height: max(viewport, 1) + t.screen.ScrollbackLen() + 1,
	}
}

// Paint implements element.Element.
func (t terminalView) Paint(p *element.Painter) {
	size := p.Size()
	rows := p.Env().Parent.Height
	if size.Width <= 0 || rows <= 0 || t.screen == nil {
		return
	}
	if t.screen.Resize(size.Width, rows) && t.session != nil {
		_ = t.session.Resize(rows, size.Width)
	}
	t.screen.Blit(p, t.top, rows)
}
