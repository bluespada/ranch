package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestTextMeasure(t *testing.T) {
	t.Run("should_report_single_line_when_text_fits", func(t *testing.T) {
		text := element.Text{Child: "hello"}

		got := text.Measure(element.Constraints{MaxWidth: 20, MaxHeight: 5})

		want := element.Size{Width: 5, Height: 1}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_wrapped_size_when_text_exceeds_width", func(t *testing.T) {
		text := element.Text{Child: "hello world"}

		got := text.Measure(element.Constraints{MaxWidth: 7, MaxHeight: 5})

		want := element.Size{Width: 5, Height: 2}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_zero_size_when_text_is_empty", func(t *testing.T) {
		text := element.Text{}

		got := text.Measure(element.Constraints{MaxWidth: 20, MaxHeight: 5})

		want := element.Size{Width: 0, Height: 0}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})
}

func TestTextPaint(t *testing.T) {
	t.Run("should_draw_wrapped_lines_when_text_exceeds_rect_width", func(t *testing.T) {
		frame := newFrameRecorder(10, 3)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 7, Height: 3})
		text := element.Text{Child: "hello world"}

		text.Paint(painter)

		if got := frame.row(0); got != "hello     " {
			t.Fatalf("row 0 = %q, want %q", got, "hello     ")
		}
		if got := frame.row(1); got != "world     " {
			t.Fatalf("row 1 = %q, want %q", got, "world     ")
		}
	})

	t.Run("should_apply_color_when_text_style_has_one", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 1})
		text := element.Text{Child: "hi", Style: element.TextStyle{Color: style.Red}}

		text.Paint(painter)

		got := frame.cells[point{0, 0}]
		if got.style != (style.Style{Fg: style.Red}) {
			t.Fatalf("cell style = %+v, want %+v", got.style, style.Style{Fg: style.Red})
		}
		if got.rune != 'h' {
			t.Fatalf("cell rune = %q, want %q", got.rune, 'h')
		}
	})

	t.Run("should_set_attribute_when_text_style_is_bold", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 1})
		text := element.Text{Child: "hi", Style: element.TextStyle{Bold: true}}

		text.Paint(painter)

		got := frame.cells[point{0, 0}].style
		if got != (style.Style{Attrs: style.Bold}) {
			t.Fatalf("cell style = %+v, want %+v", got, style.Style{Attrs: style.Bold})
		}
	})

	t.Run("should_draw_nothing_when_text_is_empty", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 1})
		text := element.Text{}

		text.Paint(painter)

		if got := frame.count(); got != 0 {
			t.Fatalf("painted %d cells, want 0", got)
		}
	})

	t.Run("should_keep_combining_marks_attached_to_their_base_rune", func(t *testing.T) {
		frame := newFrameRecorder(2, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 2, Height: 1})
		text := element.Text{Child: "e\u0301x"}

		text.Paint(painter)

		if got := frame.row(0); got != "e\u0301x" {
			t.Fatalf("row 0 = %q, want %q", got, "e\u0301x")
		}
		if got := text.Measure(element.Constraints{MaxWidth: 4}); got.Width != 2 {
			t.Fatalf("Measure().Width = %d, want 2", got.Width)
		}
	})

	t.Run("should_keep_combining_marks_when_wrapping", func(t *testing.T) {
		frame := newFrameRecorder(1, 2)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 1, Height: 2})
		text := element.Text{Child: "e\u0301x"}

		text.Paint(painter)

		if got := frame.row(0); got != "e\u0301" {
			t.Fatalf("row 0 = %q, want %q", got, "e\u0301")
		}
		if got := frame.row(1); got != "x" {
			t.Fatalf("row 1 = %q, want %q", got, "x")
		}
	})
}
