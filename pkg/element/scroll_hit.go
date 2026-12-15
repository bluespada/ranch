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
		if handler, ok := n.Children[i].ScrollAt(p); ok {
			return handler, true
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
