package engine

import (
	"errors"
	"fmt"
	"runtime/debug"
)

// ErrPanic reports that the render loop recovered from a panic raised by
// application code: Render, a scope build, a state mutation, an element, or a
// lifecycle handler. The terminal is restored and Run returns a PanicError
// instead of the process exiting.
var ErrPanic = errors.New("ranch: recovered panic")

// PanicError is the error Run returns when application code panicked. Value is
// the argument panic was called with; Stack is the stack of the panicking
// goroutine, captured at recovery.
type PanicError struct {
	Value any
	Stack []byte
}

// Error implements error.
func (e *PanicError) Error() string {
	return fmt.Sprintf("%s: %v", ErrPanic, e.Value)
}

// Unwrap reports ErrPanic and, when the panic value is an error, that error, so
// errors.Is and errors.As reach both.
func (e *PanicError) Unwrap() []error {
	if err, ok := e.Value.(error); ok {
		return []error{ErrPanic, err}
	}
	return []error{ErrPanic}
}

// guard runs fn and converts a panic into a PanicError. A panic in a runtime or
// application goroutine that cannot return an error is the caller's to surface.
func guard(fn func()) (err *PanicError) {
	defer func() {
		if value := recover(); value != nil {
			err = recoverPanic(value)
		}
	}()
	fn()
	return nil
}

// recoverPanic wraps a recovered panic value with the current stack.
func recoverPanic(value any) *PanicError {
	return &PanicError{Value: value, Stack: debug.Stack()}
}
