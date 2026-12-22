package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestDragEventDelta(t *testing.T) {
	t.Run("should_report_the_movement_since_the_press", func(t *testing.T) {
		event := element.DragEvent{Start: element.Point{X: 2, Y: 1}, Point: element.Point{X: 5, Y: 3}}
		if got := event.Delta(); got != (element.Point{X: 3, Y: 2}) {
			t.Fatalf("Delta() = %v, want {3 2}", got)
		}
	})
}

func TestNodeDragAt(t *testing.T) {
	t.Run("should_report_the_drag_callbacks_over_the_region", func(t *testing.T) {
		region := element.DragRegion{
			Child:       element.Text{Child: "abc"},
			OnDragStart: func(element.DragEvent) {},
		}
		node := element.Node{
			Element: region,
			Rect:    element.Rect{Width: 3, Height: 1},
			Ink:     element.Rect{Width: 3, Height: 1},
		}
		callbacks, rect, ok := node.DragAt(element.Point{X: 1, Y: 0})
		if !ok || callbacks.Start == nil {
			t.Fatal("DragAt() did not reach the region")
		}
		if rect != (element.Rect{Width: 3, Height: 1}) {
			t.Fatalf("rect = %v, want the region rect", rect)
		}
	})

	t.Run("should_report_no_region_without_callbacks", func(t *testing.T) {
		node := element.Node{
			Element: element.DragRegion{Child: element.Text{Child: "abc"}},
			Rect:    element.Rect{Width: 3, Height: 1},
			Ink:     element.Rect{Width: 3, Height: 1},
		}
		if _, _, ok := node.DragAt(element.Point{X: 1, Y: 0}); ok {
			t.Fatal("DragAt() = true, want false without callbacks")
		}
	})

	t.Run("should_ignore_a_point_outside_the_painted_cells", func(t *testing.T) {
		region := element.DragRegion{
			Child:       element.Text{Child: "abc"},
			OnDragStart: func(element.DragEvent) {},
		}
		node := element.Node{
			Element: region,
			Rect:    element.Rect{Width: 6, Height: 1},
			Ink:     element.Rect{Width: 3, Height: 1},
		}
		if _, _, ok := node.DragAt(element.Point{X: 5, Y: 0}); ok {
			t.Fatal("DragAt({5,0}) = true, want false outside the ink")
		}
	})

	t.Run("should_pick_the_deepest_drag_region", func(t *testing.T) {
		outerStart, innerStart := 0, 0
		inner := element.DragRegion{
			Child:       element.Text{Child: "in"},
			OnDragStart: func(element.DragEvent) { innerStart++ },
		}
		outer := element.DragRegion{
			Child:       inner,
			OnDragStart: func(element.DragEvent) { outerStart++ },
		}
		node := element.Node{
			Element: outer,
			Rect:    element.Rect{Width: 4, Height: 1},
			Ink:     element.Rect{Width: 4, Height: 1},
			Children: []element.Node{{
				Element: inner,
				Rect:    element.Rect{Width: 2, Height: 1},
				Ink:     element.Rect{Width: 2, Height: 1},
			}},
		}
		callbacks, rect, ok := node.DragAt(element.Point{X: 1, Y: 0})
		if !ok {
			t.Fatal("DragAt() = false, want the inner region")
		}
		if rect.Width != 2 {
			t.Fatalf("rect width = %d, want the inner rect", rect.Width)
		}
		callbacks.Start(element.DragEvent{})
		if innerStart != 1 || outerStart != 0 {
			t.Fatalf("starts = %d inner, %d outer, want only the inner", innerStart, outerStart)
		}
	})

	t.Run("should_stop_at_a_child_that_blocks_input", func(t *testing.T) {
		outer := element.DragRegion{
			Child:       element.Text{Child: "abc"},
			OnDragStart: func(element.DragEvent) {},
		}
		node := element.Node{
			Element: outer,
			Rect:    element.Rect{Width: 4, Height: 1},
			Ink:     element.Rect{Width: 4, Height: 1},
			Children: []element.Node{{
				Element: blockingBox{block: true},
				Rect:    element.Rect{Width: 2, Height: 1},
			}},
		}
		if _, _, ok := node.DragAt(element.Point{X: 1, Y: 0}); ok {
			t.Fatal("DragAt() = true, want false through a blocking child")
		}
	})

	t.Run("should_measure_and_paint_its_child", func(t *testing.T) {
		region := element.DragRegion{Child: element.Text{Child: "drag"}}
		if got := region.Measure(element.Constraints{MaxWidth: 10}); got != (element.Size{Width: 4, Height: 1}) {
			t.Fatalf("Measure() = %v, want 4x1", got)
		}
		if got := (element.DragRegion{}).Measure(element.Constraints{MaxWidth: 10}); got != (element.Size{}) {
			t.Fatalf("Measure() without child = %v, want zero", got)
		}
		frame := newFrameRecorder(6, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 6, Height: 1})
		region.Paint(painter)
		if got := frame.row(0); got != "drag  " {
			t.Fatalf("row = %q, want drag", got)
		}
		empty := element.NewPainter(frame, element.Rect{Width: 6, Height: 1})
		(element.DragRegion{}).Paint(empty)
	})
}
