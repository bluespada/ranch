package element

import pkginput "github.com/bluespada/ranch/pkg/input"

// KeyHandler is implemented by elements that consume keys. The engine calls it
// on painted nodes before route and component handlers.
type KeyHandler interface {
	OnKey(pkginput.Key) bool
}

// KeyRectHandler is implemented by painted key handlers that need the rect they
// occupy, such as a list that sizes a page from its viewport height.
type KeyRectHandler interface {
	OnKeyRect(key pkginput.Key, rect Rect) bool
}

// KeyHandler reports the key handler of n and whether it has one.
func KeyHandlerOf(n Node) (KeyHandler, bool) {
	handler, ok := n.Element.(KeyHandler)
	return handler, ok
}

// OnKey dispatches key to the deepest last-painted handler in n's subtree. After
// a blocking sibling, only elements painted above it can handle the key.
func (n Node) OnKey(key pkginput.Key) bool {
	blocker := -1
	for i := len(n.Children) - 1; i >= 0; i-- {
		if n.Children[i].BlocksInput() {
			blocker = i
			break
		}
	}
	if blocker < 0 {
		for i := len(n.Children) - 1; i >= 0; i-- {
			if n.Children[i].OnKey(key) {
				return true
			}
		}
	} else {
		for i := len(n.Children) - 1; i > blocker; i-- {
			if n.Children[i].OnKey(key) {
				return true
			}
		}
		if handled := n.Children[blocker].OnKey(key); handled {
			return true
		}
	}
	if handler, ok := n.Element.(KeyRectHandler); ok {
		return handler.OnKeyRect(key, n.Rect)
	}
	handler, ok := KeyHandlerOf(n)
	return ok && handler.OnKey(key)
}
