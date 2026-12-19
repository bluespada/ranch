package element

// ResizeEdges selects the edges of a box a pointer drag can move. Combine values
// with |.
type ResizeEdges uint8

// Resize edges. ResizeNone means the element is not resizable.
const (
	// ResizeTop lets the pointer drag the top edge.
	ResizeTop ResizeEdges = 1 << iota
	// ResizeRight lets the pointer drag the right edge.
	ResizeRight
	// ResizeBottom lets the pointer drag the bottom edge.
	ResizeBottom
	// ResizeLeft lets the pointer drag the left edge.
	ResizeLeft

	// ResizeNone selects no edges, so dragging does not resize.
	ResizeNone ResizeEdges = 0
	// ResizeHoriz selects the left and right edges.
	ResizeHoriz = ResizeLeft | ResizeRight
	// ResizeVert selects the top and bottom edges.
	ResizeVert = ResizeTop | ResizeBottom
	// ResizeBoth selects all four edges.
	ResizeBoth = ResizeTop | ResizeRight | ResizeBottom | ResizeLeft
)

// Resizable is implemented by elements whose edge reacts to a pointer drag.
// The handler receives the resolved total size the element should take.
type Resizable interface {
	ResizeHandle() (func(Size), ResizeEdges)
}

// ResizeLimits is an optional interface for elements that bound the size a drag
// can resolve. Zero in either dimension means that dimension is unbounded.
type ResizeLimits interface {
	ResizeLimits() (min, max Size)
}

// ResizeHandle implements Resizable.
func (b Box) ResizeHandle() (func(Size), ResizeEdges) {
	return b.OnResize, b.Resize
}

// ResizeHandle implements Resizable.
func (t Table[T]) ResizeHandle() (func(Size), ResizeEdges) {
	return t.OnResize, t.Resize
}

// ResizeLimits implements ResizeLimits with the box style bounds.
func (b Box) ResizeLimits() (lower, upper Size) {
	return Size{Width: max(b.Style.MinWidth, 0), Height: max(b.Style.MinHeight, 0)},
		Size{Width: max(b.Style.MaxWidth, 0), Height: max(b.Style.MaxHeight, 0)}
}

// ResizeLimits implements ResizeLimits with unbounded sizes.
func (t Table[T]) ResizeLimits() (lower, upper Size) {
	return Size{}, Size{}
}

// ResizeAt reports the resize handler of the deepest resizable node whose
// enabled edge covers p, together with the edges the drag moves. A point inside
// the box, or on an edge the box did not enable, reports false. A blocked child
// covering p stops the walk before the node is considered.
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
	resizable, ok := n.Element.(Resizable)
	if !ok {
		return nil, 0, false
	}
	handler, edges := resizable.ResizeHandle()
	if handler == nil || edges == 0 {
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
