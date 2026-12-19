package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestNodeScrollBarAt(t *testing.T) {
	view := element.ScrollView{
		Style: element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarThin},
		Child: columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
	}
	node := element.Node{
		Element: view,
		Rect:    element.Rect{Width: 4, Height: 5},
		Ink:     element.Rect{X: 3, Width: 1, Height: 5},
	}

	t.Run("should_drag_the_scrollbar_column_and_report_each_fraction", func(t *testing.T) {
		drag, command, ok := node.ScrollBarAt(element.Point{X: 3, Y: 0})
		if !ok {
			t.Fatalf("ScrollBarAt({3,0}) = false, want the scrollbar drag")
		}
		if !command.UseFraction || command.Fraction != 0 {
			t.Fatalf("command = %+v, want a fraction command at 0", command)
		}
		moved := drag(element.Point{X: 3, Y: 4})
		if !moved.UseFraction || moved.Fraction != 1 {
			t.Fatalf("drag command = %+v, want fraction 1 at the bottom row", moved)
		}
	})

	t.Run("should_clamp_the_drag_point_to_the_bar", func(t *testing.T) {
		drag, _, ok := node.ScrollBarAt(element.Point{X: 3, Y: 2})
		if !ok {
			t.Fatalf("ScrollBarAt({3,2}) = false, want the scrollbar drag")
		}
		if got := drag(element.Point{X: 3, Y: -50}).Fraction; got != 0 {
			t.Fatalf("drag above the bar fraction = %v, want 0", got)
		}
		if got := drag(element.Point{X: 3, Y: 500}).Fraction; got != 1 {
			t.Fatalf("drag below the bar fraction = %v, want 1", got)
		}
	})

	t.Run("should_ignore_the_content_column", func(t *testing.T) {
		if _, _, ok := node.ScrollBarAt(element.Point{X: 1, Y: 2}); ok {
			t.Fatalf("ScrollBarAt({1,2}) = true, want false on content")
		}
	})

	t.Run("should_ignore_a_bar_whose_content_fits", func(t *testing.T) {
		short := element.ScrollView{
			Style: element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarThin},
			Child: columnOf("a", "b", "c"),
		}
		shortNode := element.Node{
			Element: short,
			Rect:    element.Rect{Width: 4, Height: 5},
			Ink:     element.Rect{X: 3, Width: 1, Height: 5},
		}
		if _, _, ok := shortNode.ScrollBarAt(element.Point{X: 3, Y: 0}); ok {
			t.Fatalf("ScrollBarAt({3,0}) = true, want false when the content fits")
		}
	})

	t.Run("should_ignore_a_bar_that_is_not_drawn", func(t *testing.T) {
		plain := element.ScrollView{
			Style: element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarNone},
			Child: columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}
		plainNode := element.Node{
			Element: plain,
			Rect:    element.Rect{Width: 4, Height: 5},
			Ink:     element.Rect{X: 3, Width: 1, Height: 5},
		}
		if _, _, ok := plainNode.ScrollBarAt(element.Point{X: 3, Y: 0}); ok {
			t.Fatalf("ScrollBarAt({3,0}) = true, want false without a bar style")
		}
	})

	t.Run("should_ignore_a_point_outside_the_ink", func(t *testing.T) {
		// ScrollBarAt matches on Ink, unlike ScrollAt: the bar column only
		// answers where the bar was painted.
		noInk := element.Node{
			Element: view,
			Rect:    element.Rect{Width: 4, Height: 5},
		}
		if _, _, ok := noInk.ScrollBarAt(element.Point{X: 3, Y: 0}); ok {
			t.Fatalf("ScrollBarAt({3,0}) = true, want false without ink")
		}
	})

	t.Run("should_find_the_bar_through_a_parent", func(t *testing.T) {
		root := element.Node{
			Rect:     element.Rect{Width: 10, Height: 5},
			Ink:      element.Rect{Width: 10, Height: 5},
			Children: []element.Node{node},
		}
		drag, command, ok := root.ScrollBarAt(element.Point{X: 3, Y: 0})
		if !ok || drag == nil {
			t.Fatalf("ScrollBarAt = %v, %v, want the nested bar drag", command, ok)
		}
		if len(command.Path) != 1 || command.Path[0] != 0 {
			t.Fatalf("command path = %v, want [0]", command.Path)
		}
	})
}
