package main

import (
	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// dividerView paints the shared border between two panes and is the drag
// handle for that border. It draws the line itself and the junction cells where
// the divider meets the pane frames.
type dividerView struct {
	vertical bool
	color    ranch.Color
	edges    ranch.ResizeEdges
	onResize func(ranch.Size)
}

// Measure implements element.Element. A vertical divider takes one column and
// stretches to the height of the row it sits in; a horizontal divider takes one
// row and stretches to the width. Reporting zero on the cross axis leaves the
// pane frames to decide the body height, so the bottom bar keeps its row.
func (d dividerView) Measure(c element.Constraints) element.Size {
	if d.vertical {
		return element.Size{Width: 1}
	}
	return element.Size{Height: 1}
}

// Paint implements element.Element.
func (d dividerView) Paint(p *element.Painter) {
	size := p.Size()
	if size.Width <= 0 || size.Height <= 0 {
		return
	}
	st := style.Style{Fg: d.color}
	if d.vertical {
		for y := 0; y < size.Height; y++ {
			ch := '│'
			switch y {
			case 0:
				ch = '┬'
			case size.Height - 1:
				ch = '┴'
			}
			p.Set(0, y, ch, st)
		}
		return
	}
	for x := 0; x < size.Width; x++ {
		ch := '─'
		switch x {
		case 0:
			ch = '├'
		case size.Width - 1:
			ch = '┤'
		}
		p.Set(x, 0, ch, st)
	}
}

// ResizeHandle implements element.Resizable, so the pointer drags the divider
// it painted.
func (d dividerView) ResizeHandle() (func(ranch.Size), ranch.ResizeEdges) {
	return d.onResize, d.edges
}
