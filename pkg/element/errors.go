// Image decoding, fetching, and transmission errors. They are package-level
// values so a caller can tell a malformed source from an oversized transmission
// with errors.Is, and so each failure has one definition.
package element

import "errors"

// ErrPasteUnhandled tells the engine to insert pasted text with its default
// handling instead of the text PasteHandler returned. Any other error from
// PasteHandler has the same effect.
var ErrPasteUnhandled = errors.New("input: paste not handled")

// Image errors.
var (
	// ErrImageEmptyBox reports a placeholder box with no columns or rows.
	ErrImageEmptyBox = errors.New("image: empty placeholder box")
	// ErrImageBoxTooLarge reports a placeholder box past the protocol's
	// diacritic table.
	ErrImageBoxTooLarge = errors.New("image: placeholder box exceeds the diacritic table")
	// ErrImageTransmissionTooLarge reports a picture over the transmission bound.
	ErrImageTransmissionTooLarge = errors.New("image: transmission too large")
	// ErrImageMalformedDataURL reports a data URL without a payload separator.
	ErrImageMalformedDataURL = errors.New("image: malformed data URL")
	// ErrImageDataURLNotBase64 reports a data URL that does not declare base64.
	ErrImageDataURLNotBase64 = errors.New("image: data URL is not base64")
	// ErrImageInvalidBase64 reports base64 that none of the accepted encodings
	// could decode.
	ErrImageInvalidBase64 = errors.New("image: invalid base64 data")
	// ErrImageResponseTooLarge reports a network body over the fetch limit.
	ErrImageResponseTooLarge = errors.New("image: response too large")
	// ErrImageHTTPStatus is the class of an ImageHTTPError.
	ErrImageHTTPStatus = errors.New("image: unexpected HTTP status")
	// ErrImageFetch reports a transport failure before a response arrived.
	ErrImageFetch = errors.New("image: fetch failed")
	// ErrImageRead reports a failure while reading a response body.
	ErrImageRead = errors.New("image: read failed")
	// ErrImageDecode reports a body the linked decoders could not decode.
	ErrImageDecode = errors.New("image: decode failed")
	// ErrImageEncode reports a picture the Kitty path could not encode as PNG.
	ErrImageEncode = errors.New("image: PNG encode failed")
)

// ImageHTTPError is a non-2xx response from ImageNetwork. It carries the status
// code for callers that want to retry differently, and it unwraps to
// ErrImageHTTPStatus for callers that only classify the failure.
type ImageHTTPError struct {
	// StatusCode is the HTTP status code.
	StatusCode int
	// Status is the status line, such as "500 Internal Server Error".
	Status string
}

// Error implements error.
func (e *ImageHTTPError) Error() string {
	return "image: " + e.Status
}

// Unwrap reports the error class.
func (e *ImageHTTPError) Unwrap() error {
	return ErrImageHTTPStatus
}
