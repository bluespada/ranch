package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestTableResize(t *testing.T) {
	t.Run("should_report_the_table_edge_handler", func(t *testing.T) {
		var got element.Size
		table := variantTable(element.TableStyle{Padding: -1})
		table.OnResize = func(total element.Size) { got = total }
		table.Resize = element.ResizeRight
		rect := element.Rect{X: 0, Y: 0, Width: 5, Height: 5}
		node := element.Node{Rect: rect, Ink: rect, Element: table}

		handler, edges, ok := node.ResizeAt(element.Point{X: 4, Y: 2})
		if !ok || handler == nil {
			t.Fatalf("ResizeAt() = %v, %v, want a handler", edges, ok)
		}
		if edges != element.ResizeRight {
			t.Fatalf("edges = %v, want ResizeRight", edges)
		}
		handler(element.Size{Width: 9, Height: 5})
		if got != (element.Size{Width: 9, Height: 5}) {
			t.Fatalf("handler size = %v, want the resolved total size", got)
		}
	})

	t.Run("should_report_no_handler_when_not_resizable", func(t *testing.T) {
		table := variantTable(element.TableStyle{Padding: -1})
		table.OnResize = func(element.Size) {}
		// Resize zero (ResizeNone) means not resizable.
		rect := element.Rect{X: 0, Y: 0, Width: 5, Height: 5}
		node := element.Node{Rect: rect, Ink: rect, Element: table}
		if _, _, ok := node.ResizeAt(element.Point{X: 4, Y: 2}); ok {
			t.Fatalf("ResizeAt() = true, want false with ResizeNone")
		}
	})

	t.Run("should_use_configured_edges", func(t *testing.T) {
		table := variantTable(element.TableStyle{Padding: -1})
		table.OnResize = func(element.Size) {}
		table.Resize = element.ResizeLeft | element.ResizeTop
		rect := element.Rect{X: 0, Y: 0, Width: 5, Height: 5}
		node := element.Node{Rect: rect, Ink: rect, Element: table}

		_, edges, ok := node.ResizeAt(element.Point{X: 0, Y: 0})
		if !ok || edges != element.ResizeLeft|element.ResizeTop {
			t.Fatalf("ResizeAt() = %v, %v, want left and top edges", edges, ok)
		}
	})

	t.Run("should_report_no_handler_without_OnResize", func(t *testing.T) {
		table := variantTable(element.TableStyle{Padding: -1})
		table.Resize = element.ResizeBoth
		rect := element.Rect{X: 0, Y: 0, Width: 5, Height: 5}
		node := element.Node{Rect: rect, Ink: rect, Element: table}
		if _, _, ok := node.ResizeAt(element.Point{X: 4, Y: 4}); ok {
			t.Fatalf("ResizeAt() = true, want false without OnResize")
		}
	})

	t.Run("should_report_unbounded_limits", func(t *testing.T) {
		table := variantTable(element.TableStyle{Padding: -1})
		min, max := table.ResizeLimits()
		if min != (element.Size{}) || max != (element.Size{}) {
			t.Fatalf("Table ResizeLimits() = %v..%v, want zero (unbounded)", min, max)
		}
	})

	t.Run("should_honor_fixed_width_and_height", func(t *testing.T) {
		table := variantTable(element.TableStyle{Variant: element.TableVariantGrid, Padding: -1})
		table.Width = 9
		table.Height = 6
		got := table.Measure(element.Constraints{MaxWidth: 20})
		want := element.Size{Width: 9, Height: 6}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})
}
