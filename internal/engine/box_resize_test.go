package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func boxResizeRoot(sizes *[]element.Size, selected *string) func(Frame) element.Element {
	return func(Frame) element.Element {
		return element.Box{
			Style: element.BoxStyle{
				Width:  12,
				Height: 3,
				Border: element.BorderOutline{},
			},
			Resize:   element.ResizeBoth,
			OnResize: func(size element.Size) { *sizes = append(*sizes, size) },
			OnSelect: func(text string) { *selected = text },
		}
	}
}

func TestMouseBoxResize(t *testing.T) {
	t.Run("reports the resolved width when the right edge drags", func(t *testing.T) {
		var out strings.Builder
		var sizes []element.Size
		var selected string
		eng := selectionEngine(&out, Config{})
		drawErr := eng.draw(boxResizeRoot(&sizes, &selected))

		eng.dispatch(press(11, 1), Hooks{})
		eng.dispatch(motion(9, 1), Hooks{})
		eng.dispatch(release(9, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		want := element.Size{Width: 10, Height: 3}
		if len(sizes) != 1 || sizes[0] != want {
			t.Fatalf("sizes = %v, want [%v]", sizes, want)
		}
		if selected != "" {
			t.Fatalf("selection = %q, want no selection during a resize", selected)
		}
	})

	t.Run("reports the resolved height when the bottom edge drags", func(t *testing.T) {
		var out strings.Builder
		var sizes []element.Size
		var selected string
		eng := selectionEngine(&out, Config{})
		drawErr := eng.draw(boxResizeRoot(&sizes, &selected))

		eng.dispatch(press(5, 2), Hooks{})
		eng.dispatch(motion(5, 1), Hooks{})
		eng.dispatch(release(5, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		want := element.Size{Width: 12, Height: 2}
		if len(sizes) != 1 || sizes[0] != want {
			t.Fatalf("sizes = %v, want [%v]", sizes, want)
		}
	})

	t.Run("reports both dimensions when a corner drags", func(t *testing.T) {
		var out strings.Builder
		var sizes []element.Size
		var selected string
		eng := selectionEngine(&out, Config{})
		drawErr := eng.draw(boxResizeRoot(&sizes, &selected))

		eng.dispatch(press(11, 2), Hooks{})
		eng.dispatch(motion(10, 1), Hooks{})
		eng.dispatch(release(10, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		want := element.Size{Width: 11, Height: 2}
		if len(sizes) != 1 || sizes[0] != want {
			t.Fatalf("sizes = %v, want [%v]", sizes, want)
		}
	})

	t.Run("accumulates from the press origin, not per motion step", func(t *testing.T) {
		var out strings.Builder
		var sizes []element.Size
		var selected string
		eng := selectionEngine(&out, Config{})
		if err := eng.draw(boxResizeRoot(&sizes, &selected)); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		eng.dispatch(press(11, 1), Hooks{})
		eng.dispatch(motion(10, 1), Hooks{})
		eng.dispatch(motion(8, 1), Hooks{})
		eng.dispatch(release(8, 1), Hooks{})

		want := []element.Size{{Width: 11, Height: 3}, {Width: 9, Height: 3}}
		if len(sizes) != len(want) {
			t.Fatalf("sizes = %v, want %v", sizes, want)
		}
		for i := range want {
			if sizes[i] != want[i] {
				t.Fatalf("sizes[%d] = %v, want %v (all %v)", i, sizes[i], want[i], sizes)
			}
		}
	})

	t.Run("reverses when the left or top edge drags", func(t *testing.T) {
		var out strings.Builder
		var sizes []element.Size
		eng := selectionEngine(&out, Config{})
		drawErr := eng.draw(func(Frame) element.Element {
			return element.Box{
				Style: element.BoxStyle{
					Width:  12,
					Height: 3,
					Border: element.BorderOutline{},
				},
				Resize:   element.ResizeLeft | element.ResizeTop,
				OnResize: func(size element.Size) { sizes = append(sizes, size) },
			}
		})

		eng.dispatch(press(0, 0), Hooks{})
		eng.dispatch(motion(1, 1), Hooks{})
		eng.dispatch(release(1, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		want := element.Size{Width: 11, Height: 2}
		if len(sizes) != 1 || sizes[0] != want {
			t.Fatalf("sizes = %v, want [%v]", sizes, want)
		}
	})

	t.Run("clamps the resolved size to the box min and max", func(t *testing.T) {
		var out strings.Builder
		var sizes []element.Size
		eng := selectionEngine(&out, Config{})
		drawErr := eng.draw(func(Frame) element.Element {
			return element.Box{
				Style: element.BoxStyle{
					Width: 12, Height: 3,
					MinWidth: 10, MaxWidth: 13,
					Border: element.BorderOutline{},
				},
				Resize:   element.ResizeRight,
				OnResize: func(size element.Size) { sizes = append(sizes, size) },
			}
		})

		eng.dispatch(press(11, 1), Hooks{})
		eng.dispatch(motion(0, 1), Hooks{})
		eng.dispatch(motion(11, 1), Hooks{})
		eng.dispatch(release(11, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if len(sizes) != 2 || sizes[0].Width != 10 || sizes[1].Width != 12 {
			t.Fatalf("sizes = %v, want widths [10 12]", sizes)
		}
	})

	t.Run("a press inside the box does not start a resize", func(t *testing.T) {
		var out strings.Builder
		var sizes []element.Size
		var selected string
		eng := selectionEngine(&out, Config{})
		drawErr := eng.draw(boxResizeRoot(&sizes, &selected))

		eng.dispatch(press(5, 1), Hooks{})
		eng.dispatch(motion(9, 1), Hooks{})
		eng.dispatch(release(9, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if len(sizes) != 0 {
			t.Fatalf("sizes = %v, want none from an interior press", sizes)
		}
	})

	t.Run("stops reporting after the release", func(t *testing.T) {
		var out strings.Builder
		var sizes []element.Size
		var selected string
		eng := selectionEngine(&out, Config{})
		drawErr := eng.draw(boxResizeRoot(&sizes, &selected))

		eng.dispatch(press(11, 1), Hooks{})
		eng.dispatch(release(11, 1), Hooks{})
		eng.dispatch(motion(9, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if len(sizes) != 0 {
			t.Fatalf("sizes = %v, want none after release", sizes)
		}
	})

	t.Run("keeps click behavior outside an edge", func(t *testing.T) {
		var out strings.Builder
		var sizes []element.Size
		var selected string
		eng := selectionEngine(&out, Config{})
		clicks := 0
		drawErr := eng.draw(func(Frame) element.Element {
			return element.Box{
				Style: element.BoxStyle{
					Width:  12,
					Height: 3,
					Border: element.BorderOutline{},
				},
				Resize:   element.ResizeBoth,
				OnResize: func(size element.Size) { sizes = append(sizes, size) },
				OnClick:  func() { clicks++ },
				OnSelect: func(string) { selected = "selected" },
			}
		})

		eng.dispatch(press(5, 1), Hooks{})
		eng.dispatch(release(5, 1), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if clicks != 1 {
			t.Fatalf("clicks = %d, want 1", clicks)
		}
		if len(sizes) != 0 {
			t.Fatalf("sizes = %v, want none", sizes)
		}
		if selected != "" {
			t.Fatalf("selection = %q, want none", selected)
		}
	})

	t.Run("OnPress fires at press and OnClick at release", func(t *testing.T) {
		var out strings.Builder
		eng := selectionEngine(&out, Config{})
		var order []string
		drawErr := eng.draw(func(Frame) element.Element {
			return element.Box{
				Style:   element.BoxStyle{Width: 6, Height: 2, Background: style.Blue},
				OnPress: func() { order = append(order, "press") },
				OnClick: func() { order = append(order, "click") },
			}
		})
		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}

		eng.dispatch(press(2, 0), Hooks{})
		if len(order) != 1 || order[0] != "press" {
			t.Fatalf("after press order = %v, want [press]", order)
		}
		eng.dispatch(release(2, 0), Hooks{})
		if len(order) != 2 || order[1] != "click" {
			t.Fatalf("after release order = %v, want [press click]", order)
		}
	})

	t.Run("a drag suppresses OnClick", func(t *testing.T) {
		var out strings.Builder
		eng := selectionEngine(&out, Config{})
		clicks := 0
		drawErr := eng.draw(func(Frame) element.Element {
			return element.Box{
				Style:   element.BoxStyle{Width: 6, Height: 2},
				OnClick: func() { clicks++ },
			}
		})
		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}

		eng.dispatch(press(2, 0), Hooks{})
		eng.dispatch(motion(4, 0), Hooks{})
		eng.dispatch(release(4, 0), Hooks{})

		if clicks != 0 {
			t.Fatalf("clicks = %d, want 0 after a drag", clicks)
		}
	})
}
