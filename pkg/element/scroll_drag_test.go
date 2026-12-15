package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestNodeScrollBarAt(t *testing.T) {
	var got []float64
	view := element.ScrollView{
		Style:      element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarThin},
		Child:      columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		OnScrollTo: func(fraction float64) { got = append(got, fraction) },
	}
	node := element.Node{
		Element: view,
		Rect:    element.Rect{Width: 4, Height: 5},
		Ink:     element.Rect{X: 3, Width: 1, Height: 5},
	}

	t.Run("should_drag_the_scrollbar_column_and_report_each_fraction", func(t *testing.T) {
		drag, ok := node.ScrollBarAt(element.Point{X: 3, Y: 0})
		if !ok {
			t.Fatalf("ScrollBarAt({3,0}) = false, want the scrollbar drag")
		}
		drag(element.Point{X: 3, Y: 4})
		if len(got) != 1 || got[0] != 1 {
			t.Fatalf("fractions = %v, want [1]", got)
		}
	})

	t.Run("should_ignore_the_content_column", func(t *testing.T) {
		if _, ok := node.ScrollBarAt(element.Point{X: 1, Y: 2}); ok {
			t.Fatalf("ScrollBarAt({1,2}) = true, want false on content")
		}
	})

	t.Run("should_ignore_a_bar_whose_content_fits", func(t *testing.T) {
		short := element.ScrollView{
			Style:      element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarThin},
			Child:      columnOf("a", "b", "c"),
			OnScrollTo: func(float64) {},
		}
		shortNode := element.Node{
			Element: short,
			Rect:    element.Rect{Width: 4, Height: 5},
			Ink:     element.Rect{X: 3, Width: 1, Height: 5},
		}
		if _, ok := shortNode.ScrollBarAt(element.Point{X: 3, Y: 0}); ok {
			t.Fatalf("ScrollBarAt({3,0}) = true, want false when the content fits")
		}
	})

	t.Run("should_ignore_a_bar_without_a_handler", func(t *testing.T) {
		plain := element.ScrollView{
			Style: element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarThin},
			Child: columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}
		plainNode := element.Node{
			Element: plain,
			Rect:    element.Rect{Width: 4, Height: 5},
			Ink:     element.Rect{X: 3, Width: 1, Height: 5},
		}
		if _, ok := plainNode.ScrollBarAt(element.Point{X: 3, Y: 0}); ok {
			t.Fatalf("ScrollBarAt({3,0}) = true, want false without OnScrollTo")
		}
	})
}
