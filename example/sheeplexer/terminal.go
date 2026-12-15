package main

import "github.com/bluespada/ranch/pkg/element"

// terminalView is a custom element that renders one pty screen and keeps the
// child's window size in step with the rect it is painted into.
type terminalView struct {
	screen  *Screen
	session *ptySession
}

// Measure implements element.Element.
func (t terminalView) Measure(c element.Constraints) element.Size {
	width := c.MaxWidth
	if width <= 0 {
		width = 80
	}
	height := c.MaxHeight
	if height <= 0 {
		height = 24
	}
	return element.Size{Width: width, Height: height}
}

// Paint implements element.Element.
func (t terminalView) Paint(p *element.Painter) {
	size := p.Size()
	if size.Width <= 0 || size.Height <= 0 || t.screen == nil {
		return
	}
	if t.screen.Resize(size.Width, size.Height) && t.session != nil {
		_ = t.session.Resize(size.Height, size.Width)
	}
	t.screen.Blit(p)
}

// pane is one pty session with its screen.
type pane struct {
	title   string
	screen  *Screen
	session *ptySession
}

func newPane(title string, shell string) *pane {
	p := &pane{title: title, screen: newScreen(80, 24)}
	session, err := startPTY(shell, nil, 24, 80)
	if err != nil {
		p.screen.Feed([]byte("cannot start shell: " + err.Error() + "\r\n"))
		return p
	}
	p.session = session
	return p
}
