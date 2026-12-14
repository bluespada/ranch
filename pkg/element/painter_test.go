package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestPainterText(t *testing.T) {
	t.Run("should_clip_cells_when_text_exceeds_rect_width", func(t *testing.T) {
		frame := newFrameRecorder(10, 2)
		painter := element.NewPainter(frame, element.Rect{X: 2, Y: 0, Width: 3, Height: 1})

		painter.Text(0, 0, "abcdef", style.Style{})

		if got := frame.row(0); got != "  abc     " {
			t.Fatalf("row 0 = %q, want %q", got, "  abc     ")
		}
		if frame.drew(5, 0) {
			t.Fatalf("cell (5,0) was painted, want it clipped")
		}
	})

	t.Run("should_advance_two_cells_when_text_has_wide_rune", func(t *testing.T) {
		frame := newFrameRecorder(6, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 6, Height: 1})

		painter.Text(0, 0, "日a", style.Style{})

		if got := frame.cells[point{0, 0}].rune; got != '日' {
			t.Fatalf("cell (0,0) = %q, want %q", got, '日')
		}
		if got := frame.cells[point{2, 0}].rune; got != 'a' {
			t.Fatalf("cell (2,0) = %q, want %q", got, 'a')
		}
	})

	t.Run("should_drop_cells_when_rune_does_not_fit_inside_rect", func(t *testing.T) {
		frame := newFrameRecorder(6, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 1, Height: 1})

		painter.Text(0, 0, "日本", style.Style{})

		if frame.drew(0, 0) {
			t.Fatalf("cell (0,0) was painted, want the wide rune dropped")
		}
	})
}

func TestPainterFill(t *testing.T) {
	t.Run("should_fill_every_cell_when_rect_covers_area", func(t *testing.T) {
		frame := newFrameRecorder(4, 2)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 2})

		painter.Fill(element.Rect{X: 0, Y: 0, Width: 4, Height: 2}, '.', style.Style{})

		if got := frame.row(0); got != "...." {
			t.Fatalf("row 0 = %q, want %q", got, "....")
		}
		if got := frame.row(1); got != "...." {
			t.Fatalf("row 1 = %q, want %q", got, "....")
		}
	})

	t.Run("should_clip_fill_when_rect_starts_before_parent", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 1})

		painter.Fill(element.Rect{X: -1, Y: 0, Width: 3, Height: 1}, '.', style.Style{})

		if got := frame.row(0); got != "..  " {
			t.Fatalf("row 0 = %q, want %q", got, "..  ")
		}
	})
}

func TestPainterChild(t *testing.T) {
	t.Run("should_offset_child_rect_when_child_rect_is_local", func(t *testing.T) {
		frame := newFrameRecorder(20, 20)
		painter := element.NewPainter(frame, element.Rect{X: 3, Y: 1, Width: 10, Height: 10})

		painter.Child(element.Text{Child: "x"}, element.Rect{X: 1, Y: 1, Width: 4, Height: 2})

		got := painter.Nodes()[0].Rect
		want := element.Rect{X: 4, Y: 2, Width: 4, Height: 2}
		if got != want {
			t.Fatalf("child rect = %v, want %v", got, want)
		}
	})

	t.Run("should_clip_child_rect_when_it_exceeds_parent", func(t *testing.T) {
		frame := newFrameRecorder(20, 20)
		painter := element.NewPainter(frame, element.Rect{X: 2, Y: 2, Width: 3, Height: 3})

		painter.Child(element.Text{Child: "x"}, element.Rect{X: 2, Y: 2, Width: 5, Height: 5})

		got := painter.Nodes()[0].Rect
		want := element.Rect{X: 4, Y: 4, Width: 1, Height: 1}
		if got != want {
			t.Fatalf("child rect = %v, want %v", got, want)
		}
	})

	t.Run("should_clip_painter_rect_when_frame_is_smaller", func(t *testing.T) {
		frame := newFrameRecorder(5, 3)
		painter := element.NewPainter(frame, element.Rect{X: 4, Y: 2, Width: 10, Height: 10})

		got := painter.Rect()

		want := element.Rect{X: 4, Y: 2, Width: 1, Height: 1}
		if got != want {
			t.Fatalf("Rect() = %v, want %v", got, want)
		}
	})
}

// TestPainterInk pins the cells a painter reports having written, which is what a
// click is tested against: an element answers only on the cells it painted.
func TestPainterInk(t *testing.T) {
	t.Run("should_report_nothing_when_no_cell_was_painted", func(t *testing.T) {
		frame := newFrameRecorder(10, 4)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 4})

		if got := painter.Ink(); got != (element.Rect{}) {
			t.Fatalf("Ink() = %v, want the zero rect", got)
		}
	})

	t.Run("should_report_the_cell_when_one_cell_is_set", func(t *testing.T) {
		frame := newFrameRecorder(10, 4)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 4})

		painter.Set(2, 1, 'x', style.Style{})

		want := element.Rect{X: 2, Y: 1, Width: 1, Height: 1}
		if got := painter.Ink(); got != want {
			t.Fatalf("Ink() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_both_columns_of_a_wide_rune", func(t *testing.T) {
		frame := newFrameRecorder(10, 4)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 4})

		painter.Text(1, 0, "a界", style.Style{})

		want := element.Rect{X: 1, Y: 0, Width: 3, Height: 1}
		if got := painter.Ink(); got != want {
			t.Fatalf("Ink() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_the_whole_rect_when_a_rect_is_filled", func(t *testing.T) {
		frame := newFrameRecorder(10, 4)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 4})

		painter.Fill(element.Rect{X: 1, Y: 1, Width: 2, Height: 2}, ' ', style.Style{})

		want := element.Rect{X: 1, Y: 1, Width: 2, Height: 2}
		if got := painter.Ink(); got != want {
			t.Fatalf("Ink() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_frame_coordinates_when_the_painter_is_offset", func(t *testing.T) {
		frame := newFrameRecorder(10, 4)
		painter := element.NewPainter(frame, element.Rect{X: 5, Y: 3, Width: 5, Height: 1})

		painter.Set(1, 0, 'x', style.Style{})

		want := element.Rect{X: 6, Y: 3, Width: 1, Height: 1}
		if got := painter.Ink(); got != want {
			t.Fatalf("Ink() = %v, want %v", got, want)
		}
	})

	t.Run("should_drop_cells_when_the_painter_clips_them", func(t *testing.T) {
		frame := newFrameRecorder(10, 4)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})

		painter.Set(4, 0, 'x', style.Style{})

		if got := painter.Ink(); got != (element.Rect{}) {
			t.Fatalf("Ink() = %v, want the zero rect", got)
		}
	})

	t.Run("should_record_the_ink_of_a_child_in_frame_coordinates", func(t *testing.T) {
		frame := newFrameRecorder(10, 4)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 4})

		painter.Child(element.Text{Child: "hi"}, element.Rect{X: 2, Y: 1, Width: 6, Height: 1})

		want := element.Rect{X: 2, Y: 1, Width: 2, Height: 1}
		if got := painter.Nodes()[0].Ink; got != want {
			t.Fatalf("child ink = %v, want %v", got, want)
		}
	})

	t.Run("should_record_no_ink_when_the_child_painted_nothing", func(t *testing.T) {
		frame := newFrameRecorder(10, 4)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 4})

		painter.Child(element.Box{}, element.Rect{X: 0, Y: 0, Width: 4, Height: 2})

		if got := painter.Nodes()[0].Ink; got != (element.Rect{}) {
			t.Fatalf("child ink = %v, want the zero rect", got)
		}
	})
}
