package element_test

import (
	"bytes"
	"encoding/base64"
	stdimage "image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func pngBase64(t *testing.T, img stdimage.Image) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode() error = %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func paintImage(t *testing.T, img element.Image, width, height int) *frameRecorder {
	t.Helper()
	frame := newFrameRecorder(width, height)
	painter := element.NewPainterIn(frame, element.Rect{Width: width, Height: height}, element.Env{Terminal: element.Size{Width: width, Height: height}})
	img.Paint(painter)
	return frame
}

// fakeImageSink records the transmissions and resident ids the Kitty path
// reports while a frame is painted.
type fakeImageSink struct {
	resident  map[uint32]bool
	sequences []string
}

func (s *fakeImageSink) HasImage(id uint32) bool {
	return s.resident[id]
}

func (s *fakeImageSink) UseImage(id uint32, sequence string) {
	if sequence != "" {
		s.sequences = append(s.sequences, sequence)
	}
	s.resident[id] = true
}

func TestImageHalfBlock(t *testing.T) {
	t.Run("should_draw_the_top_and_bottom_pixels_of_each_cell", func(t *testing.T) {
		source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 2, 2))
		for x := range 2 {
			source.SetNRGBA(x, 0, color.NRGBA{R: 255, A: 255})
			source.SetNRGBA(x, 1, color.NRGBA{B: 255, A: 255})
		}
		img := element.Image{Source: element.ImageBinary(pngBase64(t, source))}
		frame := paintImage(t, img, 2, 1)

		for x := range 2 {
			cell, ok := frame.cells[point{x, 0}]
			if !ok {
				t.Fatalf("cell %d not drawn", x)
			}
			if cell.rune != '▀' {
				t.Fatalf("rune = %q, want the upper half block", cell.rune)
			}
			if cell.style.Fg != style.RGB(255, 0, 0) || cell.style.Bg != style.RGB(0, 0, 255) {
				t.Fatalf("colors = fg %v bg %v, want red over blue", cell.style.Fg, cell.style.Bg)
			}
		}
	})

	t.Run("should_leave_a_transparent_half_to_the_terminal", func(t *testing.T) {
		source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 1, 2))
		source.SetNRGBA(0, 0, color.NRGBA{})
		source.SetNRGBA(0, 1, color.NRGBA{B: 255, A: 255})
		img := element.Image{Source: element.ImageBinary(pngBase64(t, source))}
		frame := paintImage(t, img, 1, 1)

		cell, ok := frame.cells[point{0, 0}]
		if !ok {
			t.Fatalf("cell not drawn")
		}
		if cell.rune != '▄' {
			t.Fatalf("rune = %q, want the lower half block", cell.rune)
		}
		if cell.style.Fg != style.RGB(0, 0, 255) || cell.style.Bg != style.Default {
			t.Fatalf("colors = fg %v bg %v, want blue with default background", cell.style.Fg, cell.style.Bg)
		}
	})

	t.Run("should_skip_a_fully_transparent_image", func(t *testing.T) {
		source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 2, 2))
		img := element.Image{Source: element.ImageBinary(pngBase64(t, source))}
		frame := paintImage(t, img, 2, 1)
		if frame.count() != 0 {
			t.Fatalf("drew %d cells, want none for transparent pixels", frame.count())
		}
	})

	t.Run("should_measure_two_pixel_rows_per_cell", func(t *testing.T) {
		source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 4, 3))
		for y := range 3 {
			for x := range 4 {
				source.SetNRGBA(x, y, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
			}
		}
		img := element.Image{Source: element.ImageBinary(pngBase64(t, source))}
		got := img.Measure(element.Constraints{MaxWidth: 80})
		want := element.Size{Width: 4, Height: 2}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})
}

func TestImageKitty(t *testing.T) {
	newSink := func() *fakeImageSink {
		return &fakeImageSink{resident: make(map[uint32]bool)}
	}
	env := func(sink element.ImageSink, protocol element.ImageProtocol, placeholders bool) element.Env {
		return element.Env{
			Terminal: element.Size{Width: 4, Height: 2},
			Graphics: element.ImageGraphics{
				Protocol:     protocol,
				Placeholders: placeholders,
				Sink:         sink,
			},
		}
	}
	source := func(t *testing.T) element.ImageSource {
		t.Helper()
		img := stdimage.NewNRGBA(stdimage.Rect(0, 0, 4, 4))
		for y := range 4 {
			for x := range 4 {
				img.SetNRGBA(x, y, color.NRGBA{R: 20, G: 30, B: 40, A: 255})
			}
		}
		return element.ImageBinary(pngBase64(t, img))
	}

	t.Run("should_transmit_once_and_paint_placeholder_cells", func(t *testing.T) {
		sink := newSink()
		image := element.Image{Source: source(t)}
		frame := newFrameRecorder(4, 2)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 2}, env(sink, element.ImageProtocolKitty, true))

		image.Paint(painter)

		if len(sink.sequences) != 1 {
			t.Fatalf("transmissions = %d, want 1", len(sink.sequences))
		}
		seq := sink.sequences[0]
		for _, want := range []string{"\x1b_G", "a=T", "f=100", "U=1", "\x1b\\"} {
			if !strings.Contains(seq, want) {
				t.Fatalf("transmission does not contain %q", want)
			}
		}
		for y := range 2 {
			for x := range 4 {
				cell, ok := frame.cells[point{x, y}]
				if !ok {
					t.Fatalf("cell (%d,%d) not drawn", x, y)
				}
				if cell.rune != '\U0010EEEE' {
					t.Fatalf("cell (%d,%d) rune = %q, want a placeholder", x, y, cell.rune)
				}
				if x == 0 && cell.marks == "" {
					t.Fatalf("cell (0,%d) has no row mark", y)
				}
				if x > 0 && cell.marks != "" {
					t.Fatalf("cell (%d,%d) carries marks, want inheritance from the left", x, y)
				}
			}
		}

		// A second frame uses the resident picture and does not transmit again.
		frame = newFrameRecorder(4, 2)
		painter = element.NewPainterIn(frame, element.Rect{Width: 4, Height: 2}, env(sink, element.ImageProtocolKitty, true))
		image.Paint(painter)
		if len(sink.sequences) != 1 {
			t.Fatalf("second frame transmitted again: %d sequences", len(sink.sequences))
		}
	})

	t.Run("should_keep_the_graphics_capability_in_a_child_painter", func(t *testing.T) {
		sink := newSink()
		picture := element.Image{Source: source(t)}
		frame := newFrameRecorder(4, 2)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 2}, env(sink, element.ImageProtocolKitty, true))

		element.Box{Children: []element.Element{picture}}.Paint(painter)

		if len(sink.sequences) != 1 {
			t.Fatalf("transmissions = %d, want 1 from the nested image", len(sink.sequences))
		}
		if got := frame.cells[point{0, 0}].rune; got != '\U0010EEEE' {
			t.Fatalf("rune = %q, want a placeholder inside the box", got)
		}
	})

	t.Run("should_draw_half_blocks_without_placeholder_support", func(t *testing.T) {
		sink := newSink()
		image := element.Image{Source: source(t)}
		frame := newFrameRecorder(4, 2)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 2}, env(sink, element.ImageProtocolKitty, false))

		image.Paint(painter)

		if len(sink.sequences) != 0 {
			t.Fatalf("transmissions = %d, want none without placeholder support", len(sink.sequences))
		}
		cell := frame.cells[point{0, 0}]
		if cell.rune != '▀' {
			t.Fatalf("rune = %q, want a half block", cell.rune)
		}
	})

	t.Run("should_draw_half_blocks_without_a_sink", func(t *testing.T) {
		image := element.Image{Source: source(t)}
		frame := newFrameRecorder(4, 2)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 2},
			element.Env{Terminal: element.Size{Width: 4, Height: 2}})

		image.Paint(painter)

		if got := frame.cells[point{0, 0}].rune; got != '▀' {
			t.Fatalf("rune = %q, want a half block", got)
		}
	})

	t.Run("should_draw_nothing_when_the_protocol_is_none", func(t *testing.T) {
		image := element.Image{Source: source(t)}
		frame := newFrameRecorder(4, 2)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 2}, env(nil, element.ImageProtocolNone, false))

		image.Paint(painter)

		if frame.count() != 0 {
			t.Fatalf("drew %d cells, want none", frame.count())
		}
	})
}

func TestImageStyle(t *testing.T) {
	white := stdimage.NewNRGBA(stdimage.Rect(0, 0, 1, 2))
	for y := range 2 {
		white.SetNRGBA(0, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}
	filled := func(t *testing.T, width, height int, solid color.NRGBA) *frameRecorder {
		t.Helper()
		source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 1, 2))
		for y := range 2 {
			source.SetNRGBA(0, y, solid)
		}
		img := element.Image{Source: element.ImageBinary(pngBase64(t, source))}
		return paintImage(t, img, width, height)
	}

	t.Run("should_align_the_picture_inside_the_rect", func(t *testing.T) {
		source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 4, 2))
		for y := range 2 {
			for x := range 4 {
				source.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
			}
		}
		img := element.Image{
			Source: element.ImageBinary(pngBase64(t, source)),
			Width:  4,
			Height: 2,
			Style:  element.ImageStyle{Alignment: element.AlignmentBottom},
		}
		frame := paintImage(t, img, 4, 2)
		if frame.drew(0, 0) {
			t.Fatalf("row 0 = %q, want blank space above the bottom-aligned image", frame.row(0))
		}
		if !frame.drew(0, 1) {
			t.Fatalf("row 1 was not drawn, want the image at the bottom")
		}
	})

	t.Run("should_align_horizontally_to_the_right", func(t *testing.T) {
		source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 1, 2))
		for y := range 2 {
			source.SetNRGBA(0, y, color.NRGBA{R: 255, A: 255})
		}
		img := element.Image{
			Source: element.ImageBinary(pngBase64(t, source)),
			Width:  3,
			Height: 2,
			Style:  element.ImageStyle{Alignment: element.AlignmentRight},
		}
		frame := paintImage(t, img, 3, 2)
		if frame.drew(0, 0) {
			t.Fatalf("column 0 drawn, want the image at the right edge")
		}
		if !frame.drew(2, 0) || !frame.drew(2, 1) {
			t.Fatalf("right column not drawn, want the image at the right edge")
		}
	})

	t.Run("should_tile_when_repeat_is_set", func(t *testing.T) {
		source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 1, 2))
		for y := range 2 {
			source.SetNRGBA(0, y, color.NRGBA{G: 255, A: 255})
		}
		img := element.Image{
			Source: element.ImageBinary(pngBase64(t, source)),
			Width:  3,
			Height: 2,
			Style:  element.ImageStyle{Repeat: true},
		}
		frame := paintImage(t, img, 3, 2)
		for y := range 2 {
			for x := range 3 {
				if !frame.drew(x, y) {
					t.Fatalf("cell (%d,%d) not drawn, want a repeated tile", x, y)
				}
			}
		}
	})

	t.Run("should_blend_the_tint_with_multiply", func(t *testing.T) {
		img := element.Image{
			Source: element.ImageBinary(pngBase64(t, white)),
			Style: element.ImageStyle{
				Color:     style.Red,
				BlendMode: element.BlendModeMultiply,
			},
		}
		frame := paintImage(t, img, 1, 1)
		cell := frame.cells[point{0, 0}]
		want := style.RGB(128, 0, 0)
		if cell.style.Fg != want || cell.style.Bg != want {
			t.Fatalf("colors = fg %v bg %v, want red tint %v", cell.style.Fg, cell.style.Bg, want)
		}
	})

	t.Run("should_leave_pixels_unchanged_with_default_style", func(t *testing.T) {
		frame := filled(t, 1, 1, color.NRGBA{G: 255, A: 255})
		cell := frame.cells[point{0, 0}]
		if cell.style.Bg != style.RGB(0, 255, 0) {
			t.Fatalf("background = %v, want green", cell.style.Bg)
		}
	})
}

func TestImageSource(t *testing.T) {
	t.Run("should_fetch_a_network_image_once", func(t *testing.T) {
		source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 1, 2))
		for y := range 2 {
			source.SetNRGBA(0, y, color.NRGBA{R: 200, A: 255})
		}
		data := pngBase64(t, source)
		var requests atomic.Int64
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			raw, _ := base64.StdEncoding.DecodeString(data)
			w.Header().Set("Content-Type", "image/png")
			w.Write(raw)
		}))
		defer server.Close()

		img := element.ImageNetwork(server.URL + "/pic.png")
		if _, err := img.Resolve(); err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}
		if _, err := img.Resolve(); err != nil {
			t.Fatalf("second Resolve() error = %v", err)
		}
		if got := requests.Load(); got != 1 {
			t.Fatalf("requests = %d, want 1 cached fetch", got)
		}
	})

	t.Run("should_decode_a_data_url", func(t *testing.T) {
		source := stdimage.NewNRGBA(stdimage.Rect(0, 0, 2, 2))
		source.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
		url := "data:image/png;base64," + pngBase64(t, source)
		if _, err := element.ImageNetwork(url).Resolve(); err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}
	})

	t.Run("should_report_invalid_base64", func(t *testing.T) {
		if _, err := element.ImageBinary("not base64!").Resolve(); err == nil {
			t.Fatalf("Resolve() error = nil, want invalid base64 error")
		}
	})

	t.Run("should_report_a_missing_network_image", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		defer server.Close()
		img := element.ImageNetwork(server.URL)
		if _, err := img.Resolve(); err == nil {
			t.Fatalf("Resolve() error = nil, want a status error")
		}
	})
}

func TestAlignmentStyles(t *testing.T) {
	t.Run("should_align_text_lines", func(t *testing.T) {
		frame := newFrameRecorder(6, 1)
		text := element.Text{Child: "hi", Style: element.TextStyle{Alignment: element.AlignmentRight}}
		painter := element.NewPainterIn(frame, element.Rect{Width: 6, Height: 1}, element.Env{Terminal: element.Size{Width: 6, Height: 1}})
		text.Paint(painter)
		if got := frame.row(0); got != "    hi" {
			t.Fatalf("row = %q, want right-aligned text", got)
		}
	})

	t.Run("should_align_input_text", func(t *testing.T) {
		frame := newFrameRecorder(6, 1)
		input := element.Input{Value: "hi", Style: element.InputStyle{Alignment: element.AlignmentRight}}
		painter := element.NewPainterIn(frame, element.Rect{Width: 6, Height: 1}, element.Env{Terminal: element.Size{Width: 6, Height: 1}})
		input.Paint(painter)
		if got := frame.row(0); got != "    hi" {
			t.Fatalf("row = %q, want right-aligned input value", got)
		}
	})

	t.Run("should_align_box_children_with_the_alignment_field", func(t *testing.T) {
		frame := newFrameRecorder(6, 1)
		box := element.Box{
			Style:    element.BoxStyle{Alignment: element.AlignmentRight},
			Children: []element.Element{element.Text{Child: "hi"}},
		}
		painter := element.NewPainterIn(frame, element.Rect{Width: 6, Height: 1}, element.Env{Terminal: element.Size{Width: 6, Height: 1}})
		box.Paint(painter)
		if got := frame.row(0); got != "    hi" {
			t.Fatalf("row = %q, want the child aligned right", got)
		}
	})

	t.Run("should_keep_justify_between_as_an_alias", func(t *testing.T) {
		if element.JustifyBetween != element.JustifySpaceBetween {
			t.Fatalf("JustifyBetween = %v, want JustifySpaceBetween", element.JustifyBetween)
		}
	})
}

func TestColorRGB(t *testing.T) {
	if r, g, b, ok := style.RGB(1, 2, 3).RGB(); !ok || r != 1 || g != 2 || b != 3 {
		t.Fatalf("RGB() = %d %d %d %v, want 1 2 3 true", r, g, b, ok)
	}
	if r, g, b, ok := style.Hex(0x112233).RGB(); !ok || r != 0x11 || g != 0x22 || b != 0x33 {
		t.Fatalf("Hex RGB() = %d %d %d %v, want 17 34 51 true", r, g, b, ok)
	}
	if _, _, _, ok := style.Default.RGB(); ok {
		t.Fatalf("Default.RGB() ok = true, want false")
	}
}
