package engine

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func encodedTestImage(t *testing.T) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 255})
	img.SetNRGBA(0, 1, color.NRGBA{B: 255, A: 255})
	img.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 255, A: 255})
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatalf("png.Encode() error = %v", err)
	}
	return base64.StdEncoding.EncodeToString(data.Bytes())
}

func TestEngineImageProtocol(t *testing.T) {
	t.Run("should_write_the_transmission_before_placeholder_cells", func(t *testing.T) {
		var out bytes.Buffer
		engine, err := New(Config{
			In:            strings.NewReader(""),
			Out:           &out,
			ImageProtocol: element.ImageProtocolKitty,
			ClearOnExit:   true,
		})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		if err := engine.start(); err != nil {
			t.Fatalf("start() error = %v", err)
		}
		picture := element.Image{Source: element.ImageBinary(encodedTestImage(t)), Width: 2, Height: 1}
		tree := element.Box{Children: []element.Element{picture}}
		if err := engine.draw(func(Frame) element.Element { return tree }); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		engine.stop()

		painted := out.String()
		transmit := strings.Index(painted, "\x1b_Ga=T")
		placeholder := strings.Index(painted, "\U0010EEEE")
		if transmit < 0 {
			t.Fatalf("output has no transmission: %q", painted)
		}
		if placeholder < 0 {
			t.Fatalf("output has no placeholder cells: %q", painted)
		}
		if transmit > placeholder {
			t.Fatal("placeholder cells reached the terminal before the transmission")
		}
		if !strings.Contains(painted, "a=d,d=I,i=") {
			t.Fatal("stop did not delete the resident picture")
		}
	})

	t.Run("should_keep_the_picture_on_exit_when_clear_on_exit_is_unset", func(t *testing.T) {
		var out bytes.Buffer
		engine, err := New(Config{
			In:            strings.NewReader(""),
			Out:           &out,
			ImageProtocol: element.ImageProtocolKitty,
		})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		if err := engine.start(); err != nil {
			t.Fatalf("start() error = %v", err)
		}
		picture := element.Image{Source: element.ImageBinary(encodedTestImage(t)), Width: 2, Height: 1}
		if err := engine.draw(func(Frame) element.Element { return picture }); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		engine.stop()

		painted := out.String()
		if !strings.Contains(painted, "\x1b_Ga=T") {
			t.Fatalf("output has no transmission: %q", painted)
		}
		if strings.Contains(painted, "a=d,d=I,i=") {
			t.Fatalf("stop deleted the picture without ClearOnExit: %q", painted)
		}
	})

	t.Run("should_draw_half_blocks_without_the_protocol", func(t *testing.T) {
		var out bytes.Buffer
		engine, err := New(Config{
			In:            strings.NewReader(""),
			Out:           &out,
			ImageProtocol: element.ImageProtocolHalfBlock,
		})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		if err := engine.start(); err != nil {
			t.Fatalf("start() error = %v", err)
		}
		picture := element.Image{Source: element.ImageBinary(encodedTestImage(t)), Width: 2, Height: 1}
		if err := engine.draw(func(Frame) element.Element { return picture }); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		engine.stop()

		painted := out.String()
		if strings.Contains(painted, "\x1b_G") {
			t.Fatalf("half-block output carries a graphics sequence: %q", painted)
		}
		if !strings.Contains(painted, "▀") && !strings.Contains(painted, "▄") {
			t.Fatalf("half-block output has no block glyph: %q", painted)
		}
	})
}

func TestImageSession(t *testing.T) {
	t.Run("should_queue_a_transmission_once_and_delete_unused_pictures", func(t *testing.T) {
		session := newImageSession(element.ImageCapability{
			Protocol:     element.ImageProtocolKitty,
			Placeholders: true,
		})

		if session.HasImage(7) {
			t.Fatal("HasImage(7) = true before transmission")
		}
		session.UseImage(7, "\x1b_Gtransmit\x1b\\")
		if !session.HasImage(7) {
			t.Fatal("HasImage(7) = false after transmission")
		}
		first := session.Frame()
		if len(first) != 1 || !strings.Contains(first[0], "transmit") {
			t.Fatalf("Frame() = %v, want the queued transmission", first)
		}

		session.UseImage(7, "")
		if extra := session.Frame(); len(extra) != 0 {
			t.Fatalf("Frame() = %v, want no work for a resident picture", extra)
		}

		unused := session.Frame()
		if len(unused) != 1 || !strings.Contains(unused[0], "a=d,d=I,i=7") {
			t.Fatalf("Frame() = %v, want a delete for the unused picture", unused)
		}
		if session.HasImage(7) {
			t.Fatal("HasImage(7) = true after the picture was deleted")
		}
	})

	t.Run("should_release_every_resident_picture", func(t *testing.T) {
		session := newImageSession(element.ImageCapability{
			Protocol:     element.ImageProtocolKitty,
			Placeholders: true,
		})
		session.UseImage(1, "one")
		session.UseImage(2, "two")
		_ = session.Frame()

		released := session.Release()
		if len(released) != 2 {
			t.Fatalf("Release() returned %d sequences, want 2", len(released))
		}
		for _, sequence := range released {
			if !strings.Contains(sequence, "a=d,d=I,i=") {
				t.Fatalf("Release() sequence %q is not a delete", sequence)
			}
		}
		if got := session.Release(); len(got) != 0 {
			t.Fatalf("second Release() = %v, want none", got)
		}
	})

	t.Run("should_delete_unused_pictures_in_ascending_id_order", func(t *testing.T) {
		session := newImageSession(element.ImageCapability{
			Protocol:     element.ImageProtocolKitty,
			Placeholders: true,
		})
		for _, id := range []uint32{9, 3, 7} {
			session.UseImage(id, "")
		}
		_ = session.Frame()

		deleted := session.Frame()

		want := []string{deletePicture(3), deletePicture(7), deletePicture(9)}
		if !slices.Equal(deleted, want) {
			t.Fatalf("Frame() = %q, want %q", deleted, want)
		}
	})

	t.Run("should_release_resident_pictures_in_ascending_id_order", func(t *testing.T) {
		session := newImageSession(element.ImageCapability{
			Protocol:     element.ImageProtocolKitty,
			Placeholders: true,
		})
		for _, id := range []uint32{8, 2, 5} {
			session.UseImage(id, "")
		}
		_ = session.Frame()

		released := session.Release()

		want := []string{deletePicture(2), deletePicture(5), deletePicture(8)}
		if !slices.Equal(released, want) {
			t.Fatalf("Release() = %q, want %q", released, want)
		}
	})

	t.Run("should_expose_no_sink_on_the_half_block_path", func(t *testing.T) {
		session := newImageSession(element.ImageCapability{Protocol: element.ImageProtocolHalfBlock})
		graphics := session.graphics()
		if graphics.Sink != nil {
			t.Fatal("graphics().Sink is not nil on the half-block path")
		}
		if graphics.Protocol != element.ImageProtocolHalfBlock {
			t.Fatalf("Protocol = %v, want half-block", graphics.Protocol)
		}
	})
}
