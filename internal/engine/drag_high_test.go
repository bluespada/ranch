package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	input "github.com/bluespada/ranch/pkg/input"
)

func TestMovableElement(t *testing.T) {
	t.Run("should_move_and_clamp_inside_the_bounds", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		var got element.Point
		root := func(Frame) element.Element {
			return element.Movable{
				Child:  element.Text{Child: "box"},
				Pos:    element.Point{X: 0, Y: 0},
				Bounds: element.Rect{Width: 10, Height: 3},
				OnMove: func(p element.Point) { got = p },
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		engine.dispatch(press(1, 0), Hooks{})
		engine.dispatch(motion(4, 0), Hooks{})
		if got != (element.Point{X: 3, Y: 0}) {
			t.Fatalf("OnMove = %v, want {3 0}", got)
		}
		engine.dispatch(motion(11, 0), Hooks{})
		if got != (element.Point{X: 7, Y: 0}) {
			t.Fatalf("OnMove clamped = %v, want {7 0}", got)
		}
		engine.dispatch(release(11, 0), Hooks{})
	})

	t.Run("should_click_without_moving", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		clicks := 0
		root := func(Frame) element.Element {
			return element.Movable{
				Child:   element.Text{Child: "box"},
				OnClick: func() { clicks++ },
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		engine.dispatch(press(1, 0), Hooks{})
		engine.dispatch(release(1, 0), Hooks{})
		if clicks != 1 {
			t.Fatalf("clicks = %d, want 1", clicks)
		}
	})
}

func TestValueDrag(t *testing.T) {
	// valueRoot lays out a draggable card at x 0..3 and a drop zone at x 4..9.
	valueRoot := func(clicks, drops, drags, ends *int, gotItem *element.DragItem, gotIndex *int) func(Frame) element.Element {
		return func(Frame) element.Element {
			return element.Box{
				Style: element.BoxStyle{Flex: element.StyleFlexRow},
				Children: []element.Element{
					element.Draggable{
						Child: element.Text{Child: "card"},
						Item:  element.DragItem{Kind: "card", ID: "c1"},
						OnClick: func() {
							*clicks++
						},
						OnDrag: func(element.DragEvent) {
							*drags++
						},
						OnDragEnd: func(element.DragEvent) {
							*ends++
						},
					},
					element.DropZone{
						ID: "column",
						Accepts: func(item element.DragItem) bool {
							return item.Kind == "card"
						},
						Index: func(p element.Point, size element.Size) int {
							return p.X
						},
						OnDrop: func(item element.DragItem, at int) {
							*drops++
							*gotItem = item
							*gotIndex = at
						},
						Child: element.Box{
							Style:    element.BoxStyle{Width: 6, Height: 1},
							Children: []element.Element{element.Text{Child: "drop  "}},
						},
					},
				},
			}
		}
	}

	t.Run("should_run_OnClick_when_a_press_does_not_move", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		var clicks, drops, drags, ends, index int
		var item element.DragItem
		if err := engine.draw(valueRoot(&clicks, &drops, &drags, &ends, &item, &index)); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(press(1, 0), Hooks{})
		engine.dispatch(release(1, 0), Hooks{})

		if clicks != 1 || drags != 0 || ends != 0 || drops != 0 {
			t.Fatalf("callbacks = click %d drag %d end %d drop %d, want only a click", clicks, drags, ends, drops)
		}
	})

	t.Run("should_drop_the_item_with_the_zone_index_on_release", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		var clicks, drops, drags, ends, index int
		var item element.DragItem
		if err := engine.draw(valueRoot(&clicks, &drops, &drags, &ends, &item, &index)); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(press(1, 0), Hooks{})
		engine.dispatch(motion(7, 0), Hooks{})
		state := engine.dragState()
		if !state.Active || !state.HasTarget || state.TargetID != "column" || state.Index != 3 {
			t.Fatalf("dragState() = %+v, want active over column at index 3", state)
		}
		engine.dispatch(release(7, 0), Hooks{})

		if clicks != 0 || drags != 1 || ends != 1 || drops != 1 {
			t.Fatalf("callbacks = click %d drag %d end %d drop %d, want one drag, end and drop", clicks, drags, ends, drops)
		}
		if item != (element.DragItem{Kind: "card", ID: "c1"}) || index != 3 {
			t.Fatalf("drop = %v at %d, want card c1 at 3", item, index)
		}
		if state := engine.dragState(); state.Active || state.Pending || state.HasTarget {
			t.Fatalf("dragState() after release = %+v, want inactive", state)
		}
	})

	t.Run("should_skip_a_zone_that_does_not_accept_the_item", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		drops := 0
		root := func(Frame) element.Element {
			return element.Box{
				Style: element.BoxStyle{Flex: element.StyleFlexRow},
				Children: []element.Element{
					element.Draggable{Child: element.Text{Child: "card"}, Item: element.DragItem{Kind: "file", ID: "f1"}},
					element.DropZone{
						ID:      "column",
						Accepts: func(element.DragItem) bool { return false },
						OnDrop:  func(element.DragItem, int) { drops++ },
						Child: element.Box{
							Style:    element.BoxStyle{Width: 6, Height: 1},
							Children: []element.Element{element.Text{Child: "drop  "}},
						},
					},
				},
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		engine.dispatch(press(1, 0), Hooks{})
		engine.dispatch(motion(7, 0), Hooks{})
		if state := engine.dragState(); state.HasTarget {
			t.Fatalf("dragState() = %+v, want no target for a rejected item", state)
		}
		engine.dispatch(release(7, 0), Hooks{})
		if drops != 0 {
			t.Fatalf("drops = %d, want 0 for a rejected item", drops)
		}
	})

	t.Run("should_cancel_the_drag_on_escape_without_dropping", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		var clicks, drops, drags, ends, index int
		var item element.DragItem
		if err := engine.draw(valueRoot(&clicks, &drops, &drags, &ends, &item, &index)); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		engine.dispatch(press(1, 0), Hooks{})
		engine.dispatch(motion(7, 0), Hooks{})

		engine.dispatch(input.Key{Code: input.KeyEsc, Kind: input.KeyPress}, Hooks{})

		if state := engine.dragState(); state.Active || state.Pending || state.HasTarget {
			t.Fatalf("dragState() = %+v, want inactive after escape", state)
		}
		if drops != 0 || ends != 1 {
			t.Fatalf("drops = %d, ends = %d, want no drop and one end", drops, ends)
		}
	})
}
