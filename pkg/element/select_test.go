package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestNodeSelectAt(t *testing.T) {
	t.Run("should_run_the_child_handler_with_the_selection_text_when_the_child_is_selectable", func(t *testing.T) {
		var parentText, childText string
		child := element.Node{
			Rect:    element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Ink:     element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Element: element.Text{Child: "child", OnSelect: func(text string) { childText = text }},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:      element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Element:  element.Box{OnSelect: func(text string) { parentText = text }},
			Children: []element.Node{child},
		}

		ran := root.SelectAt(element.Point{X: 2, Y: 1}, "selected")

		if !ran {
			t.Fatalf("SelectAt({2,1}) = false, want the child handler to run")
		}
		if childText != "selected" {
			t.Fatalf("child selection = %q, want %q", childText, "selected")
		}
		if parentText != "" {
			t.Fatalf("parent selection = %q, want no parent call", parentText)
		}
	})

	t.Run("should_bubble_to_parent_when_child_has_no_handler", func(t *testing.T) {
		var parentText string
		child := element.Node{
			Rect:    element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Ink:     element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Element: element.Text{Child: "plain"},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:      element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Element:  element.Box{OnSelect: func(text string) { parentText = text }},
			Children: []element.Node{child},
		}

		ran := root.SelectAt(element.Point{X: 2, Y: 1}, "selected")

		if !ran {
			t.Fatalf("SelectAt({2,1}) = false, want the parent handler to run")
		}
		if parentText != "selected" {
			t.Fatalf("parent selection = %q, want %q", parentText, "selected")
		}
	})

	t.Run("should_not_run_a_handler_when_the_cell_was_not_painted", func(t *testing.T) {
		var childText, parentText string
		child := element.Node{
			Rect:    element.Rect{X: 1, Y: 1, Width: 8, Height: 1},
			Ink:     element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Element: element.Text{Child: "abc", OnSelect: func(text string) { childText = text }},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:      element.Rect{X: 0, Y: 0, Width: 10, Height: 1},
			Element:  element.Box{OnSelect: func(text string) { parentText = text }},
			Children: []element.Node{child},
		}

		ran := root.SelectAt(element.Point{X: 6, Y: 1}, "selected")

		if ran {
			t.Fatalf("SelectAt({6,1}) = true, want no handler")
		}
		if childText != "" {
			t.Fatalf("child selection = %q, want no child call", childText)
		}
		if parentText != "" {
			t.Fatalf("parent selection = %q, want no parent call", parentText)
		}
	})

	t.Run("should_not_run_a_handler_when_point_is_outside", func(t *testing.T) {
		var selected string
		root := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Ink:     element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Element: element.Box{OnSelect: func(text string) { selected = text }},
		}

		ran := root.SelectAt(element.Point{X: 9, Y: 9}, "selected")

		if ran {
			t.Fatalf("SelectAt({9,9}) = true, want false")
		}
		if selected != "" {
			t.Fatalf("selection = %q, want no call", selected)
		}
	})
}
