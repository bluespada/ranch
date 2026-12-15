package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestScrollViewWheel(t *testing.T) {
	t.Run("should_route_the_wheel_to_the_scroll_view_under_the_pointer", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		var deltas []int
		root := func(Frame) element.Element {
			return element.ScrollView{
				Style: element.ScrollStyle{Width: 10, Height: 3},
				Child: column("a", "b", "c", "d", "e"),
				OnScroll: func(delta int) {
					deltas = append(deltas, delta)
				},
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		engine.dispatch(input.Mouse{Kind: input.MouseWheel, Button: input.ButtonWheelUp, X: 1, Y: 1}, Hooks{})
		engine.dispatch(input.Mouse{Kind: input.MouseWheel, Button: input.ButtonWheelDown, X: 1, Y: 1}, Hooks{})

		if len(deltas) != 2 || deltas[0] != -1 || deltas[1] != 1 {
			t.Fatalf("deltas = %v, want [-1 1]", deltas)
		}
		if engine.scrollOffset != 0 {
			t.Fatalf("scrollOffset = %d, want 0 when the scroll view handled the wheel", engine.scrollOffset)
		}
	})

	t.Run("should_scroll_the_alternate_screen_when_no_scroll_view_is_under_the_pointer", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		if err := engine.draw(tenRowFrame); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		engine.dispatch(input.Mouse{Kind: input.MouseWheel, Button: input.ButtonWheelUp, X: 1, Y: 1}, Hooks{})

		if engine.scrollOffset != 1 {
			t.Fatalf("scrollOffset = %d, want 1", engine.scrollOffset)
		}
	})
}

func TestScrollViewScrollBarDrag(t *testing.T) {
	scrollRoot := func(got *[]float64) func(Frame) element.Element {
		return func(Frame) element.Element {
			return element.ScrollView{
				Style:      element.ScrollStyle{Width: 10, Height: 3, ScrollBar: element.ScrollBarThin},
				Child:      column("a", "b", "c", "d", "e", "f"),
				OnScrollTo: func(fraction float64) { *got = append(*got, fraction) },
			}
		}
	}

	t.Run("should_click_the_scrollbar_without_selecting_text", func(t *testing.T) {
		var out strings.Builder
		var got []float64
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		root := scrollRoot(&got)
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		engine.dispatch(press(9, 1), Hooks{})
		engine.dispatch(release(9, 1), Hooks{})

		if len(got) != 1 || got[0] != 0.5 {
			t.Fatalf("fractions = %v, want [0.5]", got)
		}
		if selected := engine.SelectedText(); selected != "" {
			t.Fatalf("SelectedText() = %q, want no selection", selected)
		}
	})

	t.Run("should_drag_the_scrollbar_without_selecting_text", func(t *testing.T) {
		var out strings.Builder
		var got []float64
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		root := scrollRoot(&got)
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		engine.dispatch(press(9, 0), Hooks{})
		engine.dispatch(motion(9, 1), Hooks{})
		engine.dispatch(motion(9, 2), Hooks{})
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		if got := engine.front.Cell(0, 0).Style.Attrs; got != 0 {
			t.Fatalf("cell(0,0) attrs = %v, want none during a scrollbar drag", got)
		}
		engine.dispatch(release(9, 2), Hooks{})

		if len(got) != 2 || got[0] != 0.5 || got[1] != 1 {
			t.Fatalf("fractions = %v, want [0.5 1]", got)
		}
		if selected := engine.SelectedText(); selected != "" {
			t.Fatalf("SelectedText() = %q, want no selection", selected)
		}
	})
}
