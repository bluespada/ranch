package ranch_test

import (
	"testing"

	"github.com/bluespada/ranch"
)

func TestPublicDragRegion(t *testing.T) {
	t.Run("should_expose_the_drag_callbacks_through_the_public_element", func(t *testing.T) {
		var event ranch.DragEvent
		region := ranch.DragRegion{
			Child: ranch.Text{Child: "drag"},
			OnDrag: func(got ranch.DragEvent) {
				event = got
			},
		}
		callbacks := region.DragHandle()
		if callbacks.Drag == nil {
			t.Fatal("DragHandle().Drag = nil, want the OnDrag callback")
		}
		callbacks.Drag(ranch.DragEvent{Start: ranch.Point{X: 1}, Point: ranch.Point{X: 4}})
		if got := event.Delta(); got != (ranch.Point{X: 3}) {
			t.Fatalf("Delta() = %v, want {3 0}", got)
		}
		if got := region.Measure(ranch.Constraints{MaxWidth: 10}); got != (ranch.Size{Width: 4, Height: 1}) {
			t.Fatalf("Measure() = %v, want 4x1", got)
		}
	})

	t.Run("should_report_the_region_through_the_public_node_helper", func(t *testing.T) {
		region := ranch.DragRegion{
			Child:       ranch.Text{Child: "drag"},
			OnDragStart: func(ranch.DragEvent) {},
		}
		node := ranch.Node{
			Element: region,
			Rect:    ranch.Rect{Width: 4, Height: 1},
			Ink:     ranch.Rect{Width: 4, Height: 1},
		}
		callbacks, rect, ok := node.DragAt(ranch.Point{X: 2})
		if !ok || callbacks.Start == nil {
			t.Fatal("DragAt() = false, want the drag region")
		}
		if rect.Width != 4 {
			t.Fatalf("rect width = %d, want 4", rect.Width)
		}
	})
}
