package ranch

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
)

const imageHelperFetchLimit = 32 << 20

// imageHelperResult is one resolved picture. Publishing a finished result as an
// atomic pointer lets any goroutine call Resolve without a lock, and the loading
// gate makes the first load run once.
type imageHelperResult struct {
	image image.Image
	err   error
}

type imageHelperSource struct {
	loading   atomic.Bool
	loaded    atomic.Pointer[imageHelperResult]
	image     image.Image
	fallback  Element
	key       string
	load      func() (image.Image, error)
}

// Resolve implements ImageSource.
func (s *imageHelperSource) Resolve() (image.Image, error) {
	if result := s.loaded.Load(); result != nil {
		return s.cachedResult(result)
	}
	if s.loading.CompareAndSwap(false, true) {
		img, err := s.load()
		if err != nil || img == nil {
			s.fallback = imageHelperFallback(s.key)
			s.loaded.Store(&imageHelperResult{image: img, err: err})
			s.loading.Store(false)
			return img, err
		}
		s.loaded.Store(&imageHelperResult{image: img})
		s.loading.Store(false)
		return img, nil
	}
	for s.loading.Load() {
		runtime.Gosched()
	}
	return s.cachedResult(s.loaded.Load())
}

func (s *imageHelperSource) cachedResult(result *imageHelperResult) (image.Image, error) {
	if result.err != nil {
		return nil, result.err
	}
	if result.image == nil {
		return nil, fmt.Errorf("%w: %s", ErrImageDecode, s.key)
	}
	return result.image, nil
}

func (s *imageHelperSource) imageKey() string { return s.key }

// ImageFile returns a source that reads the image at path. Local files, HTTP
// URLs, and base64 data URLs are read on the first Resolve.
func ImageFile(path string) ImageSource {
	return &imageHelperSource{
		key: "file:" + path,
		load: func() (image.Image, error) {
			raw, err := readHelperImage(path)
			if err != nil {
				return nil, err
			}
			return decodeHelperImage(raw)
		},
	}
}

// ImageBytes returns a source that detects the format of raw image bytes. Bad
// data resolves to a placeholder text source instead of failing the frame.
func ImageBytes(data []byte) ImageSource {
	raw := append([]byte(nil), data...)
	return &imageHelperSource{
		key: "bytes:" + imageHelperHash(raw),
		load: func() (image.Image, error) {
			return decodeHelperImage(raw)
		},
	}
}

func imageHelperFallback(key string) Element {
	return Text{Child: "image: " + filepath.Base(strings.TrimPrefix(key, "file:"))}
}

func readHelperImage(path string) ([]byte, error) {
	if strings.HasPrefix(path, "data:") {
		return decodeHelperBase64(path)
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		client := &http.Client{}
		res, err := client.Get(path)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrImageFetch, err)
		}
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return nil, &ImageHTTPError{StatusCode: res.StatusCode, Status: res.Status}
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, imageHelperFetchLimit+1))
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrImageRead, err)
		}
		if len(raw) > imageHelperFetchLimit {
			return nil, ErrImageResponseTooLarge
		}
		return raw, nil
	}
	return os.ReadFile(path)
}

func decodeHelperBase64(value string) ([]byte, error) {
	comma := strings.IndexByte(value, ',')
	if comma < 0 {
		return nil, ErrImageMalformedDataURL
	}
	if !strings.Contains(strings.ToLower(value[:comma]), ";base64") {
		return nil, ErrImageDataURLNotBase64
	}
	value = value[comma+1:]
	for _, encoding := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding,
		base64.URLEncoding, base64.RawURLEncoding,
	} {
		if raw, err := encoding.DecodeString(value); err == nil {
			return raw, nil
		}
	}
	return nil, ErrImageInvalidBase64
}

func decodeHelperImage(raw []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrImageDecode, err)
	}
	return img, nil
}

func imageHelperHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}
