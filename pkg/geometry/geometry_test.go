package geometry_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/geometry"
)

func TestRectContains(t *testing.T) {
	t.Run("should_report_inside_when_point_is_inside_rect", func(t *testing.T) {
		rect := geometry.Rect{X: 2, Y: 1, Width: 3, Height: 2}

		got := rect.Contains(geometry.Point{X: 3, Y: 2})

		if !got {
			t.Fatalf("Contains({3,2}) = false, want true")
		}
	})

	t.Run("should_report_inside_when_point_is_on_the_first_cell", func(t *testing.T) {
		rect := geometry.Rect{X: 2, Y: 1, Width: 3, Height: 2}

		got := rect.Contains(geometry.Point{X: 2, Y: 1})

		if !got {
			t.Fatalf("Contains({2,1}) = false, want true")
		}
	})

	t.Run("should_report_outside_when_point_is_on_the_right_edge", func(t *testing.T) {
		rect := geometry.Rect{X: 2, Y: 1, Width: 3, Height: 2}

		got := rect.Contains(geometry.Point{X: 5, Y: 2})

		if got {
			t.Fatalf("Contains({5,2}) = true, want false")
		}
	})

	t.Run("should_report_outside_when_point_is_above_rect", func(t *testing.T) {
		rect := geometry.Rect{X: 2, Y: 1, Width: 3, Height: 2}

		got := rect.Contains(geometry.Point{X: 3, Y: 0})

		if got {
			t.Fatalf("Contains({3,0}) = true, want false")
		}
	})

	t.Run("should_report_outside_when_rect_is_empty", func(t *testing.T) {
		var rect geometry.Rect

		got := rect.Contains(geometry.Point{X: 0, Y: 0})

		if got {
			t.Fatalf("empty rect Contains({0,0}) = true, want false")
		}
	})
}

func TestRectIntersect(t *testing.T) {
	t.Run("should_report_overlap_when_rects_share_cells", func(t *testing.T) {
		rect := geometry.Rect{X: 0, Y: 0, Width: 4, Height: 3}

		got := rect.Intersect(geometry.Rect{X: 2, Y: 1, Width: 4, Height: 4})

		want := geometry.Rect{X: 2, Y: 1, Width: 2, Height: 2}
		if got != want {
			t.Fatalf("Intersect() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_empty_when_rects_are_disjoint", func(t *testing.T) {
		rect := geometry.Rect{X: 0, Y: 0, Width: 4, Height: 3}

		got := rect.Intersect(geometry.Rect{X: 10, Y: 10, Width: 2, Height: 2})

		want := geometry.Rect{}
		if got != want {
			t.Fatalf("Intersect() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_empty_when_rects_only_touch_edges", func(t *testing.T) {
		rect := geometry.Rect{X: 0, Y: 0, Width: 4, Height: 3}

		got := rect.Intersect(geometry.Rect{X: 4, Y: 0, Width: 2, Height: 2})

		want := geometry.Rect{}
		if got != want {
			t.Fatalf("Intersect() = %v, want %v", got, want)
		}
	})
}

func TestRectUnion(t *testing.T) {
	t.Run("should_cover_both_rects_when_they_overlap", func(t *testing.T) {
		rect := geometry.Rect{X: 1, Y: 1, Width: 2, Height: 2}

		got := rect.Union(geometry.Rect{X: 4, Y: 0, Width: 2, Height: 2})

		want := geometry.Rect{X: 1, Y: 0, Width: 5, Height: 3}
		if got != want {
			t.Fatalf("Union() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_other_when_rect_is_empty", func(t *testing.T) {
		var rect geometry.Rect
		other := geometry.Rect{X: 3, Y: 2, Width: 1, Height: 1}

		got := rect.Union(other)

		if got != other {
			t.Fatalf("Union() = %v, want %v", got, other)
		}
	})
}

func TestRectInset(t *testing.T) {
	t.Run("should_shrink_when_inset_is_smaller_than_rect", func(t *testing.T) {
		rect := geometry.Rect{X: 0, Y: 0, Width: 4, Height: 3}

		got := rect.Inset(1, 1, 1, 1)

		want := geometry.Rect{X: 1, Y: 1, Width: 2, Height: 1}
		if got != want {
			t.Fatalf("Inset() = %v, want %v", got, want)
		}
	})

	t.Run("should_clamp_at_zero_when_inset_exceeds_rect", func(t *testing.T) {
		rect := geometry.Rect{X: 0, Y: 0, Width: 2, Height: 2}

		got := rect.Inset(5, 5, 5, 5)

		if got.Width != 0 || got.Height != 0 {
			t.Fatalf("Inset() = %v, want zero width and height", got)
		}
	})
}

func TestRectOffset(t *testing.T) {
	t.Run("should_move_origin_when_offset_is_given", func(t *testing.T) {
		rect := geometry.Rect{X: 1, Y: 2, Width: 3, Height: 4}

		got := rect.Offset(2, 1)

		want := geometry.Rect{X: 3, Y: 3, Width: 3, Height: 4}
		if got != want {
			t.Fatalf("Offset() = %v, want %v", got, want)
		}
	})
}

func TestSizeContains(t *testing.T) {
	t.Run("should_report_fit_when_inner_size_is_smaller_or_equal", func(t *testing.T) {
		size := geometry.Size{Width: 10, Height: 4}

		if !size.Contains(geometry.Size{Width: 10, Height: 4}) {
			t.Fatalf("Contains(same size) = false, want true")
		}
	})

	t.Run("should_report_no_fit_when_inner_size_is_wider", func(t *testing.T) {
		size := geometry.Size{Width: 10, Height: 4}

		if size.Contains(geometry.Size{Width: 11, Height: 4}) {
			t.Fatalf("Contains(wider size) = true, want false")
		}
	})
}
