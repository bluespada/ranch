package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestNodeCapabilityHelpers(t *testing.T) {
	t.Run("click handler reports the_box_handler", func(t *testing.T) {
		handler, ok := element.ClickHandler(element.Node{
			Element: element.Box{OnClick: func() {}},
		})
		if !ok || handler == nil {
			t.Fatalf("ClickHandler ok = %v nil = %v, want a handler", ok, handler == nil)
		}
		if _, ok := element.ClickHandler(element.Node{Element: element.Box{}}); ok {
			t.Fatalf("ClickHandler with no OnClick = true, want false")
		}
		if _, ok := element.ClickHandler(element.Node{Element: element.Text{Child: "x"}}); ok {
			t.Fatalf("ClickHandler on a bare Text = true, want false")
		}
	})

	t.Run("node click runs its own handler", func(t *testing.T) {
		clicks := 0
		node := element.Node{Element: element.Box{OnClick: func() { clicks++ }}}
		if !node.Click() || clicks != 1 {
			t.Fatalf("Click() clicks = %d, want 1", clicks)
		}
		plain := element.Node{Element: element.Box{}}
		if plain.Click() {
			t.Fatalf("Click() on a handler-less node = true, want false")
		}
	})

	t.Run("clickable_at_matches_click_at_without_running", func(t *testing.T) {
		clicks := 0
		root := element.Node{
			Rect:    element.Rect{Width: 4, Height: 2},
			Ink:     element.Rect{Width: 4, Height: 2},
			Element: element.Box{OnClick: func() { clicks++ }},
		}
		if !root.ClickableAt(element.Point{X: 1, Y: 1}) {
			t.Fatalf("ClickableAt = false, want true inside the ink")
		}
		if clicks != 0 {
			t.Fatalf("ClickableAt ran the handler %d times, want none", clicks)
		}
		if root.ClickableAt(element.Point{X: 9, Y: 9}) {
			t.Fatalf("ClickableAt outside = true, want false")
		}
	})

	t.Run("select handler reports the box handler", func(t *testing.T) {
		handler, ok := element.SelectHandler(element.Node{
			Element: element.Box{OnSelect: func(string) {}},
		})
		if !ok || handler == nil {
			t.Fatalf("SelectHandler ok = %v nil = %v, want a handler", ok, handler == nil)
		}
		if _, ok := element.SelectHandler(element.Node{Element: element.Box{}}); ok {
			t.Fatalf("SelectHandler with no OnSelect = true, want false")
		}
	})

	t.Run("select rect is the deepest selectable node", func(t *testing.T) {
		child := element.Node{
			Rect:    element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Ink:     element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Element: element.Text{Child: "abc", OnSelect: func(string) {}},
		}
		root := element.Node{
			Rect:     element.Rect{Width: 10, Height: 5},
			Ink:      element.Rect{Width: 10, Height: 5},
			Element:  element.Box{OnSelect: func(string) {}},
			Children: []element.Node{child},
		}
		rect, ok := root.SelectRectAt(element.Point{X: 2, Y: 1})
		if !ok || rect != child.Rect {
			t.Fatalf("SelectRectAt = %v, %v, want the child rect", rect, ok)
		}
		if _, ok := root.SelectRectAt(element.Point{X: 9, Y: 9}); ok {
			t.Fatalf("SelectRectAt outside = true, want false")
		}
	})
}
