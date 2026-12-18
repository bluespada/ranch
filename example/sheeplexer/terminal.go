package main

import "github.com/bluespada/ranch/pkg/element"

// terminalView is the scrollable content of one pane. It paints the visible
// window from the pane's scrollback and active grid; the pane resizes the
// screen and pty in its scope build, so Measure and Paint stay pure. top is the
// content row shown at the top of the viewport, in the layout the Screen
// knows: one pad row, the history rows, then the active grid. rows is the
// viewport height the pane laid out.
type terminalView struct {
	screen *Screen
	top    int
	rows   int
}

// Measure implements element.Element. The content is the viewport height plus
// the scrollback rows and one reserved pad row, which keeps the scrollbar
// column reserved so the terminal width does not change when history appears.
func (t terminalView) Measure(c element.Constraints) element.Size {
	width := c.MaxWidth
	if width <= 0 {
		width = 1
	}
	viewport := t.rows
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
	rows := t.rows
	if rows <= 0 {
		rows = p.Env().Parent.Height
	}
	if size.Width <= 0 || rows <= 0 || t.screen == nil {
		return
	}
	t.screen.Blit(p, t.top, rows)
}
