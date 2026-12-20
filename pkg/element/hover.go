package element

// Hoverable is implemented by elements that react to pointer motion over their
// painted cells. The set is closed to this package: a new element that handles
// hover implements onHover and onLeave.
type Hoverable interface {
	onHover() func(Point)
	onLeave() func()
}

// HoverHandler reports the hover handler of the element in n and whether it has
// one.
func HoverHandler(n Node) (func(Point), bool) {
	hoverable, ok := n.Element.(Hoverable)
	if !ok {
		return nil, false
	}
	handler := hoverable.onHover()
	return handler, handler != nil
}

// LeaveHandler reports the leave handler of the element in n and whether it has
// one.
func LeaveHandler(n Node) (func(), bool) {
	hoverable, ok := n.Element.(Hoverable)
	if !ok {
		return nil, false
	}
	handler := hoverable.onLeave()
	return handler, handler != nil
}

// HoverAt dispatches a pointer motion at p to the deepest hoverable node whose
// painted cells cover p, bubbling to parents. The handler receives p in the
// node's local coordinates. It reports whether a handler ran.
func (n Node) HoverAt(p Point) bool {
	_, local, handler, _, ok := n.HoverTargetAt(p)
	if !ok || handler == nil {
		return false
	}
	handler(local)
	return true
}

// HoverTargetAt reports the hover target under p: the node path, the point in
// the node's local coordinates, the hover handler, and the leave handler. The
// engine uses the path to call OnLeave when the pointer moves to another node.
func (n Node) HoverTargetAt(p Point) (path []int, local Point, handler func(Point), leave func(), ok bool) {
	return n.hoverTargetAt(p, nil)
}

func (n Node) hoverTargetAt(p Point, prefix []int) (path []int, local Point, handler func(Point), leave func(), ok bool) {
	hit := n.Ink.Contains(p)
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		if path, local, handler, leave, ok := child.hoverTargetAt(p, append(append([]int(nil), prefix...), i)); ok {
			return path, local, handler, leave, true
		}
		hit = hit || child.Rect.Contains(p)
		if child.BlocksInput() && child.Rect.Contains(p) {
			return nil, Point{}, nil, nil, false
		}
	}
	if !hit {
		return nil, Point{}, nil, nil, false
	}
	handler, ok = HoverHandler(n)
	if !ok {
		return nil, Point{}, nil, nil, false
	}
	leave, _ = LeaveHandler(n)
	return prefix, Point{X: p.X - n.Rect.X, Y: p.Y - n.Rect.Y}, handler, leave, true
}
