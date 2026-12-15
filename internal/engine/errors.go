package engine

import "errors"

// Errors the engine reports.
var (
	// ErrNilRoot is returned by Run when it gets no element builder.
	ErrNilRoot = errors.New("engine: root is nil")
	// ErrNoElement is returned when the element builder returns nothing.
	ErrNoElement = errors.New("engine: root returned no element")
)
