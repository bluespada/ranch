package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestNodeCapabilityAt(t *testing.T) {
	child := element.Node{
		Rect:    element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
		Ink:     element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
		Element: element.Text{Child: "abc"},
	}
	parent := element.Node{
		Rect:     element.Rect{X: 0, Y: 0, Width: 6, Height: 3},
		Ink:      element.Rect{X: 0, Y: 0, Width: 6, Height: 3},
		Element:  element.Box{OnSelect: func(string) {}, OnClick: func() {}},
		Children: []element.Node{child},
	}
	plain := element.Node{
		Rect:    element.Rect{X: 0, Y: 0, Width: 6, Height: 3},
		Ink:     element.Rect{X: 0, Y: 0, Width: 6, Height: 3},
		Element: element.Box{},
	}

	t.Run("should_report_selection_and_click_when_a_parent_handles_them", func(t *testing.T) {
		point := element.Point{X: 2, Y: 1}
		if !parent.SelectableAt(point) {
			t.Fatalf("SelectableAt({2,1}) = false, want true through the parent")
		}
		if !parent.ClickableAt(point) {
			t.Fatalf("ClickableAt({2,1}) = false, want true through the parent")
		}
	})

	t.Run("should_report_false_on_an_unpainted_cell", func(t *testing.T) {
		point := element.Point{X: 10, Y: 10}
		if parent.SelectableAt(point) {
			t.Fatalf("SelectableAt({10,10}) = true, want false")
		}
		if parent.ClickableAt(point) {
			t.Fatalf("ClickableAt({10,10}) = true, want false")
		}
	})

	t.Run("should_report_false_when_no_node_handles_the_gesture", func(t *testing.T) {
		point := element.Point{X: 2, Y: 1}
		if plain.SelectableAt(point) {
			t.Fatalf("SelectableAt({2,1}) = true, want false")
		}
		if plain.ClickableAt(point) {
			t.Fatalf("ClickableAt({2,1}) = true, want false")
		}
	})

	t.Run("should_select_and_click_through_a_transparent_parent", func(t *testing.T) {
		var selected string
		var clicks int
		transparent := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 6, Height: 3},
			Element: element.Box{OnSelect: func(text string) { selected = text }, OnClick: func() { clicks++ }},
			Children: []element.Node{{
				Rect:    element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
				Ink:     element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
				Element: element.Text{Child: "abc"},
			}},
		}
		point := element.Point{X: 2, Y: 1}
		if !transparent.SelectableAt(point) {
			t.Fatalf("SelectableAt({2,1}) = false, want true through a transparent parent")
		}
		if !transparent.ClickableAt(point) {
			t.Fatalf("ClickableAt({2,1}) = false, want true through a transparent parent")
		}
		if !transparent.SelectAt(point, "selected") || selected != "selected" {
			t.Fatalf("SelectAt({2,1}) selected = %q, want %q", selected, "selected")
		}
		if !transparent.ClickAt(point) || clicks != 1 {
			t.Fatalf("ClickAt({2,1}) clicks = %d, want 1", clicks)
		}
	})
}
