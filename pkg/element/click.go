package element

// Clickable is implemented by elements that react to a pointer click. The set is
// closed to this package: a new element that handles clicks implements onClick.
type Clickable interface {
	onClick() func()
}

func (b Box) onClick() func() {
	return b.OnClick
}

func (t Text) onClick() func() {
	return t.OnClick
}

func (i Input) onClick() func() {
	return i.OnClick
}

// ClickHandler reports the click handler of the element in n and whether it has one.
func ClickHandler(n Node) (func(), bool) {
	clickable, ok := n.Element.(Clickable)
	if !ok {
		return nil, false
	}
	handler := clickable.onClick()
	return handler, handler != nil
}

// Click runs the click handler of the element in this node and reports whether one
// ran.
func (n Node) Click() bool {
	handler, ok := ClickHandler(n)
	if !ok {
		return false
	}
	handler()
	return true
}

// ClickAt dispatches a click at p to the deepest clickable node whose painted cells
// cover p, bubbling up to the parents when a child does not handle it. It reports
// whether a handler ran.
func (n Node) ClickAt(p Point) bool {
	for i := len(n.Children) - 1; i >= 0; i-- {
		if n.Children[i].Ink.Contains(p) && n.Children[i].ClickAt(p) {
			return true
		}
	}
	if !n.Ink.Contains(p) {
		return false
	}
	return n.Click()
}
