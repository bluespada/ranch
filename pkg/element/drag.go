package element

// DragEvent is one position of an active pointer drag. Both points are frame
// cells, so Delta reports how far the pointer moved since the press.
type DragEvent struct {
	// Start is the frame cell where the left-button press started the drag.
	Start Point
	// Point is the current pointer cell in the frame.
	Point Point
}

// Delta reports how far the pointer moved since the drag started.
func (e DragEvent) Delta() Point {
	return Point{X: e.Point.X - e.Start.X, Y: e.Point.Y - e.Start.Y}
}

// DragCallbacks holds the callbacks one drag target receives. Any callback may
// be nil.
type DragCallbacks struct {
	// Start runs when a drag starts. A low-level drag starts on the press; a
	// value drag starts after the pointer leaves the pressed cell.
	Start func(DragEvent)
	// Drag runs on every pointer motion while the button is held.
	Drag func(DragEvent)
	// End runs when the button is released.
	End func(DragEvent)
	// Item is the value a drop zone receives. HasItem marks a value drag, which
	// preserves OnClick on a press that does not move and resolves drop zones.
	Item    DragItem
	HasItem bool
	// Click runs when a value drag is released without moving.
	Click func()
}

// empty reports whether no callback would run for a drag.
func (c DragCallbacks) empty() bool {
	return c.Start == nil && c.Drag == nil && c.End == nil && !c.HasItem
}

// DragSource is implemented by elements that react to a pointer drag. A drag
// starts on a left-button press over the element's painted cells and ends on
// release.
type DragSource interface {
	DragHandle() DragCallbacks
}

// DragRegion wraps a child and reports pointer drags over its painted cells.
// It draws nothing itself; the child supplies the visible content.
type DragRegion struct {
	Child Element
	// OnDragStart runs when a left-button press lands on the region.
	OnDragStart func(DragEvent)
	// OnDrag runs on every pointer motion while the button is held.
	OnDrag func(DragEvent)
	// OnDragEnd runs when the button is released.
	OnDragEnd func(DragEvent)
}

// Measure implements Element.
func (r DragRegion) Measure(c Constraints) Size {
	if r.Child == nil {
		return Size{}
	}
	return r.Child.Measure(c)
}

// Paint implements Element.
func (r DragRegion) Paint(p *Painter) {
	if r.Child == nil {
		return
	}
	size := p.Size()
	p.Child(r.Child, Rect{Width: size.Width, Height: size.Height})
}

// DragHandle implements DragSource.
func (r DragRegion) DragHandle() DragCallbacks {
	return DragCallbacks{Start: r.OnDragStart, Drag: r.OnDrag, End: r.OnDragEnd}
}

// flexGrow forwards the child's flex weight so a wrapper keeps its layout.
func (r DragRegion) flexGrow() int { return childFlexGrow(r.Child) }

func (r DragRegion) flexShrink() int { return childFlexShrink(r.Child) }

func (r DragRegion) flexMinMax(row bool) (lower, upper int) {
	return childFlexMinMax(row, r.Child)
}

// DragAt reports the drag callbacks of the deepest draggable node whose painted
// cells cover p, together with the rect of that node. A blocked child covering p
// stops the walk before the node is considered.
func (n Node) DragAt(p Point) (DragCallbacks, Rect, bool) {
	hit := n.Ink.Contains(p)
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		callbacks, rect, found, childHit := child.dragAt(p)
		if found {
			return callbacks, rect, true
		}
		hit = hit || childHit
		if child.BlocksInput() && child.Rect.Contains(p) {
			return DragCallbacks{}, Rect{}, false
		}
	}
	if !hit {
		return DragCallbacks{}, Rect{}, false
	}
	draggable, ok := n.Element.(DragSource)
	if !ok {
		return DragCallbacks{}, Rect{}, false
	}
	callbacks := draggable.DragHandle()
	if callbacks.empty() {
		return DragCallbacks{}, Rect{}, false
	}
	return callbacks, n.Rect, true
}

func (n Node) dragAt(p Point) (DragCallbacks, Rect, bool, bool) {
	hit := n.Ink.Contains(p)
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		callbacks, rect, found, childHit := child.dragAt(p)
		if found {
			return callbacks, rect, true, true
		}
		hit = hit || childHit
		if child.BlocksInput() && child.Rect.Contains(p) {
			return DragCallbacks{}, Rect{}, false, true
		}
	}
	if !hit {
		return DragCallbacks{}, Rect{}, false, false
	}
	draggable, ok := n.Element.(DragSource)
	if !ok {
		return DragCallbacks{}, Rect{}, false, true
	}
	callbacks := draggable.DragHandle()
	if callbacks.empty() {
		return DragCallbacks{}, Rect{}, false, true
	}
	return callbacks, n.Rect, true, true
}
