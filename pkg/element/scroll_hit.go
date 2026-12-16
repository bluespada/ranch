package element

// Scrollable is implemented by elements that handle pointer wheel events. The set
// is closed to this package: a new element that scrolls implements onWheel.
type Scrollable interface {
	onWheel() func(delta int)
}

func (s ScrollView) onWheel() func(delta int) {
	return s.OnScroll
}

// ScrollHandler reports the wheel handler of the element in n and whether it has
// one.
func ScrollHandler(n Node) (func(int), bool) {
	scrollable, ok := n.Element.(Scrollable)
	if !ok {
		return nil, false
	}
	handler := scrollable.onWheel()
	return handler, handler != nil
}

// ScrollAt reports the wheel handler of the deepest scrollable node whose rect
// covers p, so the innermost view under the pointer scrolls first. It reports false
// when no scrollable node is under p.
func (n Node) ScrollAt(p Point) (func(int), bool) {
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		if handler, ok := child.ScrollAt(p); ok {
			return handler, true
		}
		if child.BlocksInput() && child.Rect.Contains(p) {
			return nil, false
		}
	}
	if !n.Rect.Contains(p) {
		return nil, false
	}
	handler, ok := ScrollHandler(n)
	if !ok {
		return nil, false
	}
	return handler, true
}

// scrollBarDraggable is implemented by elements whose scrollbar responds to a
// pointer drag. The set is closed to this package: a new element implements
// scrollBarDrag.
type scrollBarDraggable interface {
	scrollBarDrag(local Point, rect Rect, env Env) func(Point)
}

// ScrollBarAt reports a scrollbar drag for the deepest scrollbar covering p. The
// returned function takes pointer points in frame coordinates and calls the
// scrollbar's OnScrollTo whenever the mapped fraction changes. It reports false
// when p is not on a scrollbar that has an OnScrollTo handler.
func (n Node) ScrollBarAt(p Point) (func(Point), bool) {
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		if drag, ok := child.ScrollBarAt(p); ok {
			return drag, true
		}
		if child.BlocksInput() && child.Rect.Contains(p) {
			return nil, false
		}
	}
	if !n.Ink.Contains(p) {
		return nil, false
	}
	draggable, ok := n.Element.(scrollBarDraggable)
	if !ok {
		return nil, false
	}
	local := Point{X: p.X - n.Rect.X, Y: p.Y - n.Rect.Y}
	drag := draggable.scrollBarDrag(local, n.Rect, n.Env)
	if drag == nil {
		return nil, false
	}
	return drag, true
}
