package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestStringWidth(t *testing.T) {
	t.Run("should_count_ascii_runes_as_one_cell_when_text_is_plain", func(t *testing.T) {
		got := element.StringWidth("Hello")

		if got != 5 {
			t.Fatalf("StringWidth(%q) = %d, want 5", "Hello", got)
		}
	})

	t.Run("should_count_wide_runes_as_two_cells_when_text_is_cjk", func(t *testing.T) {
		got := element.StringWidth("日本語")

		if got != 6 {
			t.Fatalf("StringWidth(%q) = %d, want 6", "日本語", got)
		}
	})

	t.Run("should_count_zero_cells_when_text_is_empty", func(t *testing.T) {
		got := element.StringWidth("")

		if got != 0 {
			t.Fatalf("StringWidth(%q) = %d, want 0", "", got)
		}
	})

	t.Run("should_count_zero_cells_when_rune_is_a_combining_mark", func(t *testing.T) {
		got := element.StringWidth("e\u0301")

		if got != 1 {
			t.Fatalf("StringWidth(%q) = %d, want 1", "e\u0301", got)
		}
	})
}

func TestRuneWidth(t *testing.T) {
	t.Run("should_report_two_cells_when_rune_is_wide", func(t *testing.T) {
		got := element.RuneWidth('日')

		if got != 2 {
			t.Fatalf("RuneWidth('日') = %d, want 2", got)
		}
	})

	t.Run("should_report_one_cell_when_rune_is_latin", func(t *testing.T) {
		got := element.RuneWidth('a')

		if got != 1 {
			t.Fatalf("RuneWidth('a') = %d, want 1", got)
		}
	})

	t.Run("should_report_zero_cells_when_rune_is_a_combining_mark", func(t *testing.T) {
		got := element.RuneWidth('\u0301')

		if got != 0 {
			t.Fatalf("RuneWidth(%q) = %d, want 0", '\u0301', got)
		}
	})

	t.Run("should_report_one_cell_when_rune_is_box_drawing", func(t *testing.T) {
		got := element.RuneWidth('─')

		if got != 1 {
			t.Fatalf("RuneWidth(%q) = %d, want 1", '─', got)
		}
	})

	t.Run("should_report_zero_cells_when_combining_mark_shares_wide_block", func(t *testing.T) {
		for _, r := range []rune{'\u302a', '\u3099'} {
			if got := element.RuneWidth(r); got != 0 {
				t.Fatalf("RuneWidth(%q) = %d, want 0", r, got)
			}
		}
	})

	t.Run("should_report_zero_cells_when_rune_is_a_format_control", func(t *testing.T) {
		got := element.RuneWidth('\u200b')

		if got != 0 {
			t.Fatalf("RuneWidth(%q) = %d, want 0", '\u200b', got)
		}
	})

	t.Run("should_report_two_cells_when_rune_is_emoji", func(t *testing.T) {
		for _, r := range []rune{'😀', '🚀', '⭐', '✅', '❌', '⬛'} {
			if got := element.RuneWidth(r); got != 2 {
				t.Fatalf("RuneWidth(%q) = %d, want 2", r, got)
			}
		}
	})

	t.Run("should_count_a_regional_indicator_pair_as_two_cells", func(t *testing.T) {
		if got := element.StringWidth("🇺🇸"); got != 2 {
			t.Fatalf("StringWidth(%q) = %d, want 2", "🇺🇸", got)
		}
	})
}
