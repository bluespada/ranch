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
// it. A transparent parent receives the selection when p landed on a painted
// descendant. It reports whether a handler ran.
func (n Node) SelectAt(p Point, text string) bool {
	handled, _ := n.selectAt(p, text, true)
	return handled
}

// SelectableAt reports whether a selection at p would reach a handler on the
// node covering p or one of its parents. The walk matches SelectAt, so a false
// result means dragging from p would highlight cells without ever calling
// OnSelect.
func (n Node) SelectableAt(p Point) bool {
	handled, _ := n.selectAt(p, "", false)
	return handled
}

// selectAt walks the hit chain at p, returning whether a selection handler was
// found and whether p landed on the node or a painted descendant. When dispatch
// is false it reports the handler without calling it.
func (n Node) selectAt(p Point, text string, dispatch bool) (bool, bool) {
	hit := n.Ink.Contains(p)
	for i := len(n.Children) - 1; i >= 0; i-- {
		handled, childHit := n.Children[i].selectAt(p, text, dispatch)
		if handled {
			return true, true
		}
		hit = hit || childHit
	}
	if !hit {
		return false, false
	}
	handler, ok := SelectHandler(n)
	if !ok {
		return false, true
	}
	if dispatch {
		handler(text)
	}
	return true, true
}
