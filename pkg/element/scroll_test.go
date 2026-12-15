package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

// columnOf returns a column box of one-line text rows.
func columnOf(rows ...string) element.Element {
	children := make([]element.Element, len(rows))
	for i, row := range rows {
		children[i] = element.Text{Child: row}
	}
	return element.Box{Children: children}
}

func TestScrollViewMeasure(t *testing.T) {
	t.Run("should_fill_the_parent_height_by_default", func(t *testing.T) {
		view := element.ScrollView{Child: columnOf("a", "b", "c")}
		got := view.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 4})
		want := element.Size{Width: 10, Height: 4}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_shrink_wrap_the_child_height", func(t *testing.T) {
		view := element.ScrollView{
			Style: element.ScrollStyle{ShrinkWrap: true},
			Child: columnOf("a", "b", "c"),
		}
		got := view.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 10})
		want := element.Size{Width: 10, Height: 3}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_cap_shrink_wrap_at_the_parent_height", func(t *testing.T) {
		view := element.ScrollView{
			Style: element.ScrollStyle{ShrinkWrap: true},
			Child: columnOf("a", "b", "c", "d", "e"),
		}
		got := view.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 3})
		want := element.Size{Width: 10, Height: 3}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_honor_a_fixed_height", func(t *testing.T) {
		view := element.ScrollView{
			Style: element.ScrollStyle{Height: 2},
			Child: columnOf("a", "b", "c", "d"),
		}
		got := view.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 10})
		want := element.Size{Width: 10, Height: 2}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})
}

func TestScrollViewPaint(t *testing.T) {
	t.Run("should_clip_the_child_to_the_viewport_at_the_offset", func(t *testing.T) {
		frame := newFrameRecorder(6, 3)
		view := element.ScrollView{
			Style:  element.ScrollStyle{Height: 3},
			Offset: 1,
			Child:  columnOf("a", "b", "c", "d", "e"),
		}
		painter := element.NewPainterIn(frame, element.Rect{Width: 6, Height: 3}, element.Env{Terminal: element.Size{Width: 6, Height: 3}})
		view.Paint(painter)

		for y, want := range []string{"b", "c", "d"} {
			if got := frame.row(y)[:1]; got != want {
				t.Fatalf("row %d = %q, want %q", y, got, want)
			}
		}
		if frame.drew(0, 0) && frame.row(0)[:1] == "a" {
			t.Fatalf("row 0 = %q, want the row above the window clipped", frame.row(0))
		}
		if frame.count() != 3 {
			t.Fatalf("drew %d cells, want only the three visible rows", frame.count())
		}
	})

	t.Run("should_clamp_the_offset_to_the_content", func(t *testing.T) {
		frame := newFrameRecorder(6, 2)
		view := element.ScrollView{
			Style:  element.ScrollStyle{Height: 2},
			Offset: 99,
			Child:  columnOf("a", "b", "c", "d"),
		}
		painter := element.NewPainterIn(frame, element.Rect{Width: 6, Height: 2}, element.Env{Terminal: element.Size{Width: 6, Height: 2}})
		view.Paint(painter)

		if got := frame.row(0)[:1]; got != "c" {
			t.Fatalf("row 0 = %q, want c at the clamped end", got)
		}
		if got := frame.row(1)[:1]; got != "d" {
			t.Fatalf("row 1 = %q, want d at the clamped end", got)
		}
	})

	t.Run("should_ignore_the_offset_when_scrolling_is_disabled", func(t *testing.T) {
		frame := newFrameRecorder(6, 2)
		view := element.ScrollView{
			Style:  element.ScrollStyle{Height: 2, Physics: element.ScrollNever},
			Offset: 2,
			Child:  columnOf("a", "b", "c", "d"),
		}
		painter := element.NewPainterIn(frame, element.Rect{Width: 6, Height: 2}, element.Env{Terminal: element.Size{Width: 6, Height: 2}})
		view.Paint(painter)

		if got := frame.row(0)[:1]; got != "a" {
			t.Fatalf("row 0 = %q, want a when scrolling is never", got)
		}
	})

	t.Run("should_show_blank_space_for_a_bounce_overscroll", func(t *testing.T) {
		frame := newFrameRecorder(6, 2)
		view := element.ScrollView{
			Style:  element.ScrollStyle{Height: 2, Physics: element.ScrollBounce},
			Offset: -1,
			Child:  columnOf("a", "b"),
		}
		painter := element.NewPainterIn(frame, element.Rect{Width: 6, Height: 2}, element.Env{Terminal: element.Size{Width: 6, Height: 2}})
		view.Paint(painter)

		if frame.drew(0, 0) {
			t.Fatalf("row 0 = %q, want blank space above the bounced content", frame.row(0))
		}
		if got := frame.row(1)[:1]; got != "a" {
			t.Fatalf("row 1 = %q, want a", got)
		}
	})
}

func TestNodeScrollAt(t *testing.T) {
	t.Run("should_report_the_deepest_scroll_handler", func(t *testing.T) {
		var outer, inner int
		child := element.Node{
			Rect:    element.Rect{X: 1, Y: 1, Width: 3, Height: 2},
			Element: element.ScrollView{OnScroll: func(delta int) { inner += delta }},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Element:  element.ScrollView{OnScroll: func(delta int) { outer += delta }},
			Children: []element.Node{child},
		}

		handler, ok := root.ScrollAt(element.Point{X: 2, Y: 2})
		if !ok {
			t.Fatalf("ScrollAt() = false, want the inner handler")
		}
		handler(3)
		if inner != 3 || outer != 0 {
			t.Fatalf("inner = %d outer = %d, want the inner handler only", inner, outer)
		}
	})

	t.Run("should_report_no_handler_outside_every_view", func(t *testing.T) {
		root := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Element: element.ScrollView{OnScroll: func(int) {}},
		}
		if _, ok := root.ScrollAt(element.Point{X: 9, Y: 9}); ok {
			t.Fatalf("ScrollAt() = true, want false outside the view")
		}
	})

	t.Run("should_report_no_handler_without_a_callback", func(t *testing.T) {
		root := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Element: element.ScrollView{},
		}
		if _, ok := root.ScrollAt(element.Point{X: 1, Y: 1}); ok {
			t.Fatalf("ScrollAt() = true, want false without OnScroll")
		}
	})
}
