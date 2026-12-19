package ranch

// KeyHandler is implemented by components that handle keys. It reports whether
// the key was handled, which stops the rest of the routing chain.
type KeyHandler interface {
	OnKey(key Key) bool
}
