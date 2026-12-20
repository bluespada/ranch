package renderer_test

import (
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

func TestSelectionDamage(t *testing.T) {
	t.Run("should_report_one_rect_per_row_for_a_single_selection", func(t *testing.T) {
		selection := renderer.Selection{
			Anchor: element.Point{X: 2, Y: 0},
			Focus:  element.Point{X: 1, Y: 2},
			Bounds: element.Rect{Width: 6, Height: 3},
		}

		got := selection.Damage(nil)

		want := []element.Rect{
			{X: 2, Y: 0, Width: 4, Height: 1},
			{X: 0, Y: 1, Width: 6, Height: 1},
			{X: 0, Y: 2, Width: 2, Height: 1},
		}
		if len(got) != len(want) {
			t.Fatalf("Damage(nil) = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("Damage(nil)[%d] = %v, want %v", i, got[i], want[i])
			}
		}
	})

	t.Run("should_report_both_the_previous_and_the_new_selection", func(t *testing.T) {
		previous := renderer.Selection{
			Anchor: element.Point{X: 0, Y: 0},
			Focus:  element.Point{X: 0, Y: 0},
		}
		next := renderer.Selection{
			Anchor: element.Point{X: 3, Y: 1},
			Focus:  element.Point{X: 3, Y: 1},
		}

		got := next.Damage(&previous)

		want := []element.Rect{
			{X: 0, Y: 0, Width: 1, Height: 1},
			{X: 3, Y: 1, Width: 1, Height: 1},
		}
		if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Fatalf("Damage(previous) = %v, want %v", got, want)
		}
	})

	t.Run("should_clip_damage_to_the_selection_bounds", func(t *testing.T) {
		selection := renderer.Selection{
			Anchor: element.Point{X: 0, Y: 0},
			Focus:  element.Point{X: 5, Y: 0},
			Bounds: element.Rect{X: 2, Y: 0, Width: 2, Height: 1},
		}

		got := selection.Damage(nil)

		want := element.Rect{X: 2, Y: 0, Width: 2, Height: 1}
		if len(got) != 1 || got[0] != want {
			t.Fatalf("Damage(nil) = %v, want [%v]", got, want)
		}
	})
}

func TestRegionRectMergeEdges(t *testing.T) {
	t.Run("should_merge_adjacent_rects_sharing_an_edge", func(t *testing.T) {
		region := renderer.NewRegion(10, 10)

		region.Add(element.Rect{X: 0, Y: 0, Width: 2, Height: 1})
		region.Add(element.Rect{X: 2, Y: 0, Width: 2, Height: 1})

		got := region.Rects()
		want := element.Rect{X: 0, Y: 0, Width: 4, Height: 1}
		if len(got) != 1 || got[0] != want {
			t.Fatalf("Rects() = %v, want [%v]", got, want)
		}
	})

	t.Run("should_keep_disjoint_rects_separate", func(t *testing.T) {
		region := renderer.NewRegion(10, 10)

		region.Add(element.Rect{X: 0, Y: 0, Width: 1, Height: 1})
		region.Add(element.Rect{X: 5, Y: 5, Width: 1, Height: 1})

		if got := region.Rects(); len(got) != 2 {
			t.Fatalf("Rects() = %v, want two rects", got)
		}
	})

	t.Run("should_drop_empty_rects_before_merging", func(t *testing.T) {
		region := renderer.NewRegion(10, 10)

		region.Add(element.Rect{X: 0, Y: 0, Width: 0, Height: 1})
		region.Add(element.Rect{X: 1, Y: 1, Width: 1, Height: 0})

		if !region.Empty() {
			t.Fatalf("Empty() = false, want empty after adding zero-size rects")
		}
	})
}
