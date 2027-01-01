package engine

import (
	"errors"
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
)

// Tier: standard. Failure corrupts the value shown to the user but persists
// nothing, spends nothing, and grants no access, so mutation is N/A — the
// red-to-green run plus both-sided coverage below is the detection evidence.

func TestPasteInput(t *testing.T) {
	t.Run("should_insert_pasted_text_at_the_caret_when_value_is_nonempty", func(t *testing.T) {
		result := pasteInput(element.Input{Value: "ac"}, element.InputCursor{X: 1}, "b", nil)

		if result.value != "abc" || result.cursor != (element.InputCursor{X: 2}) || !result.handled || !result.valueChanged || !result.cursorChanged {
			t.Fatalf("pasteInput() = %+v, want value abc cursor {2 0} handled changed", result)
		}
	})

	t.Run("should_insert_pasted_text_at_the_start_when_cursor_is_zero", func(t *testing.T) {
		result := pasteInput(element.Input{Value: "bc"}, element.InputCursor{}, "a", nil)

		if result.value != "abc" || result.cursor != (element.InputCursor{X: 1}) {
			t.Fatalf("pasteInput() = %+v, want value abc cursor {1 0}", result)
		}
	})

	t.Run("should_insert_pasted_text_at_the_end_when_cursor_is_at_end", func(t *testing.T) {
		result := pasteInput(element.Input{Value: "ab"}, element.InputCursor{X: 2}, "c", nil)

		if result.value != "abc" || result.cursor != (element.InputCursor{X: 3}) {
			t.Fatalf("pasteInput() = %+v, want value abc cursor {3 0}", result)
		}
	})

	t.Run("should_normalize_crlf_and_cr_to_newlines_when_multiline", func(t *testing.T) {
		field := element.Input{Value: "x", Style: element.InputStyle{InputType: element.InputTypeMultiLine}}
		result := pasteInput(field, element.InputCursor{X: 1}, "a\r\nb\rc", nil)

		if result.value != "xa\nb\nc" || result.cursor != (element.InputCursor{X: 1, Y: 2}) {
			t.Fatalf("pasteInput() = %+v, want value xa\\nb\\nc cursor {1 2}", result)
		}
	})

	t.Run("should_strip_control_and_escape_bytes_when_pasting", func(t *testing.T) {
		result := pasteInput(element.Input{Value: ""}, element.InputCursor{}, "a\x1b[31mb\x07c\x00d", nil)

		if result.value != "abcd" || result.cursor != (element.InputCursor{X: 4}) {
			t.Fatalf("pasteInput() = %+v, want value abcd cursor {4 0}", result)
		}
	})

	t.Run("should_drop_newlines_and_tabs_when_single_line", func(t *testing.T) {
		result := pasteInput(element.Input{Value: ""}, element.InputCursor{}, "a\nb\tc\r\nd", nil)

		if result.value != "abcd" {
			t.Fatalf("pasteInput() = %+v, want value abcd", result)
		}
	})

	t.Run("should_keep_newlines_and_tabs_when_multiline", func(t *testing.T) {
		field := element.Input{Value: "", Style: element.InputStyle{InputType: element.InputTypeMultiLine}}
		result := pasteInput(field, element.InputCursor{}, "a\nb\tc", nil)

		if result.value != "a\nb\tc" || result.cursor != (element.InputCursor{X: 3, Y: 1}) {
			t.Fatalf("pasteInput() = %+v, want value a\\nb\\tc cursor {3 1}", result)
		}
	})

	t.Run("should_keep_only_digits_when_number_input", func(t *testing.T) {
		result := pasteInput(element.Input{Value: "", NumberInput: true}, element.InputCursor{}, "a1b2c3", nil)

		if result.value != "123" || result.cursor != (element.InputCursor{X: 3}) {
			t.Fatalf("pasteInput() = %+v, want value 123 cursor {3 0}", result)
		}
	})

	t.Run("should_leave_value_unchanged_when_number_paste_has_no_digits", func(t *testing.T) {
		result := pasteInput(element.Input{Value: "9", NumberInput: true}, element.InputCursor{X: 1}, "abc", nil)

		if result.value != "9" || result.valueChanged || result.cursorChanged || result.cursor != (element.InputCursor{X: 1}) {
			t.Fatalf("pasteInput() = %+v, want unchanged value 9 cursor {1 0}", result)
		}
	})

	t.Run("should_leave_value_unchanged_when_paste_is_empty_after_sanitizing", func(t *testing.T) {
		result := pasteInput(element.Input{Value: "ab"}, element.InputCursor{X: 1}, "\x1b[31m", nil)

		if result.value != "ab" || result.valueChanged || result.cursorChanged || result.cursor != (element.InputCursor{X: 1}) {
			t.Fatalf("pasteInput() = %+v, want unchanged value ab cursor {1 0}", result)
		}
	})

	t.Run("should_use_handler_text_when_handler_succeeds", func(t *testing.T) {
		field := element.Input{Value: "ac", PasteHandler: func(paste element.PasteContext) (string, error) {
			return strings.ToUpper(paste.Text), nil
		}}
		result := pasteInput(field, element.InputCursor{X: 1}, "b", nil)

		if result.value != "aBc" || result.cursor != (element.InputCursor{X: 2}) {
			t.Fatalf("pasteInput() = %+v, want value aBc cursor {2 0}", result)
		}
	})

	t.Run("should_pass_sanitized_text_and_caret_to_handler", func(t *testing.T) {
		var seen element.PasteContext
		field := element.Input{Value: "ac", PasteHandler: func(paste element.PasteContext) (string, error) {
			seen = paste
			return paste.Text, nil
		}}
		_ = pasteInput(field, element.InputCursor{X: 1}, "b\r\nc", nil)

		if seen.Text != "bc" || seen.Value != "ac" || seen.Cursor != (element.InputCursor{X: 1}) {
			t.Fatalf("handler paste = %+v, want text bc value ac cursor {1 0}", seen)
		}
	})

	t.Run("should_fall_back_to_default_when_handler_returns_sentinel", func(t *testing.T) {
		field := element.Input{Value: "ac", PasteHandler: func(paste element.PasteContext) (string, error) {
			return "ZZZ", element.ErrPasteUnhandled
		}}
		result := pasteInput(field, element.InputCursor{X: 1}, "b", nil)

		if result.value != "abc" {
			t.Fatalf("pasteInput() = %+v, want value abc", result)
		}
	})

	t.Run("should_fall_back_to_default_when_handler_returns_other_error", func(t *testing.T) {
		field := element.Input{Value: "ac", PasteHandler: func(paste element.PasteContext) (string, error) {
			return "ZZZ", errors.New("reject")
		}}
		result := pasteInput(field, element.InputCursor{X: 1}, "b", nil)

		if result.value != "abc" {
			t.Fatalf("pasteInput() = %+v, want value abc", result)
		}
	})

	t.Run("should_reject_paste_when_handler_returns_empty_text", func(t *testing.T) {
		field := element.Input{Value: "ac", PasteHandler: func(paste element.PasteContext) (string, error) {
			return "", nil
		}}
		result := pasteInput(field, element.InputCursor{X: 1}, "b", nil)

		if result.value != "ac" || result.valueChanged || result.cursorChanged || result.cursor != (element.InputCursor{X: 1}) {
			t.Fatalf("pasteInput() = %+v, want unchanged value ac cursor {1 0}", result)
		}
	})

	t.Run("should_filter_handler_output_when_number_input", func(t *testing.T) {
		field := element.Input{Value: "", NumberInput: true, PasteHandler: func(paste element.PasteContext) (string, error) {
			return "a1b2", nil
		}}
		result := pasteInput(field, element.InputCursor{}, "9", nil)

		if result.value != "12" {
			t.Fatalf("pasteInput() = %+v, want value 12", result)
		}
	})

	t.Run("should_filter_handler_output_when_single_line", func(t *testing.T) {
		field := element.Input{Value: "", PasteHandler: func(paste element.PasteContext) (string, error) {
			return "a\nb\tc", nil
		}}
		result := pasteInput(field, element.InputCursor{}, "x", nil)

		if result.value != "abc" {
			t.Fatalf("pasteInput() = %+v, want value abc", result)
		}
	})

	t.Run("should_clamp_cursor_out_of_range_when_pasting", func(t *testing.T) {
		result := pasteInput(element.Input{Value: "ab"}, element.InputCursor{X: 99, Y: 7}, "c", nil)

		if result.value != "abc" || result.cursor != (element.InputCursor{X: 3}) {
			t.Fatalf("pasteInput() = %+v, want value abc cursor {3 0}", result)
		}
	})
}

func TestDispatchPaste(t *testing.T) {
	t.Run("should_apply_paste_once_with_one_onchange_when_input_focused", func(t *testing.T) {
		var out strings.Builder
		cursor := element.InputCursor{X: 1}
		var changes []string
		engine := inputEngine(&out, Config{})
		drawPasteField(t, engine, element.Input{
			Value: "ac", Focused: true, Cursor: &cursor,
			OnChange: func(v string) { changes = append(changes, v) },
		})
		engine.dispatch(input.Paste{Text: "b"}, Hooks{})

		if len(changes) != 1 || changes[0] != "abc" {
			t.Fatalf("OnChange calls = %q, want [abc]", changes)
		}
		if cursor != (element.InputCursor{X: 2}) {
			t.Fatalf("cursor = %v, want {2 0}", cursor)
		}
	})

	t.Run("should_reach_app_hook_when_no_input_focused", func(t *testing.T) {
		var out strings.Builder
		var got input.Paste
		engine := inputEngine(&out, Config{})
		drawPasteField(t, engine, element.Text{Child: "hi"})

		engine.dispatch(input.Paste{Text: "hello"}, Hooks{Paste: func(paste input.Paste) bool {
			got = paste
			return true
		}})

		if got.Text != "hello" {
			t.Fatalf("hook paste = %+v, want text hello", got)
		}
	})
}

func drawPasteField(t *testing.T, engine *Engine, field element.Element) {
	t.Helper()
	if err := engine.draw(func(Frame) element.Element { return field }); err != nil {
		t.Fatalf("draw() error = %v", err)
	}
}
func TestPasteFiles(t *testing.T) {
	t.Run("should_insert_file_paths_when_no_handler_is_set", func(t *testing.T) {
		files := []input.PasteFile{{Path: "/tmp/a.png", MIME: "image/png"}}

		result := pasteInput(element.Input{Value: ""}, element.InputCursor{}, "file:///tmp/a.png\n", files)

		if result.value != "/tmp/a.png" {
			t.Fatalf("pasteInput() value = %q, want the path", result.value)
		}
	})

	t.Run("should_pass_files_to_the_handler", func(t *testing.T) {
		var seen []input.PasteFile
		field := element.Input{Value: "", PasteHandler: func(paste element.PasteContext) (string, error) {
			seen = paste.Files
			return "", nil
		}}
		files := []input.PasteFile{{Path: "/tmp/a.png", MIME: "image/png"}}

		_ = pasteInput(field, element.InputCursor{}, "file:///tmp/a.png\n", files)

		if len(seen) != 1 || seen[0].Path != "/tmp/a.png" {
			t.Fatalf("handler files = %+v, want the png", seen)
		}
	})

	t.Run("should_insert_text_when_no_files_are_set", func(t *testing.T) {
		result := pasteInput(element.Input{Value: ""}, element.InputCursor{}, "hello", nil)

		if result.value != "hello" {
			t.Fatalf("pasteInput() value = %q, want hello", result.value)
		}
	})
}
