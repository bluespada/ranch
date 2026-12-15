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
