package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestWrap(t *testing.T) {
	t.Run("should_break_to_a_new_line_when_the_next_child_does_not_fit", func(t *testing.T) {
		wrap := element.Wrap{Gap: 1, Children: []element.Element{
			element.Text{Child: "aa"},
			element.Text{Child: "bb"},
			element.Text{Child: "cc"},
		}}
		got := wrap.Measure(element.Constraints{MaxWidth: 5})
		if got != (element.Size{Width: 5, Height: 2}) {
			t.Fatalf("Measure() = %v, want 5x2", got)
		}
	})

	t.Run("should_paint_children_on_two_lines", func(t *testing.T) {
		wrap := element.Wrap{Gap: 1, Children: []element.Element{
			element.Text{Child: "aa"},
			element.Text{Child: "bb"},
			element.Text{Child: "cc"},
		}}
		frame := newFrameRecorder(5, 2)
		painter := element.NewPainterIn(frame, element.Rect{Width: 5, Height: 2}, element.Env{Terminal: element.Size{Width: 5, Height: 2}})
		wrap.Paint(painter)
		if frame.row(0) != "aa bb" || frame.row(1) != "cc   " {
			t.Fatalf("rows = %q / %q, want aa bb and cc", frame.row(0), frame.row(1))
		}
	})
}

func TestClip(t *testing.T) {
	t.Run("should_drop_cells_outside_the_clip_rect", func(t *testing.T) {
		clip := element.Clip{
			Rect:  element.Rect{X: 0, Y: 0, Width: 2, Height: 1},
			Child: element.Text{Child: "abcd"},
		}
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 1}, element.Env{Terminal: element.Size{Width: 4, Height: 1}})
		clip.Paint(painter)
		if got := frame.row(0); got != "ab  " {
			t.Fatalf("row = %q, want only the clipped ab", got)
		}
	})

	t.Run("should_measure_the_child_size", func(t *testing.T) {
		clip := element.Clip{Child: element.Text{Child: "abc"}}
		if got := clip.Measure(element.Constraints{MaxWidth: 10}); got != (element.Size{Width: 3, Height: 1}) {
			t.Fatalf("Measure() = %v, want 3x1", got)
		}
	})
}

func TestSeparator(t *testing.T) {
	t.Run("should_fill_a_row_with_the_horizontal_rule", func(t *testing.T) {
		sep := element.Separator{}
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 1}, element.Env{Terminal: element.Size{Width: 4, Height: 1}})
		sep.Paint(painter)
		if got := frame.row(0); got != "────" {
			t.Fatalf("row = %q, want a horizontal rule", got)
		}
	})

	t.Run("should_fill_a_column_with_the_vertical_rule", func(t *testing.T) {
		sep := element.Separator{Vertical: true}
		frame := newFrameRecorder(1, 3)
		painter := element.NewPainterIn(frame, element.Rect{Width: 1, Height: 3}, element.Env{Terminal: element.Size{Width: 1, Height: 3}})
		sep.Paint(painter)
		if frame.row(0) != "│" || frame.row(2) != "│" {
			t.Fatalf("rows = %q %q, want vertical rules", frame.row(0), frame.row(2))
		}
	})
}
