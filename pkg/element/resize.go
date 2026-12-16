package element

// ResizeEdges selects the edges of a box a pointer drag can move. Combine values
// with |.
type ResizeEdges uint8

// Resize edges. A Box with no Resize set uses ResizeRight and ResizeBottom.
const (
	// ResizeTop lets the pointer drag the top edge.
	ResizeTop ResizeEdges = 1 << iota
	// ResizeRight lets the pointer drag the right edge.
	ResizeRight
	// ResizeBottom lets the pointer drag the bottom edge.
	ResizeBottom
	// ResizeLeft lets the pointer drag the left edge.
	ResizeLeft
)

// defaultResizeEdges are the edges a resizable box uses when Resize is zero.
const defaultResizeEdges = ResizeRight | ResizeBottom

// Resizable is implemented by elements whose edge reacts to a pointer drag.
// Box and Table implement it, and a custom element can too by returning the
// handler to run on a drag and the edges that can be grabbed. The element must
// paint the cells it wants draggable, because a drag only starts on its ink.
type Resizable interface {
	ResizeHandle() (func(Size), ResizeEdges)
}

// ResizeHandle implements Resizable.
func (b Box) ResizeHandle() (func(Size), ResizeEdges) {
	edges := b.Resize
	if edges == 0 {
		edges = defaultResizeEdges
	}
	return b.OnResize, edges
}

// ResizeHandle implements Resizable.
func (t Table[T]) ResizeHandle() (func(Size), ResizeEdges) {
	edges := t.Resize
	if edges == 0 {
		edges = defaultResizeEdges
	}
	return t.OnResize, edges
}

// ResizeAt reports the resize handler of the deepest resizable node whose
// enabled edge covers p, together with the edges the drag moves. A point inside
// the box, or on an edge the box did not enable, reports false.
//
// A drag only starts on a painted cell, matching clicks and selection, so a
// border or background marks the edge the pointer can grab.
func (n Node) ResizeAt(p Point) (func(Size), ResizeEdges, bool) {
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		if handler, edges, ok := child.ResizeAt(p); ok {
			return handler, edges, true
		}
		if child.BlocksInput() && child.Rect.Contains(p) {
			return nil, 0, false
		}
	}
	if !n.Ink.Contains(p) {
		return nil, 0, false
	}
	resizable, ok := n.Element.(Resizable)
	if !ok {
		return nil, 0, false
	}
	handler, edges := resizable.ResizeHandle()
	if handler == nil {
		return nil, 0, false
	}
	hit := edgeAt(n.Rect, p, edges)
	if hit == 0 {
		return nil, 0, false
	}
	return handler, hit, true
}

// edgeAt reports which enabled edges of rect contain p.
func edgeAt(rect Rect, p Point, edges ResizeEdges) ResizeEdges {
	if rect.Width <= 0 || rect.Height <= 0 || !rect.Contains(p) {
		return 0
	}
	var hit ResizeEdges
	if edges&ResizeTop != 0 && p.Y == rect.Y {
		hit |= ResizeTop
	}
	if edges&ResizeBottom != 0 && p.Y == rect.Y+rect.Height-1 {
		hit |= ResizeBottom
	}
	if edges&ResizeLeft != 0 && p.X == rect.X {
		hit |= ResizeLeft
	}
	if edges&ResizeRight != 0 && p.X == rect.X+rect.Width-1 {
		hit |= ResizeRight
	}
	return hit
}
