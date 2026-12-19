package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

type blockingBox struct {
	element.Box
	block bool
}

func (b blockingBox) BlocksInput() bool {
	return b.block
}

func TestInputBlocker(t *testing.T) {
	lower := element.Node{
		Rect:    element.Rect{X: 0, Y: 0, Width: 10, Height: 4},
		Ink:     element.Rect{X: 0, Y: 0, Width: 10, Height: 4},
		Element: element.Box{OnClick: func() {}, OnSelect: func(string) {}, Resize: element.ResizeRight, OnResize: func(element.Size) {}},
	}
	scroll := element.Node{
		Rect:    element.Rect{X: 0, Y: 0, Width: 10, Height: 4},
		Ink:     element.Rect{X: 0, Y: 0, Width: 10, Height: 4},
		Element: element.ScrollView{Child: columnOf("s")},
	}
	upper := element.Node{
		Rect:    element.Rect{X: 0, Y: 0, Width: 10, Height: 4},
		Element: blockingBox{block: true},
	}
	root := element.Node{
		Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 4},
		Ink:      element.Rect{X: 0, Y: 0, Width: 10, Height: 4},
		Children: []element.Node{lower, scroll, upper},
	}

	t.Run("should_block_clicks_selection_and_resize_on_lower_siblings", func(t *testing.T) {
		point := element.Point{X: 2, Y: 1}
		if root.ClickableAt(point) {
			t.Fatal("ClickableAt() = true, want false behind a blocking layer")
		}
		if root.ClickAt(point) {
			t.Fatal("ClickAt() = true, want false behind a blocking layer")
		}
		if root.SelectableAt(point) {
			t.Fatal("SelectableAt() = true, want false behind a blocking layer")
		}
		if root.SelectAt(point, "text") {
			t.Fatal("SelectAt() = true, want false behind a blocking layer")
		}
		if _, _, ok := root.ResizeAt(point); ok {
			t.Fatal("ResizeAt() = true, want false behind a blocking layer")
		}
	})

	t.Run("should_block_scroll_on_lower_siblings", func(t *testing.T) {
		if _, ok := root.ScrollAt(element.Point{X: 2, Y: 1}); ok {
			t.Fatal("ScrollAt() = true, want false behind a blocking layer")
		}
	})

	t.Run("should_report_the_point_as_blocked", func(t *testing.T) {
		if !root.InputBlockedAt(element.Point{X: 2, Y: 1}) {
			t.Fatal("InputBlockedAt() = false, want true")
		}
	})

	t.Run("should_leave_lower_siblings_reachable_when_not_blocking", func(t *testing.T) {
		open := upper
		open.Element = blockingBox{block: false}
		root.Children = []element.Node{lower, open}
		point := element.Point{X: 2, Y: 1}
		if !root.ClickableAt(point) {
			t.Fatal("ClickableAt() = false, want true when the layer does not block")
		}
		if root.InputBlockedAt(point) {
			t.Fatal("InputBlockedAt() = true, want false when the layer does not block")
		}
	})

	t.Run("should_keep_a_click_inside_the_blocking_layer", func(t *testing.T) {
		var clicks int
		modal := element.Node{
			Rect:    element.Rect{X: 4, Y: 1, Width: 2, Height: 2},
			Ink:     element.Rect{X: 4, Y: 1, Width: 2, Height: 2},
			Element: element.Box{OnClick: func() { clicks++ }},
		}
		layer := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 4},
			Element:  blockingBox{block: true},
			Children: []element.Node{modal},
		}
		root.Children = []element.Node{lower, layer}
		if !root.ClickAt(element.Point{X: 4, Y: 1}) {
			t.Fatal("ClickAt() = false, want the modal handler to run")
		}
		if clicks != 1 {
			t.Fatalf("modal clicks = %d, want 1", clicks)
		}
	})
}
