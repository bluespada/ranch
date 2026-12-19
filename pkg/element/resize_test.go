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
	nodes := painter.Advanced().Nodes()
	if len(nodes) != 1 {
		t.Fatalf("Nodes() returned %d nodes, want 1", len(nodes))
	}
	return nodes[0]
}

func TestNodeResizeAt(t *testing.T) {
	noop := func(element.Size) {}

	t.Run("should_report_no_handler_when_not_resizable", func(t *testing.T) {
		node := resizableBox(t, element.ResizeNone, noop)
		if _, _, ok := node.ResizeAt(element.Point{X: 7, Y: 1}); ok {
			t.Fatalf("ResizeAt({7,1}) = true, want false with ResizeNone")
		}
	})

	t.Run("should_report_the_right_edge", func(t *testing.T) {
		node := resizableBox(t, element.ResizeRight, noop)

		handler, edges, ok := node.ResizeAt(element.Point{X: 7, Y: 1})

		if !ok || handler == nil {
			t.Fatalf("ResizeAt({7,1}) = false, want the right edge handler")
		}
		if edges != element.ResizeRight {
			t.Fatalf("edges = %v, want ResizeRight", edges)
		}
	})

	t.Run("should_report_the_bottom_edge", func(t *testing.T) {
		node := resizableBox(t, element.ResizeBottom, noop)

		_, edges, ok := node.ResizeAt(element.Point{X: 3, Y: 3})

		if !ok || edges != element.ResizeBottom {
			t.Fatalf("ResizeAt({3,3}) = edges %v ok %v, want ResizeBottom", edges, ok)
		}
	})

	t.Run("should_report_both_edges_at_a_corner", func(t *testing.T) {
		node := resizableBox(t, element.ResizeBoth, noop)

		_, edges, ok := node.ResizeAt(element.Point{X: 7, Y: 3})

		if !ok || edges != element.ResizeRight|element.ResizeBottom {
			t.Fatalf("ResizeAt({7,3}) = edges %v ok %v, want right and bottom", edges, ok)
		}
	})

	t.Run("should_ignore_the_inside_of_the_box", func(t *testing.T) {
		node := resizableBox(t, element.ResizeBoth, noop)

		if _, _, ok := node.ResizeAt(element.Point{X: 3, Y: 1}); ok {
			t.Fatalf("ResizeAt({3,1}) = true, want false inside the box")
		}
	})

	t.Run("should_ignore_a_point_outside_the_rect", func(t *testing.T) {
		node := resizableBox(t, element.ResizeBoth, noop)
		if _, _, ok := node.ResizeAt(element.Point{X: 8, Y: 1}); ok {
			t.Fatalf("ResizeAt({8,1}) = true, want false outside the rect")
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

	t.Run("should_hit_a_rect_edge_regardless_of_ink", func(t *testing.T) {
		// ResizeAt hits rect edges: a transparent edge still drags.
		var got element.Size
		rect := element.Rect{X: 0, Y: 0, Width: 5, Height: 5}
		node := element.Node{
			Rect: rect,
			Element: element.Box{
				Resize:   element.ResizeRight,
				OnResize: func(s element.Size) { got = s },
			},
		}
		handler, edges, ok := node.ResizeAt(element.Point{X: 4, Y: 2})
		if !ok || edges != element.ResizeRight || handler == nil {
			t.Fatalf("ResizeAt() = edges %v ok %v handler %v, want ResizeRight without ink", edges, ok, handler != nil)
		}
		// The handler receives the resolved total size of the box.
		handler(element.Size{Width: 9, Height: 5})
		if got != (element.Size{Width: 9, Height: 5}) {
			t.Fatalf("handler size = %v, want the resolved total size", got)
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
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 1 {
			t.Fatalf("Nodes() returned %d nodes, want 1", len(nodes))
		}

		_, edges, ok := nodes[0].ResizeAt(element.Point{X: 0, Y: 0})

		if !ok || edges != element.ResizeRight {
			t.Fatalf("ResizeAt({0,0}) = edges %v ok %v, want ResizeRight", edges, ok)
		}
	})

	t.Run("should_report_no_handler_without_a_callback", func(t *testing.T) {
		node := resizableBox(t, element.ResizeBoth, nil)

		if _, _, ok := node.ResizeAt(element.Point{X: 7, Y: 1}); ok {
			t.Fatalf("ResizeAt({7,1}) = true, want false without OnResize")
		}
	})

	t.Run("should_report_no_handler_without_a_resizable_element", func(t *testing.T) {
		node := element.Node{
			Rect:    element.Rect{Width: 5, Height: 5},
			Element: element.Text{Child: "hi"},
		}
		if _, _, ok := node.ResizeAt(element.Point{X: 4, Y: 2}); ok {
			t.Fatalf("ResizeAt() = true, want false for a non-resizable element")
		}
	})
}

func TestResizeLimits(t *testing.T) {
	t.Run("should_report_the_style_min_and_max_bounds", func(t *testing.T) {
		box := element.Box{Style: element.BoxStyle{MinWidth: 3, MaxWidth: 9, MinHeight: 2, MaxHeight: 7}}
		limits, ok := any(box).(element.ResizeLimits)
		if !ok {
			t.Fatalf("Box does not implement ResizeLimits")
		}
		min, max := limits.ResizeLimits()
		if min != (element.Size{Width: 3, Height: 2}) || max != (element.Size{Width: 9, Height: 7}) {
			t.Fatalf("ResizeLimits() = %v..%v, want 3x2..9x7", min, max)
		}
	})

	t.Run("should_report_unbounded_for_an_unstyled_box", func(t *testing.T) {
		limits := element.Box{}
		min, max := limits.ResizeLimits()
		if min != (element.Size{}) || max != (element.Size{}) {
			t.Fatalf("ResizeLimits() = %v..%v, want zero (unbounded)", min, max)
		}
	})

	t.Run("should_clamp_negative_bounds_to_zero", func(t *testing.T) {
		box := element.Box{Style: element.BoxStyle{MinWidth: -4, MaxHeight: -2}}
		min, max := box.ResizeLimits()
		if min.Width != 0 || max.Height != 0 {
			t.Fatalf("ResizeLimits() = %v..%v, want negative bounds clamped to 0", min, max)
		}
	})
}

// customDivider is a custom element that paints one column and reports itself
// as a resize handle, like an application-level split border.
type customDivider struct {
	onResize func(element.Size)
	edges    element.ResizeEdges
}

func (d customDivider) Measure(c element.Constraints) element.Size {
	return element.Size{Width: 1}
}

func (d customDivider) Paint(p *element.Painter) {
	for y := 0; y < p.Size().Height; y++ {
		p.Set(0, y, '│', style.Style{})
	}
}

func (d customDivider) ResizeHandle() (func(element.Size), element.ResizeEdges) {
	return d.onResize, d.edges
}

func TestNodeResizeAtCustomElement(t *testing.T) {
	t.Run("should_use_a_custom_element_resize_handle", func(t *testing.T) {
		called := false
		frame := newFrameRecorder(12, 6)
		painter := element.NewPainter(frame, element.Rect{Width: 12, Height: 6})
		painter.Child(customDivider{
			edges: element.ResizeRight,
			onResize: func(total element.Size) {
				if total.Width != 2 {
					t.Fatalf("total.Width = %d, want the resolved total size 2", total.Width)
				}
				called = true
			},
		}, element.Rect{Width: 1, Height: 6})
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 1 {
			t.Fatalf("Nodes() returned %d nodes, want 1", len(nodes))
		}
		handler, edges, ok := nodes[0].ResizeAt(element.Point{X: 0, Y: 3})
		if !ok || edges != element.ResizeRight || handler == nil {
			t.Fatalf("ResizeAt({0,3}) = edges %v ok %v handler %v, want ResizeRight", edges, ok, handler != nil)
		}
		handler(element.Size{Width: 2})
		if !called {
			t.Fatal("OnResize was not called")
		}
	})

	t.Run("should_hit_the_edge_even_when_the_element_painted_nothing", func(t *testing.T) {
		// ResizeAt matches rect edges, so ink no longer gates the handle.
		node := element.Node{
			Element: customDivider{edges: element.ResizeRight, onResize: func(element.Size) {}},
			Rect:    element.Rect{Width: 1, Height: 6},
		}
		if _, _, ok := node.ResizeAt(element.Point{X: 0, Y: 3}); !ok {
			t.Fatal("ResizeAt = false, want true on the rect edge without ink")
		}
	})
}
