package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
)

// keyBox is a test KeyHandler element.
type keyBox struct {
	id   string
	seen *[]string
}

func (k keyBox) Measure(element.Constraints) element.Size {
	return element.Size{Width: len(k.id), Height: 1}
}

func (k keyBox) Paint(p *element.Painter) {}

func (k keyBox) OnKey(key input.Key) bool {
	if k.seen != nil {
		*k.seen = append(*k.seen, k.id)
	}
	return true
}

func keyNode(id string, seen *[]string, children ...element.Node) element.Node {
	return element.Node{
		Rect:     element.Rect{Width: 10, Height: 5},
		Ink:      element.Rect{Width: 10, Height: 5},
		Element:  keyBox{id: id, seen: seen},
		Children: children,
	}
}

func TestNodePressAt(t *testing.T) {
	t.Run("should_run_the_deepest_press_handler", func(t *testing.T) {
		var parentPresses, childPresses int
		child := element.Node{
			Rect:    element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Ink:     element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Element: element.Text{Child: "c", OnPress: func() { childPresses++ }},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:      element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Element:  element.Box{OnPress: func() { parentPresses++ }},
			Children: []element.Node{child},
		}

		if !root.PressAt(element.Point{X: 2, Y: 1}) {
			t.Fatalf("PressAt = false, want the child handler")
		}
		if childPresses != 1 || parentPresses != 0 {
			t.Fatalf("child = %d parent = %d, want the child only", childPresses, parentPresses)
		}
	})

	t.Run("should_bubble_to_the_parent_press_handler", func(t *testing.T) {
		var presses int
		child := element.Node{
			Rect:    element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Ink:     element.Rect{X: 1, Y: 1, Width: 3, Height: 1},
			Element: element.Text{Child: "c"},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:      element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Element:  element.Box{OnPress: func() { presses++ }},
			Children: []element.Node{child},
		}

		if !root.PressAt(element.Point{X: 2, Y: 1}) || presses != 1 {
			t.Fatalf("PressAt presses = %d, want the parent handler to run", presses)
		}
	})

	t.Run("should_report_false_outside_the_ink", func(t *testing.T) {
		var presses int
		root := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:     element.Rect{X: 0, Y: 0, Width: 2, Height: 1},
			Element: element.Box{OnPress: func() { presses++ }},
		}
		if root.PressAt(element.Point{X: 9, Y: 4}) || presses != 0 {
			t.Fatalf("PressAt outside ink ran presses = %d, want none", presses)
		}
	})

	t.Run("should_report_the_press_handler_without_running_it", func(t *testing.T) {
		handler, ok := element.PressHandler(element.Node{
			Element: element.Box{OnPress: func() {}},
		})
		if !ok || handler == nil {
			t.Fatalf("PressHandler ok = %v handler nil = %v, want a handler", ok, handler == nil)
		}
		if _, ok := element.PressHandler(element.Node{Element: element.Box{}}); ok {
			t.Fatalf("PressHandler with no OnPress = true, want false")
		}
	})
}

func TestNodeOnKey(t *testing.T) {
	key := input.Key{Code: input.KeyEnter}

	t.Run("should_dispatch_to_the_deepest_last_handler", func(t *testing.T) {
		var seen []string
		root := keyNode("root", &seen, keyNode("child", &seen))
		if !root.OnKey(key) {
			t.Fatalf("OnKey = false, want a handler to run")
		}
		if len(seen) != 1 || seen[0] != "child" {
			t.Fatalf("seen = %v, want only the deepest child", seen)
		}
	})

	t.Run("should_report_the_key_handler_of_a_node", func(t *testing.T) {
		handler, ok := element.KeyHandlerOf(element.Node{Element: keyBox{id: "x"}})
		if !ok || handler == nil {
			t.Fatalf("KeyHandlerOf = %v, %v, want a handler", handler, ok)
		}
		if _, ok := element.KeyHandlerOf(element.Node{Element: element.Box{}}); ok {
			t.Fatalf("KeyHandlerOf without a handler = true, want false")
		}
	})

	t.Run("should_fall_through_when_nothing_handles_keys", func(t *testing.T) {
		root := element.Node{
			Rect:     element.Rect{Width: 4, Height: 2},
			Element:  element.Box{},
			Children: []element.Node{{Element: element.Text{Child: "x"}}},
		}
		if root.OnKey(key) {
			t.Fatalf("OnKey = true, want false with no key handlers")
		}
	})

	t.Run("should_not_reach_nodes_below_a_blocker", func(t *testing.T) {
		var seen []string
		lower := keyNode("lower", &seen)
		blocker := element.Node{
			Rect:    element.Rect{Width: 10, Height: 5},
			Element: blockingBox{block: true},
		}
		root := element.Node{
			Rect:     element.Rect{Width: 10, Height: 5},
			Ink:      element.Rect{Width: 10, Height: 5},
			Children: []element.Node{lower, blocker},
		}
		// The blocker is not a key handler, so OnKey reports false and the
		// lower handler never sees the key.
		if root.OnKey(key) {
			t.Fatalf("OnKey = true past a blocker, want false")
		}
		if len(seen) != 0 {
			t.Fatalf("seen = %v, want the lower handler shielded", seen)
		}
	})

	t.Run("should_reach_a_handler_inside_the_blocking_layer", func(t *testing.T) {
		var seen []string
		modal := keyNode("modal", &seen)
		layer := element.Node{
			Rect:     element.Rect{Width: 10, Height: 5},
			Element:  blockingBox{block: true},
			Children: []element.Node{modal},
		}
		root := element.Node{
			Rect:     element.Rect{Width: 10, Height: 5},
			Ink:      element.Rect{Width: 10, Height: 5},
			Children: []element.Node{layer},
		}
		if !root.OnKey(key) || len(seen) != 1 || seen[0] != "modal" {
			t.Fatalf("OnKey seen = %v, want the modal handler inside the layer", seen)
		}
	})
}
