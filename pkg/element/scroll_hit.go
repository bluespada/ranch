package element

// ScrollTargetPath is implemented by wrappers whose scrollable content is a
// painted child. ScrollTargetPath returns the path the engine should scroll for
// pointer input over the wrapper.
type ScrollTargetPath interface {
	ScrollTargetPath(path []int) []int
}

// ScrollCommand is one automatic scroll action produced by pointer input.
type ScrollCommand struct {
	// Path identifies the painted scroll view the action targets.
	Path []int
	// Delta adds rows or columns to the current offset when Fraction is false.
	Delta int
	// Fraction sets the offset as a fraction of the scroll range when true.
	Fraction float64
	// UseFraction selects Fraction over Delta.
	UseFraction bool
}

// Scrollable is implemented by scrollable elements. The wheel is handled by
// the engine, so the marker method has no callback.
type Scrollable interface {
	ScrollViewMarker()
}

func (s ScrollView) ScrollViewMarker() {}

// ScrollAt reports the path of the deepest scrollable element covering p.
func (n Node) ScrollAt(p Point) ([]int, bool) {
	return n.scrollPath(p, nil)
}

// scrollPath walks the painted tree, tracking the child-index path so input can
// address the engine-owned offset store. A scrollable matches on its layout
// rect: the wheel over a view scrolls it even on cells its content left blank,
// which matches how blocking layers claim the wheel by rect.
func (n Node) scrollPath(p Point, path []int) ([]int, bool) {
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		childPath := appendChildPath(path, i)
		if found, ok := child.scrollPath(p, childPath); ok {
			return found, true
		}
		if child.BlocksInput() && child.Rect.Contains(p) {
			return nil, false
		}
	}
	if !n.Rect.Contains(p) {
		return nil, false
	}
	if _, ok := n.Element.(Scrollable); !ok {
		return nil, false
	}
	return path, true
}

// appendChildPath returns a fresh path for one node level.
func appendChildPath(path []int, index int) []int {
	next := make([]int, len(path)+1)
	copy(next, path)
	next[len(path)] = index
	return next
}

// ScrollBarAt reports the click command and drag handler for a bar under p.
func (n Node) ScrollBarAt(p Point) (func(Point) ScrollCommand, ScrollCommand, bool) {
	return n.scrollBarAt(p, nil)
}

// scrollBarAt finds the deepest bar under p and maps the point to an offset.
func (n Node) scrollBarAt(p Point, path []int) (func(Point) ScrollCommand, ScrollCommand, bool) {
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		childPath := appendChildPath(path, i)
		if drag, command, ok := child.scrollBarAt(p, childPath); ok {
			return drag, command, true
		}
		if child.BlocksInput() && child.Rect.Contains(p) {
			return nil, ScrollCommand{}, false
		}
	}
	if !n.Ink.Contains(p) {
		return nil, ScrollCommand{}, false
	}
	draggable, ok := n.Element.(ScrollBarDraggable)
	if !ok {
		return nil, ScrollCommand{}, false
	}
	local := Point{X: p.X - n.Rect.X, Y: p.Y - n.Rect.Y}
	return draggable.ScrollBarDrag(local, n.Rect, n.Env, path)
}

// ScrollBarDraggable is implemented by elements whose bar reacts to a drag.
type ScrollBarDraggable interface {
	ScrollBarDrag(local Point, rect Rect, env Env, path []int) (func(Point) ScrollCommand, ScrollCommand, bool)
}
