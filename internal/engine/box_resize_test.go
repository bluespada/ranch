package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func boxResizeRoot(deltas *[]element.Size, selected *string) func(Frame) element.Element {
	return func(Frame) element.Element {
		return element.Box{
			Style: element.BoxStyle{
				Width:  12,
				Height: 3,
				Border: element.BorderOutline{},
			},
			OnResize: func(delta element.Size) {
				*deltas = append(*deltas, delta)
			},
			OnSelect: func(text string) {
				*selected = text
			},
		}
	}
}

func TestMouseBoxResize(t *testing.T) {
	t.Run("should_report_the_width_delta_when_the_right_edge_drags", func(t *testing.T) {
		var out strings.Builder
		var deltas []element.Size
		var selected string
		engine := selectionEngine(&out, Config{})
		drawErr := engine.draw(boxResizeRoot(&deltas, &selected))

		engine.dispatch(press(11, 1), Hooks{})
		engine.dispatch(motion(9, 1), Hooks{})
		engine.dispatch(release(9, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		want := element.Size{Width: -2}
		if len(deltas) != 1 || deltas[0] != want {
			t.Fatalf("deltas = %v, want [%v]", deltas, want)
		}
		if selected != "" {
			t.Fatalf("selection = %q, want no selection during a resize", selected)
		}
	})

	t.Run("should_report_the_height_delta_when_the_bottom_edge_drags", func(t *testing.T) {
		var out strings.Builder
		var deltas []element.Size
		var selected string
		engine := selectionEngine(&out, Config{})
		drawErr := engine.draw(boxResizeRoot(&deltas, &selected))

		engine.dispatch(press(5, 2), Hooks{})
		engine.dispatch(motion(5, 1), Hooks{})
		engine.dispatch(release(5, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		want := element.Size{Height: -1}
		if len(deltas) != 1 || deltas[0] != want {
			t.Fatalf("deltas = %v, want [%v]", deltas, want)
		}
	})

	t.Run("should_report_both_deltas_when_a_corner_drags", func(t *testing.T) {
		var out strings.Builder
		var deltas []element.Size
		var selected string
		engine := selectionEngine(&out, Config{})
		drawErr := engine.draw(boxResizeRoot(&deltas, &selected))

		engine.dispatch(press(11, 2), Hooks{})
		engine.dispatch(motion(10, 1), Hooks{})
		engine.dispatch(release(10, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		want := element.Size{Width: -1, Height: -1}
		if len(deltas) != 1 || deltas[0] != want {
			t.Fatalf("deltas = %v, want [%v]", deltas, want)
		}
	})

	t.Run("should_reverse_the_delta_when_the_left_or_top_edge_drags", func(t *testing.T) {
		var out strings.Builder
		var deltas []element.Size
		engine := selectionEngine(&out, Config{})
		drawErr := engine.draw(func(Frame) element.Element {
			return element.Box{
				Style: element.BoxStyle{
					Width:  12,
					Height: 3,
					Border: element.BorderOutline{},
				},
				Resize: element.ResizeLeft | element.ResizeTop,
				OnResize: func(delta element.Size) {
					deltas = append(deltas, delta)
				},
			}
		})

		engine.dispatch(press(0, 0), Hooks{})
		engine.dispatch(motion(1, 1), Hooks{})
		engine.dispatch(release(1, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		want := element.Size{Width: -1, Height: -1}
		if len(deltas) != 1 || deltas[0] != want {
			t.Fatalf("deltas = %v, want [%v]", deltas, want)
		}
	})

	t.Run("should_stop_reporting_after_the_release", func(t *testing.T) {
		var out strings.Builder
		var deltas []element.Size
		var selected string
		engine := selectionEngine(&out, Config{})
		drawErr := engine.draw(boxResizeRoot(&deltas, &selected))

		engine.dispatch(press(11, 1), Hooks{})
		engine.dispatch(release(11, 1), Hooks{})
		engine.dispatch(motion(9, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if len(deltas) != 0 {
			t.Fatalf("deltas = %v, want none after release", deltas)
		}
	})

	t.Run("should_keep_click_behavior_outside_an_edge", func(t *testing.T) {
		var out strings.Builder
		var deltas []element.Size
		var selected string
		engine := selectionEngine(&out, Config{})
		clicks := 0
		drawErr := engine.draw(func(Frame) element.Element {
			return element.Box{
				Style: element.BoxStyle{
					Width:  12,
					Height: 3,
					Border: element.BorderOutline{},
				},
				OnResize: func(delta element.Size) { deltas = append(deltas, delta) },
				OnClick:  func() { clicks++ },
				OnSelect: func(string) { selected = "selected" },
			}
		})

		engine.dispatch(press(5, 1), Hooks{})
		engine.dispatch(release(5, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if clicks != 1 {
			t.Fatalf("clicks = %d, want 1", clicks)
		}
		if len(deltas) != 0 {
			t.Fatalf("deltas = %v, want none", deltas)
		}
		if selected != "" {
			t.Fatalf("selection = %q, want none", selected)
		}
	})
}
