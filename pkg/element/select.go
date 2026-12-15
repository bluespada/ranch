package element

// Selectable is implemented by elements that react to a drag selection. The set
// is closed to this package: a new element that handles selections implements
// onSelect.
type Selectable interface {
	onSelect() func(string)
}

func (b Box) onSelect() func(string) {
	return b.OnSelect
}

func (t Text) onSelect() func(string) {
	return t.OnSelect
}

// SelectHandler reports the selection handler of the element in n and whether it
// has one.
func SelectHandler(n Node) (func(string), bool) {
	selectable, ok := n.Element.(Selectable)
	if !ok {
		return nil, false
	}
	handler := selectable.onSelect()
	return handler, handler != nil
}

// SelectAt dispatches a selection at p to the deepest selectable node whose
// painted cells cover p, bubbling up to the parents when a child does not handle
// it. It reports whether a handler ran.
func (n Node) SelectAt(p Point, text string) bool {
	for i := len(n.Children) - 1; i >= 0; i-- {
		if n.Children[i].Ink.Contains(p) && n.Children[i].SelectAt(p, text) {
			return true
		}
	}
	if !n.Ink.Contains(p) {
		return false
	}
	handler, ok := SelectHandler(n)
	if !ok {
		return false
	}
	handler(text)
	return true
}
