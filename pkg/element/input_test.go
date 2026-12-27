package element_test

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestInputMeasure(t *testing.T) {
	t.Run("should_reserve_one_cell_past_the_value_for_the_cursor", func(t *testing.T) {
		input := element.Input{Value: "hello"}

		got := input.Measure(element.Constraints{MaxWidth: 20})

		want := element.Size{Width: 6, Height: 1}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_size_to_the_placeholder_when_the_value_is_empty", func(t *testing.T) {
		input := element.Input{Placeholder: "name"}

		got := input.Measure(element.Constraints{MaxWidth: 20})

		want := element.Size{Width: 5, Height: 1}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_clip_to_the_width_the_parent_gives", func(t *testing.T) {
		input := element.Input{Value: "hello", Placeholder: "long placeholder"}

		got := input.Measure(element.Constraints{MaxWidth: 4})

		want := element.Size{Width: 4, Height: 1}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_one_cell_when_value_and_placeholder_are_empty", func(t *testing.T) {
		input := element.Input{}

		got := input.Measure(element.Constraints{MaxWidth: 20})

		want := element.Size{Width: 1, Height: 1}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})
}

func TestInputPaint(t *testing.T) {
	t.Run("should_draw_the_value_and_fill_the_rest_of_the_row", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 1})
		input := element.Input{Value: "hi"}

		input.Paint(painter)

		if got := frame.row(0); got != "hi  " {
			t.Fatalf("row 0 = %q, want %q", got, "hi  ")
		}
		if got := frame.count(); got != 4 {
			t.Fatalf("painted cells = %d, want 4", got)
		}
	})

	t.Run("should_draw_the_placeholder_when_the_value_is_empty", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 1})
		input := element.Input{Placeholder: "name"}

		input.Paint(painter)

		if got := frame.row(0); got != "name" {
			t.Fatalf("row 0 = %q, want %q", got, "name")
		}
	})

	t.Run("should_mask_every_rune_when_obscure_text_is_set", func(t *testing.T) {
		frame := newFrameRecorder(3, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 3, Height: 1})
		input := element.Input{Value: "abc", ObscureText: true}

		input.Paint(painter)

		if got := frame.row(0); got != "***" {
			t.Fatalf("row 0 = %q, want %q", got, "***")
		}
	})

	t.Run("should_use_the_obscure_label_when_one_is_set", func(t *testing.T) {
		frame := newFrameRecorder(3, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 3, Height: 1})
		input := element.Input{Value: "abc", ObscureText: true, ObscureLabel: "#"}

		input.Paint(painter)

		if got := frame.row(0); got != "###" {
			t.Fatalf("row 0 = %q, want %q", got, "###")
		}
	})

	t.Run("should_draw_a_reversed_cursor_after_the_value_when_focused", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 1})
		input := element.Input{Value: "hi", Focused: true}

		input.Paint(painter)

		got := frame.cells[point{2, 0}]
		if got.rune != ' ' {
			t.Fatalf("cursor rune = %q, want a space", got.rune)
		}
		if got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor attrs = %v, want reverse", got.style.Attrs)
		}
	})

	t.Run("should_keep_the_last_rune_under_the_cursor_when_the_value_fits", func(t *testing.T) {
		frame := newFrameRecorder(7, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 7, Height: 1})
		input := element.Input{Value: "hello", Focused: true}

		input.Paint(painter)

		got := frame.cells[point{5, 0}]
		if got.rune != ' ' {
			t.Fatalf("cursor rune = %q, want a space", got.rune)
		}
		if got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor attrs = %v, want reverse", got.style.Attrs)
		}
		if row := frame.row(0); row != "hello  " {
			t.Fatalf("row 0 = %q, want %q", row, "hello  ")
		}
	})

	t.Run("should_show_a_trailing_ellipsis_when_the_cursor_is_at_the_left", func(t *testing.T) {
		frame := newFrameRecorder(8, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 8, Height: 1})
		cursor := element.InputCursor{X: 0, Y: 0}
		input := element.Input{Value: "abcdefghij", Focused: true, Cursor: &cursor}

		input.Paint(painter)

		if got := frame.row(0); got != "abcde..." {
			t.Fatalf("row 0 = %q, want %q", got, "abcde...")
		}
		got := frame.cells[point{0, 0}]
		if got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor at cell 0 attrs = %v, want reverse", got.style.Attrs)
		}
	})

	t.Run("should_show_a_leading_ellipsis_when_the_cursor_is_at_the_right", func(t *testing.T) {
		frame := newFrameRecorder(8, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 8, Height: 1})
		cursor := element.InputCursor{X: 10, Y: 0}
		input := element.Input{Value: "abcdefghij", Focused: true, Cursor: &cursor}

		input.Paint(painter)

		if got := frame.row(0); got != "...ghij " {
			t.Fatalf("row 0 = %q, want %q", got, "...ghij ")
		}
		got := frame.cells[point{7, 0}]
		if got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor at cell 7 attrs = %v, want reverse", got.style.Attrs)
		}
	})

	t.Run("should_show_ellipses_on_both_sides_when_the_cursor_is_in_the_middle", func(t *testing.T) {
		frame := newFrameRecorder(9, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 9, Height: 1})
		cursor := element.InputCursor{X: 10, Y: 0}
		input := element.Input{Value: "abcdefghijklmnopqrst", Focused: true, Cursor: &cursor}

		input.Paint(painter)

		got := frame.row(0)
		if !strings.HasPrefix(got, "...") || !strings.HasSuffix(got, "...") {
			t.Fatalf("row 0 = %q, want ellipses on both sides", got)
		}
	})

	t.Run("should_draw_the_cursor_on_the_cursor_rune_in_the_middle_of_a_clipped_line", func(t *testing.T) {
		frame := newFrameRecorder(9, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 9, Height: 1})
		cursor := element.InputCursor{X: 10, Y: 0}
		input := element.Input{Value: "abcdefghijklmnopqrst", Focused: true, Cursor: &cursor}

		input.Paint(painter)

		if got := frame.row(0); got != "...jkl..." {
			t.Fatalf("row 0 = %q, want %q", got, "...jkl...")
		}
		got := frame.cells[point{4, 0}]
		if got.rune != 'k' {
			t.Fatalf("cursor rune = %q, want %q", got.rune, 'k')
		}
		if got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor attrs = %v, want reverse", got.style.Attrs)
		}
	})

	t.Run("should_scroll_horizontally_with_the_cursor_when_unfocused", func(t *testing.T) {
		frame := newFrameRecorder(8, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 8, Height: 1})
		cursor := element.InputCursor{X: 10, Y: 0}
		input := element.Input{Value: "abcdefghij", Focused: false, Cursor: &cursor}

		input.Paint(painter)

		if got := frame.row(0); got != "...fghij" {
			t.Fatalf("row 0 = %q, want %q", got, "...fghij")
		}
	})

	t.Run("should_draw_the_cursor_on_the_first_placeholder_rune_when_empty_and_focused", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 1})
		input := element.Input{Placeholder: "name", Focused: true}

		input.Paint(painter)

		got := frame.cells[point{0, 0}]
		if got.rune != 'n' {
			t.Fatalf("cursor rune = %q, want %q", got.rune, 'n')
		}
		if got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor attrs = %v, want reverse", got.style.Attrs)
		}
	})

	t.Run("should_fill_the_row_with_the_background_when_one_is_set", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 1})
		input := element.Input{Value: "hi", Style: element.InputStyle{Background: style.Blue}}

		input.Paint(painter)

		got := frame.cells[point{3, 0}]
		if got.style.Bg != style.Blue {
			t.Fatalf("cell(3,0) background = %v, want %v", got.style.Bg, style.Blue)
		}
	})

	t.Run("should_use_the_cursor_color_when_one_is_set", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 1})
		input := element.Input{
			Value:   "hi",
			Focused: true,
			Style:   element.InputStyle{Cursor: style.Red},
		}

		input.Paint(painter)

		got := frame.cells[point{2, 0}]
		if got.style.Bg != style.Red {
			t.Fatalf("cursor background = %v, want %v", got.style.Bg, style.Red)
		}
	})
}

func TestInputMeasureMultiLine(t *testing.T) {
	t.Run("should_report_the_visible_line_count_as_height", func(t *testing.T) {
		input := element.Input{
			Value: "one\ntwo\nthree",
			Style: element.InputStyle{InputType: element.InputTypeMultiLine},
		}

		got := input.Measure(element.Constraints{MaxWidth: 20})

		want := element.Size{Width: 6, Height: 3}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_bound_height_by_max_line", func(t *testing.T) {
		input := element.Input{
			Value: "one\ntwo\nthree",
			Style: element.InputStyle{InputType: element.InputTypeMultiLine, MaxLine: 2},
		}

		got := input.Measure(element.Constraints{MaxWidth: 20})

		want := element.Size{Width: 6, Height: 2}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_clip_height_to_the_parent_max_height", func(t *testing.T) {
		input := element.Input{
			Value: "one\ntwo\nthree",
			Style: element.InputStyle{InputType: element.InputTypeMultiLine},
		}

		got := input.Measure(element.Constraints{MaxWidth: 20, MaxHeight: 2})

		want := element.Size{Width: 6, Height: 2}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})
}

func TestInputPaintMultiLine(t *testing.T) {
	t.Run("should_draw_each_line", func(t *testing.T) {
		frame := newFrameRecorder(6, 3)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 6, Height: 3})
		input := element.Input{
			Value: "one\ntwo\nthree",
			Style: element.InputStyle{InputType: element.InputTypeMultiLine},
		}

		input.Paint(painter)

		if got := frame.row(0); got != "one   " {
			t.Fatalf("row 0 = %q, want %q", got, "one   ")
		}
		if got := frame.row(1); got != "two   " {
			t.Fatalf("row 1 = %q, want %q", got, "two   ")
		}
		if got := frame.row(2); got != "three " {
			t.Fatalf("row 2 = %q, want %q", got, "three ")
		}
	})

	t.Run("should_scroll_to_keep_the_cursor_line_visible", func(t *testing.T) {
		frame := newFrameRecorder(6, 2)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 6, Height: 2})
		cursor := element.InputCursor{X: 0, Y: 2}
		input := element.Input{
			Value:   "one\ntwo\nthree",
			Focused: true,
			Cursor:  &cursor,
			Style:   element.InputStyle{InputType: element.InputTypeMultiLine},
		}

		input.Paint(painter)

		if got := frame.row(0); got != "two   " {
			t.Fatalf("row 0 = %q, want %q", got, "two   ")
		}
		if got := frame.row(1); got != "three " {
			t.Fatalf("row 1 = %q, want %q", got, "three ")
		}
		got := frame.cells[point{0, 1}]
		if got.rune != 't' || got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor cell = %q attrs %v, want reversed t", got.rune, got.style.Attrs)
		}
	})

	t.Run("should_draw_the_cursor_on_an_empty_line", func(t *testing.T) {
		frame := newFrameRecorder(4, 3)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 3})
		cursor := element.InputCursor{X: 0, Y: 1}
		input := element.Input{
			Value:   "a\n\nb",
			Focused: true,
			Cursor:  &cursor,
			Style:   element.InputStyle{InputType: element.InputTypeMultiLine},
		}

		input.Paint(painter)

		got := frame.cells[point{0, 1}]
		if got.rune != ' ' || got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor cell = %q attrs %v, want a reversed space", got.rune, got.style.Attrs)
		}
	})

	t.Run("should_preserve_newlines_in_obscured_text", func(t *testing.T) {
		frame := newFrameRecorder(5, 2)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 5, Height: 2})
		input := element.Input{
			Value:        "ab\ncd",
			ObscureText:  true,
			ObscureLabel: "#",
			Style:        element.InputStyle{InputType: element.InputTypeMultiLine},
		}

		input.Paint(painter)

		if got := frame.row(0); got != "##   " {
			t.Fatalf("row 0 = %q, want %q", got, "##   ")
		}
		if got := frame.row(1); got != "##   " {
			t.Fatalf("row 1 = %q, want %q", got, "##   ")
		}
	})
}

func TestInputDefaultCursorSource(t *testing.T) {
	t.Run("should_use_the_environment_cursor_for_a_focused_input", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		env := element.WithInputCursor(
			element.Env{Terminal: element.Size{Width: 4, Height: 1}},
			func(path []int, value string) (element.InputCursor, bool) {
				if len(path) == 0 && value == "abc" {
					return element.InputCursor{X: 0, Y: 0}, true
				}
				return element.InputCursor{}, false
			},
		)
		painter := element.NewPainterIn(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 1}, env)
		input := element.Input{Value: "abc", Focused: true}

		input.Paint(painter)

		got := frame.cells[point{0, 0}]
		if got.rune != 'a' || got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor cell = %q attrs %v, want reversed a", got.rune, got.style.Attrs)
		}
	})

	t.Run("should_pass_the_painted_path_to_the_cursor_source", func(t *testing.T) {
		frame := newFrameRecorder(6, 1)
		var paths [][]int
		env := element.WithInputCursor(
			element.Env{Terminal: element.Size{Width: 6, Height: 1}},
			func(path []int, value string) (element.InputCursor, bool) {
				paths = append(paths, append([]int(nil), path...))
				return element.InputCursor{X: 1, Y: 0}, true
			},
		)
		painter := element.NewPainterIn(frame, element.Rect{X: 0, Y: 0, Width: 6, Height: 1}, env)
		box := element.Box{Children: []element.Element{element.Input{Value: "abc", Focused: true}}}

		box.Paint(painter)

		if len(paths) != 1 || len(paths[0]) != 1 || paths[0][0] != 0 {
			t.Fatalf("cursor source paths = %v, want [[0]]", paths)
		}
		got := frame.cells[point{1, 0}]
		if got.rune != 'b' || got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor cell = %q attrs %v, want reversed b", got.rune, got.style.Attrs)
		}
	})
}

func TestInputPaintMultiLineCursorClamp(t *testing.T) {
	t.Run("should_keep_a_multiline_cursor_on_a_line_longer_than_the_next", func(t *testing.T) {
		frame := newFrameRecorder(18, 2)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 18, Height: 2})
		cursor := element.InputCursor{X: 16, Y: 0}
		input := element.Input{
			Value:   "abcdefghijklmnop\nxy",
			Focused: true,
			Cursor:  &cursor,
			Style:   element.InputStyle{InputType: element.InputTypeMultiLine},
		}

		input.Paint(painter)

		got, ok := frame.cells[point{16, 0}]
		if !ok || got.rune != ' ' || got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor cell at {16,0} = %+v (ok=%v), want reversed space", got, ok)
		}
		if at := frame.cells[point{2, 0}]; at.style.Attrs&style.Reverse != 0 {
			t.Fatalf("cursor cell at {2,0} = %+v, want it on its own line", at)
		}
	})

	t.Run("should_follow_the_environment_cursor_on_a_line_longer_than_the_next", func(t *testing.T) {
		frame := newFrameRecorder(18, 2)
		env := element.WithInputCursor(
			element.Env{Terminal: element.Size{Width: 18, Height: 2}},
			func(path []int, value string) (element.InputCursor, bool) {
				return element.InputCursor{X: 16, Y: 0}, true
			},
		)
		painter := element.NewPainterIn(frame, element.Rect{X: 0, Y: 0, Width: 18, Height: 2}, env)
		input := element.Input{
			Value:   "abcdefghijklmnop\nxy",
			Focused: true,
			Style:   element.InputStyle{InputType: element.InputTypeMultiLine},
		}

		input.Paint(painter)

		got, ok := frame.cells[point{16, 0}]
		if !ok || got.rune != ' ' || got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor cell at {16,0} = %+v (ok=%v), want reversed space", got, ok)
		}
	})

	t.Run("should_not_clamp_a_middle_line_cursor_to_the_next_line", func(t *testing.T) {
		frame := newFrameRecorder(10, 3)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 10, Height: 3})
		cursor := element.InputCursor{X: 5, Y: 1}
		input := element.Input{
			Value:   "abc\ndefgh\n",
			Focused: true,
			Cursor:  &cursor,
			Style:   element.InputStyle{InputType: element.InputTypeMultiLine},
		}

		input.Paint(painter)

		got, ok := frame.cells[point{5, 1}]
		if !ok || got.rune != ' ' || got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor cell at {5,1} = %+v (ok=%v), want reversed space", got, ok)
		}
	})
}

type nativeCursorRecorder struct {
	*frameRecorder
	cursor element.Rect
	set    bool
}

func (f *nativeCursorRecorder) SetNativeCursor(rect element.Rect) {
	f.cursor = rect
	f.set = true
}

func TestInputCursorNative(t *testing.T) {
	t.Run("should_report_the_caret_without_painting_a_reversed_cell", func(t *testing.T) {
		frame := &nativeCursorRecorder{frameRecorder: newFrameRecorder(8, 3)}
		painter := element.NewPainter(frame, element.Rect{X: 2, Y: 1, Width: 4, Height: 1})
		input := element.Input{
			Value:   "hi",
			Focused: true,
			Style:   element.InputStyle{CursorNative: true},
		}

		input.Paint(painter)

		want := element.Rect{X: 4, Y: 1, Width: 1, Height: 1}
		if !frame.set || frame.cursor != want {
			t.Fatalf("native cursor = %v (set=%v), want %v", frame.cursor, frame.set, want)
		}
		got := frame.cells[point{4, 1}]
		if got.style.Attrs&style.Reverse != 0 {
			t.Fatalf("caret cell attrs = %v, want no reverse", got.style.Attrs)
		}
		if got.rune != ' ' {
			t.Fatalf("caret cell rune = %q, want %q", got.rune, ' ')
		}
	})

	t.Run("should_report_the_placeholder_caret", func(t *testing.T) {
		frame := &nativeCursorRecorder{frameRecorder: newFrameRecorder(8, 2)}
		painter := element.NewPainter(frame, element.Rect{X: 2, Y: 1, Width: 4, Height: 1})
		input := element.Input{
			Placeholder: "name",
			Focused:     true,
			Style:       element.InputStyle{CursorNative: true},
		}

		input.Paint(painter)

		want := element.Rect{X: 2, Y: 1, Width: 1, Height: 1}
		if !frame.set || frame.cursor != want {
			t.Fatalf("native cursor = %v (set=%v), want %v", frame.cursor, frame.set, want)
		}
		got := frame.cells[point{2, 1}]
		if got.style.Attrs&style.Reverse != 0 {
			t.Fatalf("placeholder caret attrs = %v, want no reverse", got.style.Attrs)
		}
	})

	t.Run("should_paint_the_cursor_when_the_frame_cannot_hold_a_native_cursor", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 1})
		input := element.Input{
			Value:   "hi",
			Focused: true,
			Style:   element.InputStyle{CursorNative: true},
		}

		input.Paint(painter)

		got := frame.cells[point{2, 0}]
		if got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor attrs = %v, want reverse fallback", got.style.Attrs)
		}
	})
}

func TestInputClick(t *testing.T) {
	t.Run("should_run_the_handler_when_the_input_is_clicked", func(t *testing.T) {
		var clicks int
		node := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 4, Height: 1},
			Ink:     element.Rect{X: 0, Y: 0, Width: 4, Height: 1},
			Element: element.Input{OnClick: func() { clicks++ }},
		}

		ran := node.ClickAt(element.Point{X: 2, Y: 0})

		if !ran {
			t.Fatalf("ClickAt({2,0}) = false, want the input handler to run")
		}
		if clicks != 1 {
			t.Fatalf("clicks = %d, want 1", clicks)
		}
	})
}

func TestInputHighlight(t *testing.T) {
	highlight := func(line string) []element.Span {
		return []element.Span{
			{Text: "$teach-me", Style: element.TextStyle{Color: style.Red, Bold: true}},
			{Text: line[len("$teach-me"):]},
		}
	}
	t.Run("should_paint_highlighted_runs_with_merged_style", func(t *testing.T) {
		frame := newFrameRecorder(12, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 12, Height: 1})
		input := element.Input{
			Value: "$teach-me ok",
			Style: element.InputStyle{Color: style.White, Highlight: highlight},
		}

		input.Paint(painter)

		if got := frame.row(0); got != "$teach-me ok" {
			t.Fatalf("row 0 = %q, want %q", got, "$teach-me ok")
		}
		if cell := frame.cells[point{0, 0}]; cell.style.Fg != style.Red || cell.style.Attrs&style.Bold == 0 {
			t.Fatalf("token cell style = %+v, want red bold", cell.style)
		}
		if cell := frame.cells[point{10, 0}]; cell.style.Fg != style.White || cell.style.Attrs&style.Bold != 0 {
			t.Fatalf("plain cell style = %+v, want white without bold", cell.style)
		}
	})
	t.Run("should_keep_the_highlight_on_the_painted_cursor_cell", func(t *testing.T) {
		frame := newFrameRecorder(10, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 10, Height: 1})
		cursor := element.InputCursor{}
		input := element.Input{
			Value:   "$teach-me",
			Cursor:  &cursor,
			Focused: true,
			Style:   element.InputStyle{Color: style.White, Highlight: highlight},
		}

		input.Paint(painter)

		cell := frame.cells[point{0, 0}]
		if cell.style.Fg != style.Red || cell.style.Attrs&style.Bold == 0 || cell.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor cell style = %+v, want red bold reversed", cell.style)
		}
	})
}
