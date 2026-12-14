package ranch_test

import (
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/style"
)

func TestColorHex(t *testing.T) {
	t.Run("should_parse_color_when_hex_has_hash_prefix", func(t *testing.T) {
		got := ranch.ColorHex("#FF0000")

		want := style.Hex(0xFF0000)
		if got != want {
			t.Fatalf("ColorHex(%q) = %#x, want %#x", "#FF0000", uint32(got), uint32(want))
		}
	})

	t.Run("should_parse_color_when_hex_has_no_prefix", func(t *testing.T) {
		got := ranch.ColorHex("00ff00")

		want := style.Hex(0x00FF00)
		if got != want {
			t.Fatalf("ColorHex(%q) = %#x, want %#x", "00ff00", uint32(got), uint32(want))
		}
	})

	t.Run("should_expand_shorthand_when_hex_has_three_digits", func(t *testing.T) {
		got := ranch.ColorHex("#abc")

		want := style.Hex(0xAABBCC)
		if got != want {
			t.Fatalf("ColorHex(%q) = %#x, want %#x", "#abc", uint32(got), uint32(want))
		}
	})

	t.Run("should_report_default_when_hex_is_not_a_color", func(t *testing.T) {
		got := ranch.ColorHex("not a color")

		if got != style.Default {
			t.Fatalf("ColorHex(%q) = %#x, want default color", "not a color", uint32(got))
		}
	})
}
