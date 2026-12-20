package engine

import (
	"testing"

	internalinput "github.com/bluespada/ranch/internal/input"
	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/style"
)

func TestParseTerminalColor(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want style.Color
		ok   bool
	}{
		{"hex", "#ff8000", style.Hex(0xff8000), true},
		{"rgb four digits", "rgb:ffff/0000/8000", style.RGB(255, 0, 128), true},
		{"rgb one digit", "rgb:f/0/8", style.RGB(0xff, 0, 0x88), true},
		{"hex wrong length", "#fff", style.Default, false},
		{"hex not number", "#zzzzzz", style.Default, false},
		{"no prefix", "123456", style.Default, false},
		{"rgb missing channel", "rgb:ff/00", style.Default, false},
		{"rgb empty channel", "rgb:/00/00", style.Default, false},
		{"rgb channel too long", "rgb:fffff/0000/0000", style.Default, false},
		{"rgb not hex", "rgb:zz/00/00", style.Default, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseTerminalColor(tc.in)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("parseTerminalColor(%q) = %v, %v, want %v, %v", tc.in, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestSelectionColorReportArms(t *testing.T) {
	t.Run("should_reject_unparseable_color_data", func(t *testing.T) {
		if _, ok := selectionColorReportFromReply(internalinput.Reply{Command: 17, Data: "nope"}); ok {
			t.Fatal("selectionColorReportFromReply() ok = true, want false")
		}
	})

	t.Run("should_ignore_an_unknown_report_kind", func(t *testing.T) {
		engine := &Engine{}

		if engine.applySelectionColor(selectionColorReport{kind: 9}) {
			t.Fatal("applySelectionColor() = true, want false for an unknown kind")
		}
	})

	t.Run("should_report_unchanged_when_the_color_matches", func(t *testing.T) {
		engine := &Engine{selectionStyle: renderer.SelectionStyle{Background: style.Red}}

		if engine.applySelectionColor(selectionColorReport{kind: selectionBackgroundColor, color: style.Red}) {
			t.Fatal("applySelectionColor() = true, want false when the color is unchanged")
		}
	})
}

func TestEngineInputEditArms(t *testing.T) {
	t.Run("should_track_a_nil_cursor_field_by_pointer", func(t *testing.T) {
		var field *element.Input
		if _, ok := builtinInput(field); ok {
			t.Fatal("builtinInput(nil *Input) ok = true, want false")
		}
	})

	t.Run("should_ignore_an_unhandled_key", func(t *testing.T) {
		result := editInput(element.Input{Value: "ab"}, element.InputCursor{X: 1}, input.Key{Code: 0x11002c})

		if result.handled || result.value != "ab" {
			t.Fatalf("editInput(F5) = %+v, want unhandled and unchanged", result)
		}
	})

	t.Run("should_refuse_non_digits_in_a_number_input", func(t *testing.T) {
		result := editInput(element.Input{Value: "12", NumberInput: true}, element.InputCursor{X: 2}, keyPress('x', "x"))

		if !result.handled || result.value != "12" {
			t.Fatalf("editInput(x in number input) = %+v, want handled and unchanged", result)
		}
	})

	t.Run("should_insert_digits_into_a_number_input", func(t *testing.T) {
		result := editInput(element.Input{Value: "1", NumberInput: true}, element.InputCursor{X: 1}, keyPress('2', "2"))

		if result.value != "12" {
			t.Fatalf("editInput(2) = %+v, want value 12", result)
		}
	})

	t.Run("should_refuse_backspace_at_the_start", func(t *testing.T) {
		result := editInput(element.Input{Value: "ab"}, element.InputCursor{}, input.Key{Code: input.KeyBackspace})

		if !result.handled || result.valueChanged || result.value != "ab" {
			t.Fatalf("editInput(backspace at 0) = %+v, want handled and unchanged", result)
		}
	})

	t.Run("should_refuse_delete_at_the_end", func(t *testing.T) {
		result := editInput(element.Input{Value: "ab"}, element.InputCursor{X: 2}, input.Key{Code: input.KeyDelete})

		if !result.handled || result.valueChanged || result.value != "ab" {
			t.Fatalf("editInput(delete at end) = %+v, want handled and unchanged", result)
		}
	})

	t.Run("should_ignore_enter_in_a_number_input", func(t *testing.T) {
		result := editInput(element.Input{Value: "1", NumberInput: true, Style: element.InputStyle{InputType: element.InputTypeMultiLine}}, element.InputCursor{X: 1}, input.Key{Code: input.KeyEnter})

		if !result.handled || result.valueChanged || result.value != "1" {
			t.Fatalf("editInput(enter in number input) = %+v, want handled and unchanged", result)
		}
	})

	t.Run("should_leave_ctrl_home_and_end_to_navigation", func(t *testing.T) {
		result := editInput(element.Input{Value: "abc"}, element.InputCursor{X: 1}, input.Key{Code: input.KeyEnd, Mods: input.ModCtrl})

		if !result.handled || result.cursor != (element.InputCursor{X: 3}) {
			t.Fatalf("editInput(ctrl end) = %+v, want the end of the value", result)
		}
	})

	t.Run("should_leave_alt_keys_to_the_application", func(t *testing.T) {
		result := editInput(element.Input{Value: "abc"}, element.InputCursor{X: 1}, input.Key{Code: input.KeyLeft, Mods: input.ModAlt})

		if result.handled || result.cursor.X != 1 {
			t.Fatalf("editInput(alt left) = %+v, want unhandled and the cursor kept", result)
		}
	})

	t.Run("should_clamp_a_cursor_past_the_end", func(t *testing.T) {
		got := clampInputCursor("ab", element.InputCursor{X: 9, Y: 0})

		if got != (element.InputCursor{X: 2, Y: 0}) {
			t.Fatalf("clampInputCursor() = %v, want {2 0}", got)
		}
	})

	t.Run("should_clamp_a_row_past_the_last_line", func(t *testing.T) {
		got := clampInputCursor("ab\ncd", element.InputCursor{X: 0, Y: 5})

		if got != (element.InputCursor{X: 2, Y: 1}) {
			t.Fatalf("clampInputCursor() = %v, want {2 1}", got)
		}
	})

	t.Run("should_return_empty_for_an_out_of_range_line", func(t *testing.T) {
		if got := inputLine("a\nb", 5); got != "" {
			t.Fatalf("inputLine(5) = %q, want empty", got)
		}
	})

	t.Run("should_report_no_digits_for_an_empty_text", func(t *testing.T) {
		if digitsOnly("") {
			t.Fatal("digitsOnly(empty) = true, want false")
		}
	})
}

func TestElementKeyAndRootMask(t *testing.T) {
	t.Run("should_report_no_element_for_an_empty_root", func(t *testing.T) {
		engine := &Engine{}

		if engine.elementKey(keyPress('a', "a")) {
			t.Fatal("elementKey() = true, want false without a root element")
		}
	})

	t.Run("should_report_false_for_a_key_the_root_does_not_handle", func(t *testing.T) {
		engine := &Engine{root: element.Node{Element: element.Text{Child: "x"}}}

		if engine.elementKey(keyPress('a', "a")) {
			t.Fatal("elementKey() = true, want false for an element without OnKey")
		}
	})
}
