package element

// Hit reports the deepest node that painted the cell p lands on.
//
// Among overlapping siblings the last painted child wins, because painting order
// puts it on top. A point on cells no node painted reports false, so the blank tail
// of a row is not a hit even when the row's layout rect covers it.
func (n Node) Hit(p Point) (Node, bool) {
	for i := len(n.Children) - 1; i >= 0; i-- {
		if child, found := n.Children[i].Hit(p); found {
			return child, true
		}
	}
	if n.Ink.Contains(p) {
		return n, true
	}
	return Node{}, false
}
