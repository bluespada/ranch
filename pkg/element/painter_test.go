package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestPainterOverlay(t *testing.T) {
	t.Run("should_fill_a_color_the_cell_leaves_unset", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		painter.Advanced().SetOverlay(style.Style{Fg: style.Red, Bg: style.Blue, Attrs: style.Bold})

		painter.Text(0, 0, "a", style.Style{})

		cell := frame.cells[point{0, 0}]
		if cell.style.Fg != style.Red || cell.style.Bg != style.Blue {
			t.Fatalf("cell style = %+v, want fg Red and bg Blue", cell.style)
		}
		if cell.style.Attrs&style.Bold == 0 {
			t.Fatalf("cell attrs = %v, want Bold", cell.style.Attrs)
		}
	})

	t.Run("should_keep_a_color_the_cell_sets", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		painter.Advanced().SetOverlay(style.Style{Fg: style.Red, Bg: style.Blue})

		painter.Text(0, 0, "a", style.Style{Fg: style.Green, Bg: style.Yellow})

		cell := frame.cells[point{0, 0}]
		if cell.style.Fg != style.Green || cell.style.Bg != style.Yellow {
			t.Fatalf("cell style = %+v, want fg Green and bg Yellow", cell.style)
		}
	})

	t.Run("should_apply_to_children_painted_through_the_painter", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		painter.Advanced().SetOverlay(style.Style{Bg: style.Blue})

		painter.Child(element.Text{Child: "a"}, element.Rect{Width: 1, Height: 1})

		cell := frame.cells[point{0, 0}]
		if cell.style.Bg != style.Blue {
			t.Fatalf("child cell style = %+v, want bg Blue", cell.style)
		}
	})

	t.Run("should_clear_the_overlay_when_a_zero_style_is_set", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		painter.Advanced().SetOverlay(style.Style{Bg: style.Blue})
		painter.Advanced().SetOverlay(style.Style{})

		painter.Text(0, 0, "a", style.Style{})

		cell := frame.cells[point{0, 0}]
		if cell.style.Bg != style.Default {
			t.Fatalf("cell style = %+v, want default background", cell.style)
		}
	})
}
