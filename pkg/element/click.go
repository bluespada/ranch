package element

// Clickable is implemented by elements that react to a pointer click. The set is
// closed to this package: a new element that handles clicks implements onClick.
type Clickable interface {
	onClick() func()
}

// Pressable is implemented by elements that react to a pointer press. The set is
// closed to this package: a new element that handles presses implements onPress.
type Pressable interface {
	onPress() func()
}

func (b Box) onClick() func() {
	return b.OnClick
}

func (b Box) onPress() func() {
	return b.OnPress
}

func (t Text) onClick() func() {
	return t.OnClick
}

func (t Text) onPress() func() {
	return t.OnPress
}

func (i Input) onClick() func() {
	return i.OnClick
}

// positionClickable is implemented by elements whose click handler needs the
// pointer position inside their own rect. The set is closed to this package: a
// new element that handles positioned clicks implements clickAt.
type positionClickable interface {
	clickAt(x, y int, size Size) func()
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
// cover p, bubbling up to the parents when a child does not handle it. A
// transparent parent receives the click when p landed on a painted descendant. It
// reports whether a handler ran.
func (n Node) ClickAt(p Point) bool {
	handled, _ := n.clickAt(p, true)
	return handled
}

// ClickableAt reports whether a click at p would reach a handler on the node
// covering p or one of its parents. The walk matches ClickAt, so a false result
// means pressing there can never run OnClick.
func (n Node) ClickableAt(p Point) bool {
	handled, _ := n.clickAt(p, false)
	return handled
}

// PressHandler reports the press handler of the element in n and whether it has one.
func PressHandler(n Node) (func(), bool) {
	pressable, ok := n.Element.(Pressable)
	if !ok {
		return nil, false
	}
	handler := pressable.onPress()
	return handler, handler != nil
}

// PressAt dispatches a press at p to the deepest element whose painted cells
// cover p, bubbling up to the parents when a child has no press handler. It
// reports whether a handler ran.
func (n Node) PressAt(p Point) bool {
	handled, _ := n.pressAt(p, true)
	return handled
}

// pressAt walks the hit chain at p, returning whether a press handler was found
// and whether p landed on the node or a painted descendant. When dispatch is
// false it reports the handler without calling it.
func (n Node) pressAt(p Point, dispatch bool) (bool, bool) {
	hit := n.Ink.Contains(p)
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		handled, childHit := child.pressAt(p, dispatch)
		if handled {
			return true, true
		}
		hit = hit || childHit
		if child.BlocksInput() && child.Rect.Contains(p) {
			return false, true
		}
	}
	if !hit {
		return false, false
	}
	handler, ok := PressHandler(n)
	if !ok {
		return false, true
	}
	if dispatch {
		handler()
	}
	return true, true
}

// clickAt walks the hit chain at p, returning whether a click handler was found
// and whether p landed on the node or a painted descendant. When dispatch is
// false it reports the handler without calling it.
func (n Node) clickAt(p Point, dispatch bool) (bool, bool) {
	hit := n.Ink.Contains(p)
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		handled, childHit := child.clickAt(p, dispatch)
		if handled {
			return true, true
		}
		hit = hit || childHit
		if child.BlocksInput() && child.Rect.Contains(p) {
			return false, true
		}
	}
	if !hit {
		return false, false
	}
	if clickable, ok := n.Element.(positionClickable); ok {
		local := Point{X: p.X - n.Rect.X, Y: p.Y - n.Rect.Y}
		if handler := clickable.clickAt(local.X, local.Y, n.Rect.Size()); handler != nil {
			if dispatch {
				handler()
			}
			return true, true
		}
	}
	handler, ok := ClickHandler(n)
	if !ok {
		return false, true
	}
	if dispatch {
		handler()
	}
	return true, true
}
