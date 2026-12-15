package element

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func patternedImage(width, height int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	state := uint32(0x2545F491)
	next := func() uint8 {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		return uint8(state)
	}
	for y := range height {
		for x := range width {
			img.SetNRGBA(x, y, color.NRGBA{R: next(), G: next(), B: next(), A: 255})
		}
	}
	return img
}

func TestKittyTransmission(t *testing.T) {
	t.Run("should_chunk_a_large_picture_and_round_trip_its_png", func(t *testing.T) {
		img := patternedImage(120, 120)
		sequence, err := kittyTransmission(img, 0x123456, 120, 60)
		if err != nil {
			t.Fatalf("kittyTransmission() error = %v", err)
		}
		chunks := strings.Split(sequence, "\x1b_G")
		if len(chunks) < 3 {
			t.Fatalf("chunks = %d, want the picture split across several chunks", len(chunks)-1)
		}
		if !strings.Contains(chunks[1], "a=T,f=100,i=1193046,c=120,r=60,U=1,q=1,m=1") {
			t.Fatalf("first chunk controls = %q", chunks[1])
		}
		if !strings.Contains(chunks[len(chunks)-1], "m=0") {
			t.Fatalf("last chunk controls = %q, want m=0", chunks[len(chunks)-1])
		}

		var payload strings.Builder
		for _, chunk := range chunks[1:] {
			start := strings.IndexByte(chunk, ';')
			end := strings.Index(chunk, "\x1b\\")
			if start < 0 || end < start {
				t.Fatalf("malformed chunk %q", chunk)
			}
			payload.WriteString(chunk[start+1 : end])
		}
		raw, err := base64.StdEncoding.DecodeString(payload.String())
		if err != nil {
			t.Fatalf("payload decode error = %v", err)
		}
		if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
			t.Fatalf("payload is not a PNG: %v", err)
		}
	})

	t.Run("should_refuse_a_box_wider_than_the_diacritic_table", func(t *testing.T) {
		_, err := kittyTransmission(patternedImage(2, 2), 1, len(kittyDiacritics)+1, 1)
		if err == nil {
			t.Fatal("kittyTransmission() error = nil, want a refusal")
		}
	})

	t.Run("should_map_the_first_diacritic_to_index_zero", func(t *testing.T) {
		if got := kittyDiacritic(0); got != '\u0305' {
			t.Fatalf("kittyDiacritic(0) = %q, want U+0305", got)
		}
		if got := kittyDiacritic(len(kittyDiacritics)); got != '\u0305' {
			t.Fatalf("out-of-range diacritic = %q, want the first mark", got)
		}
	})
}

func TestKittyImageID(t *testing.T) {
	first := kittyImageID("url:one", 10, 20)
	if first == 0 || first > 0xffffff {
		t.Fatalf("id = %d, want a 24-bit non-zero value", first)
	}
	if second := kittyImageID("url:one", 10, 20); second != first {
		t.Fatalf("same picture and box gave ids %d and %d", first, second)
	}
	if other := kittyImageID("url:one", 20, 10); other == first {
		t.Fatalf("a different box reused id %d", first)
	}
	if other := kittyImageID("url:two", 10, 20); other == first {
		t.Fatalf("a different picture reused id %d", first)
	}
}
