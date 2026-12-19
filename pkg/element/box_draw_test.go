package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestBoxDraw(t *testing.T) {
	t.Run("should_paint_under_the_children_in_the_inner_rect", func(t *testing.T) {
		var gotRect element.Rect
		box := element.Box{
			Style: element.BoxStyle{
				Border:  element.BorderOutline{},
				Padding: element.Padding{Top: 1, Left: 1},
				Width:   6,
				Height:  4,
			},
			Draw: func(p *element.Painter, rect element.Rect) {
				gotRect = rect
				p.Fill(rect, '.', style.Style{})
			},
			Children: []element.Element{element.Text{Child: "x"}},
		}
		frame := newFrameRecorder(6, 4)
		painter := element.NewPainter(frame, element.Rect{Width: 6, Height: 4})
		box.Paint(painter)

		// Inner rect excludes the border (1 each side) and the padding.
		want := element.Rect{X: 2, Y: 2, Width: 3, Height: 1}
		if gotRect != want {
			t.Fatalf("Draw rect = %v, want %v", gotRect, want)
		}
		if got := frame.cells[point{2, 2}]; got.rune != 'x' {
			t.Fatalf("child cell = %q, want the child painted over the Draw output", got.rune)
		}
		if got := frame.cells[point{3, 2}]; got.rune != '.' {
			t.Fatalf("draw cell = %q, want the Draw dot beside the child", got.rune)
		}
	})

	t.Run("should_not_run_when_the_inner_area_is_empty", func(t *testing.T) {
		called := false
		box := element.Box{
			Style: element.BoxStyle{Border: element.BorderOutline{}, Width: 2, Height: 2},
			Draw:  func(p *element.Painter, rect element.Rect) { called = true },
		}
		frame := newFrameRecorder(2, 2)
		painter := element.NewPainter(frame, element.Rect{Width: 2, Height: 2})
		box.Paint(painter)
		if called {
			t.Fatalf("Draw ran with no inner area, want it skipped")
		}
	})

	t.Run("should_receive_the_full_area_without_border_or_padding", func(t *testing.T) {
		var gotRect element.Rect
		box := element.Box{
			Style: element.BoxStyle{Width: 4, Height: 2},
			Draw:  func(p *element.Painter, rect element.Rect) { gotRect = rect },
		}
		frame := newFrameRecorder(4, 2)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 2})
		box.Paint(painter)
		if gotRect != (element.Rect{X: 0, Y: 0, Width: 4, Height: 2}) {
			t.Fatalf("Draw rect = %v, want the full box area", gotRect)
		}
	})
}
