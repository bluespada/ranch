package element_test

import (
	"errors"
	stdimage "image"
	"image/color"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestImageFallbacks(t *testing.T) {
	t.Run("should_measure_zero_and_paint_nothing_without_a_source", func(t *testing.T) {
		img := element.Image{}
		if got := img.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 5}); got != (element.Size{}) {
			t.Fatalf("Measure() = %v, want zero without a source", got)
		}
		frame := paintImage(t, img, 4, 2)
		if frame.count() != 0 {
			t.Fatalf("drew %d cells without a source, want none", frame.count())
		}
	})

	t.Run("should_measure_zero_for_an_undecodable_source", func(t *testing.T) {
		img := element.Image{Source: element.ImageBinary("not base64!")}
		if got := img.Measure(element.Constraints{MaxWidth: 10}); got != (element.Size{}) {
			t.Fatalf("Measure() = %v, want zero for a failed decode", got)
		}
		frame := paintImage(t, img, 4, 2)
		if frame.count() != 0 {
			t.Fatalf("drew %d cells for a failed decode, want none", frame.count())
		}
	})

	t.Run("should_classify_decode_errors_through_the_source", func(t *testing.T) {
		_, err := element.ImageBinary("aGVsbG8=").Resolve() // "hello", not an image
		if !errors.Is(err, element.ErrImageDecode) {
			t.Fatalf("Resolve() error = %v, want ErrImageDecode", err)
		}
	})

	t.Run("should_draw_half_blocks_when_the_picture_is_tinted", func(t *testing.T) {
		source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 2, 2))
		for y := range 2 {
			for x := range 2 {
				source.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
		img := element.Image{
			Source: element.ImageBinary(pngBase64(t, source)),
			Style:  element.ImageStyle{Color: style.Red, BlendMode: element.BlendModeMultiply},
		}
		frame := paintImage(t, img, 2, 1)
		if frame.count() == 0 {
			t.Fatalf("drew no cells for a tinted image")
		}
		if got := frame.cells[point{0, 0}].rune; got != '▀' {
			t.Fatalf("rune = %q, want a half block for the tinted fallback", got)
		}
	})
}
