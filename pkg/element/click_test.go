package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestNodeClickAt(t *testing.T) {
	t.Run("should_run_child_handler_when_child_is_clickable", func(t *testing.T) {
		var parentClicks, childClicks int
		child := element.Node{
			Rect:    element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Ink:     element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Element: element.Text{Child: "child", OnClick: func() { childClicks++ }},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:      element.Rect{X: 0, Y: 0, Width: 10, Height: 1},
			Element:  element.Box{OnClick: func() { parentClicks++ }},
			Children: []element.Node{child},
		}

		ran := root.ClickAt(element.Point{X: 2, Y: 1})

		if !ran {
			t.Fatalf("ClickAt({2,1}) = false, want the child handler to run")
		}
		if childClicks != 1 {
			t.Fatalf("child clicks = %d, want 1", childClicks)
		}
		if parentClicks != 0 {
			t.Fatalf("parent clicks = %d, want 0", parentClicks)
		}
	})

	t.Run("should_bubble_to_parent_when_child_has_no_handler", func(t *testing.T) {
		var parentClicks int
		child := element.Node{
			Rect:    element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Ink:     element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Element: element.Text{Child: "plain"},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:      element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Element:  element.Box{OnClick: func() { parentClicks++ }},
			Children: []element.Node{child},
		}

		ran := root.ClickAt(element.Point{X: 2, Y: 1})

		if !ran {
			t.Fatalf("ClickAt({2,1}) = false, want the parent handler to run")
		}
		if parentClicks != 1 {
			t.Fatalf("parent clicks = %d, want 1", parentClicks)
		}
	})

	t.Run("should_not_run_a_handler_when_the_cell_was_not_painted", func(t *testing.T) {
		var childClicks, parentClicks int
		child := element.Node{
			Rect:    element.Rect{X: 1, Y: 1, Width: 8, Height: 1},
			Ink:     element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Element: element.Text{Child: "abc", OnClick: func() { childClicks++ }},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:      element.Rect{X: 0, Y: 0, Width: 10, Height: 1},
			Element:  element.Box{OnClick: func() { parentClicks++ }},
			Children: []element.Node{child},
		}

		ran := root.ClickAt(element.Point{X: 6, Y: 1})

		if ran {
			t.Fatalf("ClickAt({6,1}) = true, want no handler")
		}
		if childClicks != 0 {
			t.Fatalf("child clicks = %d, want 0", childClicks)
		}
		if parentClicks != 0 {
			t.Fatalf("parent clicks = %d, want 0", parentClicks)
		}
	})

	t.Run("should_not_run_a_handler_when_the_parent_only_covers_the_point_by_rect", func(t *testing.T) {
		var clicks int
		root := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:     element.Rect{X: 0, Y: 0, Width: 10, Height: 1},
			Element: element.Box{OnClick: func() { clicks++ }},
		}

		ran := root.ClickAt(element.Point{X: 4, Y: 3})

		if ran {
			t.Fatalf("ClickAt({4,3}) = true, want no handler")
		}
		if clicks != 0 {
			t.Fatalf("clicks = %d, want 0", clicks)
		}
	})

	t.Run("should_descend_through_a_parent_that_painted_nothing", func(t *testing.T) {
		var clicks int
		leaf := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 4, Height: 1},
			Ink:     element.Rect{X: 0, Y: 0, Width: 4, Height: 1},
			Element: element.Text{Child: "abcd", OnClick: func() { clicks++ }},
		}
		parent := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 8, Height: 2},
			Element:  element.Box{},
			Children: []element.Node{leaf},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 8, Height: 2},
			Ink:      element.Rect{X: 0, Y: 0, Width: 8, Height: 2},
			Element:  element.Box{},
			Children: []element.Node{parent},
		}

		if !root.ClickAt(element.Point{X: 1, Y: 0}) {
			t.Fatalf("ClickAt({1,0}) = false, want the leaf handler to run")
		}
		if clicks != 1 {
			t.Fatalf("clicks = %d, want 1", clicks)
		}
	})

	t.Run("should_report_not_handled_when_point_is_outside", func(t *testing.T) {
		var clicks int
		root := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Ink:     element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Element: element.Box{OnClick: func() { clicks++ }},
		}

		ran := root.ClickAt(element.Point{X: 9, Y: 9})

		if ran {
			t.Fatalf("ClickAt({9,9}) = true, want false")
		}
		if clicks != 0 {
			t.Fatalf("clicks = %d, want 0", clicks)
		}
	})
}
