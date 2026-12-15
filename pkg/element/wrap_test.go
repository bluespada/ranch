package element_test

import (
	"reflect"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestWrapText(t *testing.T) {
	t.Run("should_keep_single_line_when_text_fits", func(t *testing.T) {
		got := element.WrapText("hello world", 20)

		want := []string{"hello world"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("WrapText(%q, 20) = %q, want %q", "hello world", got, want)
		}
	})

	t.Run("should_split_at_space_when_line_exceeds_width", func(t *testing.T) {
		got := element.WrapText("hello world", 7)

		want := []string{"hello", "world"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("WrapText(%q, 7) = %q, want %q", "hello world", got, want)
		}
	})

	t.Run("should_split_inside_word_when_word_exceeds_width", func(t *testing.T) {
		got := element.WrapText("abcdefghij", 4)

		want := []string{"abcd", "efgh", "ij"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("WrapText(%q, 4) = %q, want %q", "abcdefghij", got, want)
		}
	})

	t.Run("should_preserve_blank_line_when_text_has_consecutive_newlines", func(t *testing.T) {
		got := element.WrapText("a\n\nb", 8)

		want := []string{"a", "", "b"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("WrapText(%q, 8) = %q, want %q", "a\n\nb", got, want)
		}
	})

	t.Run("should_count_wide_cells_when_wrapping_cjk", func(t *testing.T) {
		got := element.WrapText("日本語", 4)

		want := []string{"日本", "語"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("WrapText(%q, 4) = %q, want %q", "日本語", got, want)
		}
	})

	t.Run("should_return_no_lines_when_text_is_empty", func(t *testing.T) {
		got := element.WrapText("", 8)

		if len(got) != 0 {
			t.Fatalf("WrapText(%q, 8) = %q, want no lines", "", got)
		}
	})

	t.Run("should_keep_single_line_when_width_is_not_positive", func(t *testing.T) {
		got := element.WrapText("hello world", 0)

		want := []string{"hello world"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("WrapText(%q, 0) = %q, want %q", "hello world", got, want)
		}
	})

	t.Run("should_collapse_spaces_when_wrapping_ascii", func(t *testing.T) {
		got := element.WrapText("  hello   world  ", 7)

		want := []string{"hello", "world"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("WrapText(%q, 7) = %q, want %q", "  hello   world  ", got, want)
		}
	})

	t.Run("should_treat_tabs_as_spaces_when_wrapping", func(t *testing.T) {
		got := element.WrapText("a\tb", 8)

		want := []string{"a b"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("WrapText(%q, 8) = %q, want %q", "a\tb", got, want)
		}
	})
}
