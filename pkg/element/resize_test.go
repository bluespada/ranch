package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// resizableBox paints a bordered 8 by 4 box and returns the node for it.
func resizableBox(t *testing.T, resize element.ResizeEdges, onResize func(element.Size)) element.Node {
	t.Helper()
	frame := newFrameRecorder(12, 6)
	painter := element.NewPainter(frame, element.Rect{Width: 12, Height: 6})
	box := element.Box{
		Style: element.BoxStyle{
			Width:  8,
			Height: 4,
			Border: element.BorderOutline{},
		},
		OnResize: onResize,
		Resize:   resize,
	}
	painter.Child(box, element.Rect{Width: 8, Height: 4})
	nodes := painter.Nodes()
	if len(nodes) != 1 {
		t.Fatalf("Nodes() returned %d nodes, want 1", len(nodes))
	}
	return nodes[0]
}

func TestNodeResizeAt(t *testing.T) {
	noop := func(element.Size) {}

	t.Run("should_report_the_right_edge_by_default", func(t *testing.T) {
		node := resizableBox(t, 0, noop)

		handler, edges, ok := node.ResizeAt(element.Point{X: 7, Y: 1})

		if !ok || handler == nil {
			t.Fatalf("ResizeAt({7,1}) = false, want the right edge handler")
		}
		if edges != element.ResizeRight {
			t.Fatalf("edges = %v, want ResizeRight", edges)
		}
	})

	t.Run("should_report_the_bottom_edge_by_default", func(t *testing.T) {
		node := resizableBox(t, 0, noop)

		_, edges, ok := node.ResizeAt(element.Point{X: 3, Y: 3})

		if !ok || edges != element.ResizeBottom {
			t.Fatalf("ResizeAt({3,3}) = edges %v ok %v, want ResizeBottom", edges, ok)
		}
	})

	t.Run("should_report_both_edges_at_a_corner", func(t *testing.T) {
		node := resizableBox(t, 0, noop)

		_, edges, ok := node.ResizeAt(element.Point{X: 7, Y: 3})

		if !ok || edges != element.ResizeRight|element.ResizeBottom {
			t.Fatalf("ResizeAt({7,3}) = edges %v ok %v, want right and bottom", edges, ok)
		}
	})

	t.Run("should_ignore_the_inside_of_the_box", func(t *testing.T) {
		node := resizableBox(t, 0, noop)

		if _, _, ok := node.ResizeAt(element.Point{X: 3, Y: 1}); ok {
			t.Fatalf("ResizeAt({3,1}) = true, want false inside the box")
		}
	})

	t.Run("should_honor_the_selected_edges", func(t *testing.T) {
		node := resizableBox(t, element.ResizeLeft, noop)

		_, edges, ok := node.ResizeAt(element.Point{X: 0, Y: 1})
		if !ok || edges != element.ResizeLeft {
			t.Fatalf("ResizeAt({0,1}) = edges %v ok %v, want ResizeLeft", edges, ok)
		}
		if _, _, ok := node.ResizeAt(element.Point{X: 7, Y: 1}); ok {
			t.Fatalf("ResizeAt({7,1}) = true, want false for a disabled edge")
		}
	})

	t.Run("should_find_a_handler_through_a_transparent_parent", func(t *testing.T) {
		frame := newFrameRecorder(10, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 3})
		inner := element.Box{
			Style:    element.BoxStyle{Width: 1, Height: 2, Background: style.Blue},
			Resize:   element.ResizeRight,
			OnResize: noop,
		}
		painter.Child(element.Box{
			Style:    element.BoxStyle{Flex: element.StyleFlexRow},
			Children: []element.Element{inner},
		}, element.Rect{Width: 10, Height: 3})
		nodes := painter.Nodes()
		if len(nodes) != 1 {
			t.Fatalf("Nodes() returned %d nodes, want 1", len(nodes))
		}

		_, edges, ok := nodes[0].ResizeAt(element.Point{X: 0, Y: 0})

		if !ok || edges != element.ResizeRight {
			t.Fatalf("ResizeAt({0,0}) = edges %v ok %v, want ResizeRight", edges, ok)
		}
	})

	t.Run("should_report_no_handler_without_a_callback", func(t *testing.T) {
		node := resizableBox(t, 0, nil)

		if _, _, ok := node.ResizeAt(element.Point{X: 7, Y: 1}); ok {
			t.Fatalf("ResizeAt({7,1}) = true, want false without OnResize")
		}
	})
}
