package engine

import (
	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

// resizeWindowBuffer gives a window buffer the given size, keeping the rows it
// already holds where the size allows.
func resizeWindowBuffer(b *renderer.Buffer, width, height int) {
	switch {
	case b.Size().Width != width:
		b.Resize(width, height)
	case height > b.Size().Height:
		b.Grow(height)
	case height < b.Size().Height:
		b.Truncate(height)
	}
}

// clearRows blanks rows rows of b from row on, keeping the row count.
func (e *Engine) clearRows(b *renderer.Buffer, row, rows, width int) {
	if rows <= 0 || width <= 0 {
		return
	}
	count := width * rows
	if cap(e.copyCells) < count {
		e.copyCells = make([]renderer.RetainedCell, count)
	}
	cells := e.copyCells[:count]
	for i := range cells {
		cells[i] = renderer.RetainedCell{Rune: ' '}
	}
	if cap(e.copyMarks) < count {
		e.copyMarks = make([]string, count)
	}
	clear(e.copyMarks[:count])
	b.RestoreRaw(element.Rect{X: 0, Y: row, Width: width, Height: rows}, cells, nil)
}

// prepareInlineWindow aligns the front window buffer with the rows the screen
// shows after the frame scrolled, and prepares the back buffer to paint the new
// window. Rows that moved up keep their cells, so the diff reports only the
// rows that actually changed.
func (e *Engine) prepareInlineWindow(previousTop, offset, windowRows, width int) {
	front := e.front
	shift := offset - previousTop
	fits := front.Size().Height == windowRows && front.Size().Width == width
	switch {
	case fits && shift == 0:
		e.back.Prepare(front, width, windowRows)
	case shift == 0 && front.Size().Width == width:
		// The block grew or shrank on screen: the rows above keep their
		// content and the new rows arrive blank.
		resizeWindowBuffer(front, width, windowRows)
		e.back.Prepare(front, width, windowRows)
	case shift > 0 && shift < windowRows && fits:
		e.copyRows(front, 0, front, shift, windowRows-shift, width)
		e.clearRows(front, windowRows-shift, shift, width)
		e.back.Prepare(front, width, windowRows)
	default:
		resizeWindowBuffer(front, width, windowRows)
		front.Clear()
		e.back.Clear()
		e.back.Prepare(front, width, windowRows)
	}
}

// paintInlineCache paints the whole inline frame into the frame cache at
// logical frame coordinates. It returns the frame wrapper that recorded the
// native cursor, so the caller can place it.
func (e *Engine) paintInlineCache(tree element.Element, width, treeHeight int, env element.Env) *windowFrame {
	if e.frameCache == nil {
		e.frameCache = renderer.NewBuffer(width, treeHeight)
	} else {
		resizeWindowBuffer(e.frameCache, width, treeHeight)
	}
	// A full frame repaint paints rows that moved; cells the new tree does not
	// reach would keep last frame's text and show up as leftovers.
	e.frameCache.Clear()
	e.frameCache.ResetAnimations()
	frame := newWindowFrame(e.frameCache, 0, treeHeight)
	painter := element.ResetPainter(e.painter, frame, element.Rect{Width: width, Height: treeHeight}, env)
	e.paintingFull = true
	tree.Paint(painter)
	e.paintingFull = false
	e.painter = painter
	e.animations = append(e.animations[:0], e.frameCache.Animations()...)
	e.frame = element.Rect{Width: width, Height: treeHeight}
	e.nodes = painter.Advanced().Nodes()
	e.root = element.Node{Element: tree, Rect: e.frame, Ink: painter.Ink(), Env: env, Children: e.nodes}
	return frame
}

// fillInlineWindow copies the window rows of the frame cache into the back
// buffer, which becomes the front buffer after the frame.
func (e *Engine) fillInlineWindow(offset, windowRows, width int) {
	e.back.Clear()
	e.back.Prepare(nil, width, windowRows)
	e.copyRows(e.back, 0, e.frameCache, offset, windowRows, width)
}

// syncInlineCache copies the painted window rows into the full frame cache, so
// a later reprint has every row the terminal has not scrolled away.
func (e *Engine) syncInlineCache(offset, windowRows, width, treeHeight int) {
	if e.frameCache == nil || e.frameCache.Size().Width != width {
		e.frameCache = renderer.NewBuffer(width, treeHeight)
	} else {
		resizeWindowBuffer(e.frameCache, width, treeHeight)
	}
	e.copyRows(e.frameCache, offset, e.back, 0, windowRows, width)
}

// windowSelection returns the selection moved into the window buffer rows. Rows
// above the window have no buffer cells and drop out of the highlight.
func windowSelection(s *renderer.Selection, top int) *renderer.Selection {
	if s == nil || top == 0 {
		return s
	}
	moved := *s
	moved.Anchor.Y -= top
	moved.Focus.Y -= top
	moved.Bounds.Y -= top
	return &moved
}
