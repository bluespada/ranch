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
	match, found, _ := n.selectMatchAt(p)
	if !found {
		return false
	}
	match.handler(text)
	return true
}

// SelectableAt reports whether a selection at p would reach a handler on the
// node covering p or one of its parents. The walk matches SelectAt, so a false
// result means dragging from p would highlight cells without ever calling
// OnSelect.
func (n Node) SelectableAt(p Point) bool {
	_, found, _ := n.selectMatchAt(p)
	return found
}

// SelectRectAt reports the rect of the deepest node whose OnSelect handler
// would receive a selection at p. The selection region is limited to this rect
// so a drag cannot grow across unrelated elements.
func (n Node) SelectRectAt(p Point) (Rect, bool) {
	match, found, _ := n.selectMatchAt(p)
	if !found {
		return Rect{}, false
	}
	return match.rect, true
}

// selectMatch is the selection handler a point reaches and the rect of the node
// that owns it.
type selectMatch struct {
	rect    Rect
	handler func(string)
}

// selectMatchAt walks the hit chain at p, returning the deepest selection
// handler, whether one was found, and whether p landed on the node or a painted
// descendant.
func (n Node) selectMatchAt(p Point) (selectMatch, bool, bool) {
	hit := n.Ink.Contains(p)
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		match, found, childHit := child.selectMatchAt(p)
		if found {
			return match, true, true
		}
		hit = hit || childHit
		if child.BlocksInput() && child.Rect.Contains(p) {
			return selectMatch{}, false, true
		}
	}
	if !hit {
		return selectMatch{}, false, false
	}
	handler, ok := SelectHandler(n)
	if !ok {
		return selectMatch{}, false, true
	}
	return selectMatch{rect: n.Rect, handler: handler}, true, true
}
