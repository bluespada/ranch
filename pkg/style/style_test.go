package style_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/style"
)

func TestStyleSGR(t *testing.T) {
	t.Run("should_return_empty_sequence_when_style_is_zero_value", func(t *testing.T) {
		var s style.Style

		got := s.SGR()

		if got != "" {
			t.Fatalf("SGR() = %q, want %q", got, "")
		}
	})

	t.Run("should_encode_attribute_and_foreground_when_style_is_bold_red", func(t *testing.T) {
		s := style.Style{Fg: style.Red, Attrs: style.Bold}

		got := s.SGR()

		const want = "\x1b[0;1;31m"
		if got != want {
			t.Fatalf("SGR() = %q, want %q", got, want)
		}
	})

	t.Run("should_encode_palette_background_when_style_uses_256_colors", func(t *testing.T) {
		s := style.Style{Bg: style.Palette(236)}

		got := s.SGR()

		const want = "\x1b[0;48;5;236m"
		if got != want {
			t.Fatalf("SGR() = %q, want %q", got, want)
		}
	})

	t.Run("should_encode_truecolor_when_style_uses_hex_foreground", func(t *testing.T) {
		s := style.Style{Fg: style.Hex(0x1E90FF)}

		got := s.SGR()

		const want = "\x1b[0;38;2;30;144;255m"
		if got != want {
			t.Fatalf("SGR() = %q, want %q", got, want)
		}
	})

	t.Run("should_use_bright_range_when_ansi_index_reaches_eight", func(t *testing.T) {
		s := style.Style{Fg: style.BrightRed}

		got := s.SGR()

		const want = "\x1b[0;91m"
		if got != want {
			t.Fatalf("SGR() = %q, want %q", got, want)
		}
	})

	t.Run("should_order_parameter_codes_ascending_when_several_attributes_are_set", func(t *testing.T) {
		s := style.Style{Attrs: style.Underline | style.Bold, Fg: style.Green, Bg: style.Black}

		got := s.SGR()

		const want = "\x1b[0;1;4;32;40m"
		if got != want {
			t.Fatalf("SGR() = %q, want %q", got, want)
		}
	})

	t.Run("should_write_hidden_and_overline_codes_ascending", func(t *testing.T) {
		s := style.Style{Attrs: style.Overline | style.Hidden | style.Bold}

		got := s.SGR()

		const want = "\x1b[0;1;8;53m"
		if got != want {
			t.Fatalf("SGR() = %q, want %q", got, want)
		}
	})
}

func TestStyleSGRFrom(t *testing.T) {
	t.Run("should_encode_only_the_attributes_that_change", func(t *testing.T) {
		previous := style.Style{Fg: style.Red, Attrs: style.Bold}
		next := style.Style{Fg: style.Blue, Attrs: style.Bold | style.Italic}

		got := next.SGRFrom(previous)

		const want = "\x1b[3;34m"
		if got != want {
			t.Fatalf("SGRFrom() = %q, want %q", got, want)
		}
	})

	t.Run("should_encode_a_removed_intensity_before_the_new_one", func(t *testing.T) {
		previous := style.Style{Attrs: style.Bold}
		next := style.Style{Attrs: style.Dim}

		got := next.SGRFrom(previous)

		const want = "\x1b[22;2m"
		if got != want {
			t.Fatalf("SGRFrom() = %q, want %q", got, want)
		}
	})

	t.Run("should_turn_off_removed_attributes_and_restore_the_default_color", func(t *testing.T) {
		previous := style.Style{Fg: style.Red, Bg: style.Blue, Attrs: style.Underline | style.Strike}
		next := style.Style{Attrs: style.Underline}

		got := next.SGRFrom(previous)

		const want = "\x1b[29;39;49m"
		if got != want {
			t.Fatalf("SGRFrom() = %q, want %q", got, want)
		}
	})

	t.Run("should_return_empty_when_the_visual_style_is_unchanged", func(t *testing.T) {
		same := style.Style{Fg: style.Green, Attrs: style.Reverse}

		if got := same.SGRFrom(same); got != "" {
			t.Fatalf("SGRFrom() = %q, want empty", got)
		}
	})
}

func TestStyleIsDefault(t *testing.T) {
	t.Run("should_report_default_when_no_color_or_attribute_is_set", func(t *testing.T) {
		var s style.Style

		if !s.IsDefault() {
			t.Fatalf("IsDefault() = false, want true")
		}
	})

	t.Run("should_report_not_default_when_only_background_is_set", func(t *testing.T) {
		s := style.Style{Bg: style.Blue}

		if s.IsDefault() {
			t.Fatalf("IsDefault() = true, want false")
		}
	})
}

func TestRGB(t *testing.T) {
	t.Run("should_pack_channels_into_hex_when_given_rgb_triplet", func(t *testing.T) {
		got := style.RGB(0x1E, 0x90, 0xFF)
		want := style.Hex(0x1E90FF)

		if got != want {
			t.Fatalf("RGB(30,144,255) = %#x, want %#x", uint32(got), uint32(want))
		}
	})
}
