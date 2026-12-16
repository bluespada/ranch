package element

// InputBlocker is implemented by an element that absorbs input over its rect so
// elements painted before it do not receive clicks, selections, scrolls,
// resizes, or keyboard focus. The navigator paints a modal route with an
// element that implements this interface, which keeps the page behind the modal
// from receiving pointer or key input.
//
// The block covers the node's layout rect, including cells the element did not
// paint. Returning false leaves input unchanged.
type InputBlocker interface {
	BlocksInput() bool
}

// BlocksInput reports whether the element of n shields elements painted before
// it.
func (n Node) BlocksInput() bool {
	blocker, ok := n.Element.(InputBlocker)
	return ok && blocker.BlocksInput()
}

// InputBlockedAt reports whether a blocking element painted above p absorbs
// input at p.
func (n Node) InputBlockedAt(p Point) bool {
	if n.BlocksInput() && n.Rect.Contains(p) {
		return true
	}
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		if child.BlocksInput() && child.Rect.Contains(p) {
			return true
		}
		if child.InputBlockedAt(p) {
			return true
		}
	}
	return false
}
