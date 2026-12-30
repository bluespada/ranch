package element

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"hash/fnv"
	stdimage "image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bluespada/ranch/pkg/style"
)

// Image draws a picture. The default path samples pixels into half-block cells,
// one pixel per column and two per cell. On a terminal that resolves Kitty
// placeholder cells, the picture is transmitted once at full resolution and
// drawn by placeholder text cells instead. Both paths scroll and clip like any
// other cell.
type Image struct {
	// Source supplies the picture. Use ImageNetwork or ImageBinary, or a custom
	// implementation of ImageSource.
	Source ImageSource
	// Width fixes the outer width in cells. Zero fits the content or the height.
	Width int
	// Height fixes the outer height in cells. Zero fits the content or the width.
	Height int
	// Style is the appearance of the image.
	Style ImageStyle
}

// ImageSource supplies a decoded image. Resolve may fetch, decode, or read from
// memory; callers are expected to cache the result.
type ImageSource interface {
	Resolve() (stdimage.Image, error)
}

// cachedImageResult is one resolved picture, published atomically so any
// goroutine can Resolve without a lock.
type cachedImageResult struct {
	image stdimage.Image
	err   error
}

// cachedImageSource loads one image once and keeps the result. The first caller
// claims the load with a CAS; the others spin until the result is published.
type cachedImageSource struct {
	loading atomic.Bool
	loaded  atomic.Pointer[cachedImageResult]
	load    func() (stdimage.Image, error)
	// key names the content for the image transmission cache.
	key string
}

// imageKey implements the content identity the Kitty path caches on.
func (s *cachedImageSource) imageKey() string {
	return s.key
}

// Resolve implements ImageSource.
func (s *cachedImageSource) Resolve() (stdimage.Image, error) {
	if result := s.loaded.Load(); result != nil {
		return result.image, result.err
	}
	if s.loading.CompareAndSwap(false, true) {
		img, err := s.load()
		s.loaded.Store(&cachedImageResult{image: img, err: err})
		s.loading.Store(false)
		return img, err
	}
	for s.loading.Load() {
		runtime.Gosched()
	}
	result := s.loaded.Load()
	return result.image, result.err
}

const (
	imageFetchTimeout = 10 * time.Second
	imageFetchLimit   = 32 << 20
)

// ImageNetwork returns a source that fetches and decodes an image from an http or
// https URL. A data URL is decoded from its base64 payload. The first Resolve
// performs the request and later calls return the cached picture or error.
func ImageNetwork(url string) ImageSource {
	return &cachedImageSource{key: "url:" + url, load: func() (stdimage.Image, error) {
		if strings.HasPrefix(url, "data:") {
			return decodeImageDataURL(url)
		}
		client := &http.Client{Timeout: imageFetchTimeout}
		res, err := client.Get(url)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrImageFetch, err)
		}
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return nil, &ImageHTTPError{StatusCode: res.StatusCode, Status: res.Status}
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, imageFetchLimit+1))
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrImageRead, err)
		}
		if len(body) > imageFetchLimit {
			return nil, ErrImageResponseTooLarge
		}
		return decodeImageBytes(body)
	}}
}

// ImageBinary returns a source from a base64 encoded image. It accepts standard
// and URL base64, with or without padding, and a data URL prefix.
func ImageBinary(data string) ImageSource {
	return &cachedImageSource{key: "data:" + dataHash(data), load: func() (stdimage.Image, error) {
		raw, err := decodeBase64Image(data)
		if err != nil {
			return nil, err
		}
		return decodeImageBytes(raw)
	}}
}

// dataHash names one encoded picture by its content, so the same bytes re-read
// address the transmission the terminal already holds.
func dataHash(data string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(data))
	return fmt.Sprintf("%016x", h.Sum64())
}

func decodeBase64Image(data string) ([]byte, error) {
	data = strings.TrimSpace(data)
	if strings.HasPrefix(data, "data:") {
		comma := strings.IndexByte(data, ',')
		if comma < 0 {
			return nil, ErrImageMalformedDataURL
		}
		header := strings.ToLower(data[:comma])
		if !strings.Contains(header, ";base64") {
			return nil, ErrImageDataURLNotBase64
		}
		data = data[comma+1:]
	}
	encodings := []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding,
		base64.URLEncoding, base64.RawURLEncoding,
	}
	for _, encoding := range encodings {
		if raw, err := encoding.DecodeString(data); err == nil {
			return raw, nil
		}
	}
	return nil, ErrImageInvalidBase64
}

func decodeImageDataURL(data string) (stdimage.Image, error) {
	raw, err := decodeBase64Image(data)
	if err != nil {
		return nil, err
	}
	return decodeImageBytes(raw)
}

func decodeImageBytes(data []byte) (stdimage.Image, error) {
	img, _, err := stdimage.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrImageDecode, err)
	}
	return img, nil
}

// naturalCellSize reports how many cells the image covers at one pixel per
// column and two pixel rows per cell.
func naturalCellSize(img stdimage.Image) (int, int) {
	bounds := img.Bounds()
	width := max(bounds.Dx(), 1)
	height := max((bounds.Dy()+1)/2, 1)
	return width, height
}

// fitCells scales a natural cell size into available cells while keeping the
// aspect ratio. It does not enlarge unless allowGrow is set.
func fitCells(naturalWidth, naturalHeight, availableWidth, availableHeight int, allowGrow bool) (int, int) {
	if availableWidth <= 0 || availableHeight <= 0 {
		return 1, 1
	}
	if !allowGrow && naturalWidth <= availableWidth && naturalHeight <= availableHeight {
		return naturalWidth, naturalHeight
	}
	scale := math.Min(float64(availableWidth)/float64(naturalWidth), float64(availableHeight)/float64(naturalHeight))
	if !allowGrow {
		scale = math.Min(scale, 1)
	}
	width := max(int(math.Floor(float64(naturalWidth)*scale+0.5)), 1)
	height := max(int(math.Floor(float64(naturalHeight)*scale+0.5)), 1)
	return min(width, availableWidth), min(height, availableHeight)
}

// box reports the cell size the Image asks for before parent constraints.
func (i Image) box(naturalWidth, naturalHeight int) (int, int) {
	width, height := i.Width, i.Height
	switch {
	case width <= 0 && height <= 0:
		return naturalWidth, naturalHeight
	case width <= 0:
		width = max(int(math.Ceil(float64(height)*float64(naturalWidth)/float64(naturalHeight))), 1)
	case height <= 0:
		height = max(int(math.Ceil(float64(width)*float64(naturalHeight)/float64(naturalWidth))), 1)
	}
	return max(width, 1), max(height, 1)
}

func (i Image) resolve() stdimage.Image {
	if i.Source == nil {
		return nil
	}
	img, err := i.Source.Resolve()
	if err != nil {
		return nil
	}
	return img
}

// Measure implements Element. It reports the box the image occupies, clamped to
// the parent constraints while keeping the aspect ratio.
func (i Image) Measure(c Constraints) Size {
	img := i.resolve()
	if img == nil {
		return Size{}
	}
	naturalWidth, naturalHeight := naturalCellSize(img)
	width, height := i.box(naturalWidth, naturalHeight)
	if c.MaxWidth > 0 && width > c.MaxWidth {
		height = max(int(math.Floor(float64(height)*float64(c.MaxWidth)/float64(width)+0.5)), 1)
		width = c.MaxWidth
	}
	if c.MaxHeight > 0 && height > c.MaxHeight {
		width = max(int(math.Floor(float64(width)*float64(c.MaxHeight)/float64(height)+0.5)), 1)
		height = c.MaxHeight
	}
	return Size{Width: width, Height: height}
}

// tinted reports whether the style changes pixel colors, which the placeholder
// path cannot do because the terminal draws the transmitted picture itself.
func (i Image) tinted() bool {
	return i.Style.Color != style.Default && i.Style.BlendMode != BlendModeNormal
}

// graphics resolves the drawing path for this image. A per-image override wins
// over the runtime's detected path.
func (i Image) graphics(env Env) ImageGraphics {
	graphics := env.Graphics
	if i.Style.Protocol != ImageProtocolAuto {
		capability := capabilityFor(i.Style.Protocol)
		graphics.Protocol, graphics.Placeholders = capability.Protocol, capability.Placeholders
	}
	return graphics
}

// Paint implements Element. It samples the image into half-block cells, or
// transmits it and paints Kitty placeholder cells when the terminal supports
// them. Transparent halves leave the terminal background in place.
func (i Image) Paint(p *Painter) {
	size := p.Size()
	if size.Width <= 0 || size.Height <= 0 {
		return
	}
	graphics := i.graphics(p.Env())
	if graphics.Protocol == ImageProtocolNone {
		return
	}
	img := i.resolve()
	if img == nil {
		return
	}
	naturalWidth, naturalHeight := naturalCellSize(img)
	if graphics.Protocol == ImageProtocolKitty && graphics.Placeholders && graphics.Sink != nil &&
		!i.Style.Repeat && !i.tinted() {
		allowGrow := i.Width > 0 || i.Height > 0
		width, height := fitCells(naturalWidth, naturalHeight, size.Width, size.Height, allowGrow)
		offsetX := i.Style.Alignment.horizontalOffset(width, size.Width)
		offsetY := i.Style.Alignment.verticalOffset(height, size.Height)
		if i.paintKitty(p, img, offsetX, offsetY, width, height, graphics.Sink) {
			return
		}
	}
	if i.Style.Repeat {
		tileWidth, tileHeight := naturalWidth, naturalHeight
		if tileWidth > size.Width || tileHeight > size.Height {
			tileWidth, tileHeight = fitCells(naturalWidth, naturalHeight, size.Width, size.Height, false)
		}
		startX := 0
		if tileWidth < size.Width {
			offset := i.Style.Alignment.horizontalOffset(tileWidth, size.Width)
			if offset > 0 {
				startX = offset - tileWidth
			}
		}
		startY := 0
		if tileHeight < size.Height {
			offset := i.Style.Alignment.verticalOffset(tileHeight, size.Height)
			if offset > 0 {
				startY = offset - tileHeight
			}
		}
		for y := startY; y < size.Height; y += tileHeight {
			for x := startX; x < size.Width; x += tileWidth {
				i.drawTile(p, img, x, y, tileWidth, tileHeight)
			}
		}
		return
	}
	allowGrow := i.Width > 0 || i.Height > 0
	width, height := fitCells(naturalWidth, naturalHeight, size.Width, size.Height, allowGrow)
	offsetX := i.Style.Alignment.horizontalOffset(width, size.Width)
	offsetY := i.Style.Alignment.verticalOffset(height, size.Height)
	i.drawTile(p, img, offsetX, offsetY, width, height)
}

// drawTile samples img into a cols by rows cell box at x, y.
func (i Image) drawTile(p *Painter, img stdimage.Image, x, y, cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	rowsPixels := rows * 2
	for row := range rows {
		for col := range cols {
			top := i.sample(img, col, row*2, cols, rowsPixels)
			bottom := i.sample(img, col, row*2+1, cols, rowsPixels)
			topOn := top.a >= 128
			bottomOn := bottom.a >= 128
			if !topOn && !bottomOn {
				continue
			}
			topColor := i.blend(top)
			bottomColor := i.blend(bottom)
			switch {
			case topOn && bottomOn:
				p.Set(x+col, y+row, '▀', style.Style{
					Fg: style.RGB(topColor.r, topColor.g, topColor.b),
					Bg: style.RGB(bottomColor.r, bottomColor.g, bottomColor.b),
				})
			case topOn:
				p.Set(x+col, y+row, '▀', style.Style{
					Fg: style.RGB(topColor.r, topColor.g, topColor.b),
				})
			default:
				p.Set(x+col, y+row, '▄', style.Style{
					Fg: style.RGB(bottomColor.r, bottomColor.g, bottomColor.b),
				})
			}
		}
	}
}

type imagePixel struct {
	r, g, b, a uint8
}

// sample reads one pixel of the scaled grid that stands for cols by pixelRows
// pixels. A bilinear read keeps large reductions from dropping detail.
func (i Image) sample(img stdimage.Image, x, y, cols, pixelRows int) imagePixel {
	bounds := img.Bounds()
	sourceWidth, sourceHeight := bounds.Dx(), bounds.Dy()
	if sourceWidth <= 0 || sourceHeight <= 0 || cols <= 0 || pixelRows <= 0 {
		return imagePixel{}
	}
	sx := (float64(x)+0.5)*float64(sourceWidth)/float64(cols) - 0.5
	sy := (float64(y)+0.5)*float64(sourceHeight)/float64(pixelRows) - 0.5
	x0 := int(math.Floor(sx))
	y0 := int(math.Floor(sy))
	dx := sx - float64(x0)
	dy := sy - float64(y0)
	read := func(px, py int) color.NRGBA {
		px = min(max(px, 0), sourceWidth-1)
		py = min(max(py, 0), sourceHeight-1)
		return color.NRGBAModel.Convert(img.At(bounds.Min.X+px, bounds.Min.Y+py)).(color.NRGBA)
	}
	c00, c10 := read(x0, y0), read(x0+1, y0)
	c01, c11 := read(x0, y0+1), read(x0+1, y0+1)
	mix := func(a, b, c, d uint8) uint8 {
		top := float64(a) + (float64(b)-float64(a))*dx
		bottom := float64(c) + (float64(d)-float64(c))*dx
		return uint8(math.Round(top + (bottom-top)*dy))
	}
	return imagePixel{
		r: mix(c00.R, c10.R, c01.R, c11.R),
		g: mix(c00.G, c10.G, c01.G, c11.G),
		b: mix(c00.B, c10.B, c01.B, c11.B),
		a: mix(c00.A, c10.A, c01.A, c11.A),
	}
}

// blend applies the tint and blend mode to one sampled pixel.
func (i Image) blend(pixel imagePixel) imagePixel {
	if i.Style.BlendMode == BlendModeNormal || i.Style.Color == style.Default {
		return pixel
	}
	tr, tg, tb, ok := i.Style.Color.RGB()
	if !ok {
		return pixel
	}
	apply := func(pixel, tint uint8) uint8 {
		switch i.Style.BlendMode {
		case BlendModeMultiply:
			return uint8(uint16(pixel) * uint16(tint) / 255)
		case BlendModeScreen:
			return 255 - uint8(uint16(255-pixel)*uint16(255-tint)/255)
		case BlendModeOverlay:
			if pixel < 128 {
				return uint8(2 * uint16(pixel) * uint16(tint) / 255)
			}
			return 255 - uint8(2*uint16(255-pixel)*uint16(255-tint)/255)
		default:
			return pixel
		}
	}
	return imagePixel{
		r: apply(pixel.r, tr),
		g: apply(pixel.g, tg),
		b: apply(pixel.b, tb),
		a: pixel.a,
	}
}
