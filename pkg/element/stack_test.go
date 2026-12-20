package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestStack(t *testing.T) {
	t.Run("should_measure_positioned_children_from_their_offsets", func(t *testing.T) {
		stack := element.Stack{Children: []element.Element{
			element.Text{Child: "abc"},
			element.Positioned{Left: 2, Top: 1, Child: element.Text{Child: "x"}},
		}}
		got := stack.Measure(element.Constraints{MaxWidth: 20, MaxHeight: 10})
		if got != (element.Size{Width: 3, Height: 2}) {
			t.Fatalf("Measure() = %v, want 3x2", got)
		}
	})

	t.Run("should_paint_a_positioned_child_over_an_earlier_child", func(t *testing.T) {
		stack := element.Stack{Children: []element.Element{
			element.Text{Child: "abc"},
			element.Positioned{Left: 2, Top: 0, Child: element.Text{Child: "x"}},
		}}
		frame := newFrameRecorder(5, 2)
		painter := element.NewPainterIn(frame, element.Rect{Width: 5, Height: 2}, element.Env{Terminal: element.Size{Width: 5, Height: 2}})
		stack.Paint(painter)
		if got := frame.row(0); got != "abx  " {
			t.Fatalf("row 0 = %q, want abx", got)
		}
	})

	t.Run("should_place_from_the_right_and_bottom_edges", func(t *testing.T) {
		base := element.Box{Style: element.BoxStyle{Width: 10, Height: 4}}
		stack := element.Stack{Children: []element.Element{
			base,
			element.Positioned{Right: 1, Bottom: 1, Child: element.Text{Child: "x"}},
		}}
		frame := newFrameRecorder(10, 4)
		painter := element.NewPainterIn(frame, element.Rect{Width: 10, Height: 4}, element.Env{Terminal: element.Size{Width: 10, Height: 4}})
		stack.Paint(painter)
		if !frame.drew(8, 2) {
			t.Fatalf("positioned cell was not drawn at (8,2); row 2 = %q", frame.row(2))
		}
	})

	t.Run("should_drop_a_positioned_child_outside_the_stack_rect", func(t *testing.T) {
		stack := element.Stack{Children: []element.Element{
			element.Text{Child: "abc"},
			element.Positioned{Left: 20, Top: 0, Child: element.Text{Child: "x"}},
		}}
		frame := newFrameRecorder(5, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 5, Height: 1}, element.Env{Terminal: element.Size{Width: 5, Height: 1}})
		stack.Paint(painter)
		if got := frame.row(0); got != "abc  " {
			t.Fatalf("row 0 = %q, want only the base text", got)
		}
	})
}
