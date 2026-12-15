package screen

import "errors"

// ErrUnknownMode reports a mode value that carries bits this build does not
// know.
var ErrUnknownMode = errors.New("screen: unknown mode")
