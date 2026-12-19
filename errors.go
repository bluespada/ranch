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

	// ErrEmptyStoreKey reports a store created without a key.
	ErrEmptyStoreKey = errors.New("ranch: store key is empty")
	// ErrStoreInRender reports a store created while Render is running.
	ErrStoreInRender = errors.New("ranch: create stores before Render")
	// ErrNilStore reports a method called on a nil store.
	ErrNilStore = errors.New("ranch: nil store")
	// ErrNilMutation reports Store.Update called without a mutation.
	ErrNilMutation = errors.New("ranch: nil store mutation")

	// ErrApplicationType reports a value Render cannot turn into a component.
	ErrApplicationType = errors.New("ranch: Render does not accept")

	// ErrNoNavigator reports a navigation call made while no Runtime.Render
	// loop is running.
	ErrNoNavigator = errors.New("ranch: no active navigator")
	// ErrNavigatorClosed reports a navigation call whose render loop ended
	// before the route opened or closed.
	ErrNavigatorClosed = errors.New("ranch: navigator closed")
	// ErrNilRoute reports NavPush, NavModal, or NavPushAndRemove called without
	// route content.
	ErrNilRoute = errors.New("ranch: nil route")
	// ErrRouteType reports route content that is not a Component, an Element, or
	// a func() Element.
	ErrRouteType = errors.New("ranch: route does not accept")
	// ErrRouteRemoved reports a route that was removed from the stack by
	// NavPushAndRemove before it closed on its own.
	ErrRouteRemoved = errors.New("ranch: route removed from the stack")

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
