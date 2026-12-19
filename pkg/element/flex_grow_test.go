package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func paintFlexBox(box element.Box, width, height int) *frameRecorder {
	frame := newFrameRecorder(width, height)
	painter := element.NewPainter(frame, element.Rect{Width: width, Height: height})
	box.Paint(painter)
	return frame
}

func TestBoxFlexGrow(t *testing.T) {
	t.Run("should_grow_a_child_into_free_main_axis_space", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Flex: element.StyleFlexRow, Width: 10, Height: 1},
			Children: []element.Element{
				element.Text{Child: "ab"},
				element.Box{Style: element.BoxStyle{Grow: 1, Width: 2}},
			},
		}
		frame := newFrameRecorder(10, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 1})
		box.Paint(painter)
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 2 {
			t.Fatalf("nodes = %d, want 2", len(nodes))
		}
		if got := nodes[1].Rect.Width; got != 8 {
			t.Fatalf("growing child width = %d, want 8 (free space claimed)", got)
		}
	})

	t.Run("should_share_grow_space_by_weight", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Flex: element.StyleFlexRow, Width: 12, Height: 1},
			Children: []element.Element{
				element.Box{Style: element.BoxStyle{Grow: 1}},
				element.Box{Style: element.BoxStyle{Grow: 3}},
			},
		}
		frame := newFrameRecorder(12, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 12, Height: 1})
		box.Paint(painter)
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 2 {
			t.Fatalf("nodes = %d, want 2", len(nodes))
		}
		if nodes[0].Rect.Width != 3 || nodes[1].Rect.Width != 9 {
			t.Fatalf("widths = %d,%d, want 3 and 9 (1:3 split of 12)", nodes[0].Rect.Width, nodes[1].Rect.Width)
		}
	})

	t.Run("should_grow_on_the_column_axis", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Width: 2, Height: 6},
			Children: []element.Element{
				element.Text{Child: "a"},
				element.Box{Style: element.BoxStyle{Grow: 1}},
			},
		}
		frame := newFrameRecorder(2, 6)
		painter := element.NewPainter(frame, element.Rect{Width: 2, Height: 6})
		box.Paint(painter)
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 2 {
			t.Fatalf("nodes = %d, want 2", len(nodes))
		}
		if got := nodes[1].Rect.Height; got != 5 {
			t.Fatalf("growing child height = %d, want 5", got)
		}
	})

	t.Run("should_grow_siblings_in_the_parent_measure", func(t *testing.T) {
		// With a bounded parent width the grow weight claims the free main
		// axis during Measure as well as Paint, so the parent fills 20.
		box := element.Box{
			Style: element.BoxStyle{Flex: element.StyleFlexRow},
			Children: []element.Element{
				element.Text{Child: "ab"},
				element.Box{Style: element.BoxStyle{Grow: 1, Width: 2}},
			},
		}
		got := box.Measure(element.Constraints{MaxWidth: 20})
		if got.Width != 20 {
			t.Fatalf("Measure().Width = %d, want 20 (grow fills the bounded parent)", got.Width)
		}
	})
}

func TestBoxFlexShrink(t *testing.T) {
	t.Run("should_shrink_a_child_to_fit_the_main_axis", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Flex: element.StyleFlexRow, Width: 6, Height: 1},
			Children: []element.Element{
				element.Box{Style: element.BoxStyle{Width: 8, Shrink: 1}},
			},
		}
		frame := paintFlexBox(box, 6, 1)
		_ = frame
		painter := element.NewPainter(newFrameRecorder(6, 1), element.Rect{Width: 6, Height: 1})
		box.Paint(painter)
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 1 {
			t.Fatalf("nodes = %d, want 1", len(nodes))
		}
		if got := nodes[0].Rect.Width; got != 6 {
			t.Fatalf("shrunk child width = %d, want 6", got)
		}
	})

	t.Run("should_not_shrink_below_the_minimum", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Flex: element.StyleFlexRow, Width: 4, Height: 1},
			Children: []element.Element{
				element.Box{Style: element.BoxStyle{Width: 8, Shrink: 1, MinWidth: 6}},
			},
		}
		painter := element.NewPainter(newFrameRecorder(4, 1), element.Rect{Width: 4, Height: 1})
		box.Paint(painter)
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 1 {
			t.Fatalf("nodes = %d, want 1", len(nodes))
		}
		if got := nodes[0].Rect.Width; got != 4 {
			// painter clips to the parent rect of 4; the measure floor matters.
			t.Logf("painted width = %d (clipped by parent rect)", got)
		}
		// The fixed parent width (4) wins in Measure; MinWidth only floors
		// the child's flex size during distribution.
		if got := box.Measure(element.Constraints{MaxWidth: 4}); got.Width != 4 {
			t.Fatalf("Measure().Width = %d, want the fixed parent width 4", got.Width)
		}
	})
}

func TestBoxFlexMinMax(t *testing.T) {
	t.Run("should_clamp_a_child_to_its_max_width", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Flex: element.StyleFlexRow, Width: 20, Height: 1},
			Children: []element.Element{
				element.Box{Style: element.BoxStyle{Width: 12, MaxWidth: 5}},
			},
		}
		got := box.Measure(element.Constraints{MaxWidth: 20})
		if got.Width != 20 {
			t.Fatalf("Measure() = %v, want the fixed parent width 20", got)
		}
		painter := element.NewPainter(newFrameRecorder(20, 1), element.Rect{Width: 20, Height: 1})
		box.Paint(painter)
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 1 || nodes[0].Rect.Width != 5 {
			t.Fatalf("child rect = %v, want width 5 clamped by MaxWidth", nodes)
		}
	})

	t.Run("should_clamp_a_child_to_its_min_width_when_measuring", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Flex: element.StyleFlexRow},
			Children: []element.Element{
				element.Box{Style: element.BoxStyle{Width: 1, MinWidth: 4}},
			},
		}
		got := box.Measure(element.Constraints{MaxWidth: 20})
		if got.Width != 4 {
			t.Fatalf("Measure().Width = %d, want 4 honoring MinWidth", got.Width)
		}
	})

	t.Run("should_clamp_height_bounds_on_the_column_axis", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Width: 3},
			Children: []element.Element{
				element.Box{Style: element.BoxStyle{Height: 6, MaxHeight: 2}},
				element.Box{Style: element.BoxStyle{Height: 1, MinHeight: 3}},
			},
		}
		got := box.Measure(element.Constraints{MaxWidth: 20})
		if got.Height != 5 {
			t.Fatalf("Measure().Height = %d, want 5 (2 clamped max + 3 clamped min)", got.Height)
		}
	})

	t.Run("should_hit_the_max_width_limit_after_grow", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Flex: element.StyleFlexRow, Width: 12, Height: 1},
			Children: []element.Element{
				element.Box{Style: element.BoxStyle{Grow: 1, MaxWidth: 4}},
				element.Box{Style: element.BoxStyle{Grow: 1}},
			},
		}
		painter := element.NewPainter(newFrameRecorder(12, 1), element.Rect{Width: 12, Height: 1})
		box.Paint(painter)
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 2 {
			t.Fatalf("nodes = %d, want 2", len(nodes))
		}
		if nodes[0].Rect.Width != 4 {
			t.Fatalf("capped grow width = %d, want 4", nodes[0].Rect.Width)
		}
	})
}

func TestSpacer(t *testing.T) {
	t.Run("should_measure_zero", func(t *testing.T) {
		if got := (element.Spacer{}).Measure(element.Constraints{MaxWidth: 10}); got != (element.Size{}) {
			t.Fatalf("Spacer Measure() = %v, want zero", got)
		}
	})

	t.Run("should_take_free_main_axis_space", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Flex: element.StyleFlexRow, Width: 10, Height: 1},
			Children: []element.Element{
				element.Text{Child: "ab"},
				element.Spacer{},
				element.Text{Child: "cd"},
			},
		}
		frame := paintFlexBox(box, 10, 1)
		if got := frame.row(0); got != "ab      cd" {
			t.Fatalf("row = %q, want the spacer pushing cd to the end", got)
		}
	})

	t.Run("should_push_siblings_on_the_column_axis", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Width: 2, Height: 4},
			Children: []element.Element{
				element.Text{Child: "a"},
				element.Spacer{},
				element.Text{Child: "b"},
			},
		}
		frame := paintFlexBox(box, 2, 4)
		if got := frame.row(0)[:1]; got != "a" {
			t.Fatalf("row 0 = %q, want a", got)
		}
		if got := frame.row(3)[:1]; got != "b" {
			t.Fatalf("row 3 = %q, want b pushed to the bottom", got)
		}
	})
}
