package element_test

import (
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

	t.Run("should_keep_the_last_rune_under_the_cursor_when_the_value_is_clipped", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 1})
		input := element.Input{Value: "hello", Focused: true}

		input.Paint(painter)

		got := frame.cells[point{3, 0}]
		if got.rune != 'l' {
			t.Fatalf("cursor rune = %q, want %q", got.rune, 'l')
		}
		if got.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor attrs = %v, want reverse", got.style.Attrs)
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
