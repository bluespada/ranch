package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestLayoutBuilder(t *testing.T) {
	t.Run("should_build_a_child_from_the_constraints_it_receives", func(t *testing.T) {
		lb := element.LayoutBuilder{Build: func(c element.Constraints) element.Element {
			if c.MaxWidth == 12 {
				return element.Text{Child: "wide"}
			}
			return element.Text{Child: "narrow"}
		}}
		got := lb.Measure(element.Constraints{MaxWidth: 12})
		if got != (element.Size{Width: 4, Height: 1}) {
			t.Fatalf("Measure() = %v, want 4x1", got)
		}
	})

	t.Run("should_paint_the_built_child_in_its_rect", func(t *testing.T) {
		lb := element.LayoutBuilder{Build: func(element.Constraints) element.Element {
			return element.Text{Child: "hi"}
		}}
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 1}, element.Env{Terminal: element.Size{Width: 4, Height: 1}})
		lb.Paint(painter)
		if got := frame.row(0); got != "hi  " {
			t.Fatalf("row = %q, want hi", got)
		}
	})
}

func TestPointerRegion(t *testing.T) {
	t.Run("should_dispatch_a_click_over_its_child", func(t *testing.T) {
		clicks := 0
		region := element.PointerRegion{
			Child:   element.Text{Child: "abc"},
			OnClick: func() { clicks++ },
		}
		node := element.Node{
			Element: region,
			Rect:    element.Rect{Width: 3, Height: 1},
			Ink:     element.Rect{Width: 3, Height: 1},
		}
		if !node.ClickAt(element.Point{X: 1, Y: 0}) {
			t.Fatal("ClickAt did not reach the region")
		}
		if clicks != 1 {
			t.Fatalf("clicks = %d, want 1", clicks)
		}
	})

	t.Run("should_dispatch_hover_with_a_local_point", func(t *testing.T) {
		var got element.Point
		region := element.PointerRegion{
			Child: element.Text{Child: "abc"},
			OnHover: func(p element.Point) {
				got = p
			},
		}
		node := element.Node{
			Element: region,
			Rect:    element.Rect{X: 10, Y: 5, Width: 3, Height: 1},
			Ink:     element.Rect{X: 10, Y: 5, Width: 3, Height: 1},
		}
		if !node.HoverAt(element.Point{X: 12, Y: 5}) {
			t.Fatal("HoverAt did not reach the region")
		}
		if got != (element.Point{X: 2, Y: 0}) {
			t.Fatalf("hover point = %v, want {2 0}", got)
		}
	})
}
