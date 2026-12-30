// Package goid identifies the calling goroutine without allocating.
package goid

// Current returns the runtime g pointer of the calling goroutine. It is an
// opaque identity: equal on every call from one goroutine and different across
// goroutines. Two goroutines never share a g.
func Current() uintptr
