package ranch

import (
	"errors"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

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
