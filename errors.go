package ranch

import (
	"errors"

	"github.com/bluespada/ranch/internal/engine"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

// PanicError is the error Runtime.Render returns after it recovers a panic from
// application code. Value is the argument panic was called with and Stack is
// the stack of the panicking goroutine at recovery.
type PanicError = engine.PanicError

// ImageHTTPError is a non-2xx response from ImageNetwork.
type ImageHTTPError = element.ImageHTTPError

// Errors the root package reports.
var (
	// ErrScreenMode reports a ScreenMode value that carries a bit this build
	// does not know.
	ErrScreenMode = screen.ErrUnknownMode

	// ErrApplicationType reports a value Render cannot turn into a component.
	ErrApplicationType = errors.New("ranch: Render does not accept")

	// ErrPasteUnhandled tells the engine to insert pasted text with its default
	// handling instead of the text an InputPasteHandler returned.
	ErrPasteUnhandled = element.ErrPasteUnhandled

	// ErrPanic reports that Runtime.Render recovered from a panic raised by
	// application code (Render, a scope build, a state mutation, an element, or a
	// lifecycle handler). The terminal is restored and Render returns a
	// *PanicError that wraps ErrPanic.
	ErrPanic = engine.ErrPanic

	// Image errors.
	ErrImageEmptyBox             = element.ErrImageEmptyBox
	ErrImageBoxTooLarge          = element.ErrImageBoxTooLarge
	ErrImageTransmissionTooLarge = element.ErrImageTransmissionTooLarge
	ErrImageMalformedDataURL     = element.ErrImageMalformedDataURL
	ErrImageDataURLNotBase64     = element.ErrImageDataURLNotBase64
	ErrImageInvalidBase64        = element.ErrImageInvalidBase64
	ErrImageResponseTooLarge     = element.ErrImageResponseTooLarge
	ErrImageHTTPStatus           = element.ErrImageHTTPStatus
	ErrImageFetch                = element.ErrImageFetch
	ErrImageRead                 = element.ErrImageRead
	ErrImageDecode               = element.ErrImageDecode
	ErrImageEncode               = element.ErrImageEncode
)
