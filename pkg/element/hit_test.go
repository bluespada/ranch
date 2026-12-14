package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestNodeHit(t *testing.T) {
	t.Run("should_report_child_when_the_point_lands_on_a_cell_it_painted", func(t *testing.T) {
		child := element.Node{
			Rect: element.Rect{X: 2, Y: 1, Width: 3, Height: 2},
			Ink:  element.Rect{X: 2, Y: 1, Width: 3, Height: 2},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:      element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Children: []element.Node{child},
		}

		got, found := root.Hit(element.Point{X: 3, Y: 2})

		if !found {
			t.Fatalf("Hit({3,2}) = not found, want the child")
		}
		want := element.Rect{X: 2, Y: 1, Width: 3, Height: 2}
		if got.Rect != want {
			t.Fatalf("Hit({3,2}).Rect = %v, want %v", got.Rect, want)
		}
	})

	t.Run("should_report_child_when_its_ink_fills_only_part_of_its_rect", func(t *testing.T) {
		child := element.Node{
			Rect: element.Rect{X: 2, Y: 1, Width: 8, Height: 2},
			Ink:  element.Rect{X: 3, Y: 1, Width: 2, Height: 1},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:      element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Children: []element.Node{child},
		}

		got, found := root.Hit(element.Point{X: 4, Y: 1})

		if !found {
			t.Fatalf("Hit({4,1}) = not found, want the child")
		}
		if got.Rect != child.Rect {
			t.Fatalf("Hit({4,1}).Rect = %v, want %v", got.Rect, child.Rect)
		}
	})

	t.Run("should_skip_child_when_the_point_misses_its_ink_but_not_its_rect", func(t *testing.T) {
		child := element.Node{
			Rect:    element.Rect{X: 2, Y: 1, Width: 8, Height: 2},
			Ink:     element.Rect{X: 3, Y: 1, Width: 2, Height: 1},
			Element: element.Text{Child: "ab"},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:      element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Element:  element.Box{},
			Children: []element.Node{child},
		}

		got, found := root.Hit(element.Point{X: 8, Y: 2})

		if !found {
			t.Fatalf("Hit({8,2}) = not found, want the root")
		}
		if _, isText := got.Element.(element.Text); isText {
			t.Fatalf("Hit({8,2}).Element = %T, want the root box", got.Element)
		}
	})

	t.Run("should_report_root_when_point_misses_children", func(t *testing.T) {
		child := element.Node{
			Rect: element.Rect{X: 2, Y: 1, Width: 3, Height: 2},
			Ink:  element.Rect{X: 2, Y: 1, Width: 3, Height: 2},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:      element.Rect{X: 0, Y: 4, Width: 10, Height: 1},
			Children: []element.Node{child},
		}

		got, found := root.Hit(element.Point{X: 9, Y: 4})

		if !found {
			t.Fatalf("Hit({9,4}) = not found, want the root")
		}
		if got.Rect != root.Rect {
			t.Fatalf("Hit({9,4}).Rect = %v, want %v", got.Rect, root.Rect)
		}
	})

	t.Run("should_report_not_found_when_the_cell_was_not_painted", func(t *testing.T) {
		root := element.Node{
			Rect: element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Ink:  element.Rect{X: 0, Y: 0, Width: 4, Height: 1},
		}

		_, found := root.Hit(element.Point{X: 1, Y: 1})

		if found {
			t.Fatalf("Hit({1,1}) = found, want not found")
		}
	})

	t.Run("should_report_not_found_when_nothing_was_painted", func(t *testing.T) {
		root := element.Node{Rect: element.Rect{X: 0, Y: 0, Width: 4, Height: 2}}

		_, found := root.Hit(element.Point{X: 1, Y: 1})

		if found {
			t.Fatalf("Hit({1,1}) = found, want not found")
		}
	})

	t.Run("should_report_not_found_when_point_is_outside", func(t *testing.T) {
		root := element.Node{
			Rect: element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Ink:  element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
		}

		_, found := root.Hit(element.Point{X: 4, Y: 0})

		if found {
			t.Fatalf("Hit({4,0}) = found, want not found")
		}
	})

	t.Run("should_report_last_painted_child_when_children_overlap", func(t *testing.T) {
		below := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Ink:     element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Element: element.Text{Child: "below"},
		}
		above := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Ink:     element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Element: element.Text{Child: "above"},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Ink:      element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Children: []element.Node{below, above},
		}

		got, found := root.Hit(element.Point{X: 1, Y: 1})

		if !found {
			t.Fatalf("Hit({1,1}) = not found, want a child")
		}
		painted, isText := got.Element.(element.Text)
		if !isText {
			t.Fatalf("Hit({1,1}).Element = %T, want element.Text", got.Element)
		}
		if painted.Child != "above" {
			t.Fatalf("Hit({1,1}).Element text = %q, want %q", painted.Child, "above")
		}
	})
}
