package main

import (
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/bluespada/ranch"
)

// previewResult is one completed preview. It is copied into preview state on
// the render goroutine, so the worker never touches the UI tree.
type previewResult struct {
	Source  ranch.ImageSource
	Text    string
	Failure string
}

// loadPreview reads or decodes path. It may block; callers run it on a worker.
func loadPreview(path string, dir bool) previewResult {
	if dir || path == "" {
		return previewResult{}
	}
	file, err := os.Open(path)
	if err != nil {
		return previewResult{Failure: err.Error()}
	}
	defer file.Close()

	if isImage(path) {
		picture, _, err := image.Decode(file)
		if err != nil {
			return previewResult{Failure: "cannot decode image: " + err.Error()}
		}
		return previewResult{Source: &previewImageSource{picture: downscaledPicture(picture)}}
	}

	data, err := io.ReadAll(file)
	if err != nil {
		return previewResult{Failure: err.Error()}
	}
	text := string(data)
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "")
	}
	text = strings.TrimRight(text, "\r\n\t ")
	if text == "" {
		text = "(empty file)"
	}
	return previewResult{Text: text}
}

// maxPreviewDimension bounds the long edge handed to ranch.Image. The Kitty
// path PNG-encodes the picture during Paint on the render goroutine, so
// bounding the size bounds that hitch; a terminal cell needs far fewer pixels
// than a full-resolution photo.
const maxPreviewDimension = 960

// downscaledPicture shrinks img to at most maxPreviewDimension on its long
// edge by box averaging. Pictures already within the bound pass through
// unchanged.
func downscaledPicture(img image.Image) image.Image {
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if max(width, height) <= maxPreviewDimension {
		return img
	}
	scale := float64(maxPreviewDimension) / float64(max(width, height))
	outWidth := max(int(float64(width)*scale), 1)
	outHeight := max(int(float64(height)*scale), 1)
	out := image.NewRGBA(image.Rect(0, 0, outWidth, outHeight))
	for y := range outHeight {
		y0 := bounds.Min.Y + y*height/outHeight
		y1 := bounds.Min.Y + (y+1)*height/outHeight
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := range outWidth {
			x0 := bounds.Min.X + x*width/outWidth
			x1 := bounds.Min.X + (x+1)*width/outWidth
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, b, a, n uint32
			for sy := y0; sy < min(y1, bounds.Max.Y); sy++ {
				for sx := x0; sx < min(x1, bounds.Max.X); sx++ {
					c := color.NRGBAModel.Convert(img.At(sx, sy)).(color.NRGBA)
					r += uint32(c.R)
					g += uint32(c.G)
					b += uint32(c.B)
					a += uint32(c.A)
					n++
				}
			}
			if n > 0 {
				out.SetRGBA(x, y, color.RGBA{uint8(r / n), uint8(g / n), uint8(b / n), uint8(a / n)})
			}
		}
	}
	return out
}

// isImage reports whether the extension names one of the linked decoders.
func isImage(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	default:
		return false
	}
}
