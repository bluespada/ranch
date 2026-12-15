package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestBoxSize(t *testing.T) {
	t.Run("should_use_the_fixed_width_and_height_when_positive", func(t *testing.T) {
		box := element.Box{Style: element.BoxStyle{Width: 10, Height: 3}}

		got := box.Measure(element.Constraints{MaxWidth: 40})

		want := element.Size{Width: 10, Height: 3}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_clip_a_fixed_size_to_the_parent_constraints", func(t *testing.T) {
		box := element.Box{Style: element.BoxStyle{Width: 10, Height: 3}}

		got := box.Measure(element.Constraints{MaxWidth: 6, MaxHeight: 2})

		want := element.Size{Width: 6, Height: 2}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_fit_the_content_when_the_size_is_zero", func(t *testing.T) {
		box := element.Box{Children: []element.Element{element.Text{Child: "hi"}}}

		got := box.Measure(element.Constraints{MaxWidth: 40})

		want := element.Size{Width: 2, Height: 1}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})
}

func TestBoxJustify(t *testing.T) {
	rowBox := func(justify element.Justify) element.Box {
		return element.Box{
			Style: element.BoxStyle{
				Flex:    element.StyleFlexRow,
				Width:   10,
				Height:  1,
				Justify: justify,
			},
			Children: []element.Element{
				element.Text{Child: "ab"},
				element.Text{Child: "cd"},
			},
		}
	}
	paintRow := func(box element.Box) string {
		frame := newFrameRecorder(10, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 1})
		box.Paint(painter)
		return frame.row(0)
	}

	t.Run("should_pack_from_the_start_by_default", func(t *testing.T) {
		if got := paintRow(rowBox(element.JustifyStart)); got != "abcd      " {
			t.Fatalf("row = %q, want %q", got, "abcd      ")
		}
	})

	t.Run("should_center_children_on_the_main_axis", func(t *testing.T) {
		if got := paintRow(rowBox(element.JustifyCenter)); got != "   abcd   " {
			t.Fatalf("row = %q, want %q", got, "   abcd   ")
		}
	})

	t.Run("should_pack_children_against_the_end", func(t *testing.T) {
		if got := paintRow(rowBox(element.JustifyEnd)); got != "      abcd" {
			t.Fatalf("row = %q, want %q", got, "      abcd")
		}
	})

	t.Run("should_put_the_free_space_between_children", func(t *testing.T) {
		if got := paintRow(rowBox(element.JustifySpaceBetween)); got != "ab      cd" {
			t.Fatalf("row = %q, want %q", got, "ab      cd")
		}
	})

	t.Run("should_center_children_on_the_column_main_axis", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{
				Width:   2,
				Height:  5,
				Justify: element.JustifyCenter,
			},
			Children: []element.Element{
				element.Text{Child: "a"},
				element.Text{Child: "b"},
			},
		}
		frame := newFrameRecorder(2, 5)
		painter := element.NewPainter(frame, element.Rect{Width: 2, Height: 5})

		box.Paint(painter)

		for y, want := range []string{"  ", "a ", "b ", "  ", "  "} {
			if got := frame.row(y); got != want {
				t.Fatalf("row %d = %q, want %q", y, got, want)
			}
		}
	})
}

func TestBoxAlign(t *testing.T) {
	columnBox := func(align element.BoxAlign) element.Box {
		return element.Box{
			Style: element.BoxStyle{Width: 10, Height: 1, Align: align},
			Children: []element.Element{
				element.Text{Child: "hi"},
			},
		}
	}
	paintRow := func(box element.Box) string {
		frame := newFrameRecorder(10, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 1})
		box.Paint(painter)
		return frame.row(0)
	}

	t.Run("should_place_a_child_at_the_cross_axis_start", func(t *testing.T) {
		if got := paintRow(columnBox(element.BoxAlignStart)); got != "hi        " {
			t.Fatalf("row = %q, want %q", got, "hi        ")
		}
	})

	t.Run("should_center_a_child_on_the_cross_axis", func(t *testing.T) {
		if got := paintRow(columnBox(element.BoxAlignCenter)); got != "    hi    " {
			t.Fatalf("row = %q, want %q", got, "    hi    ")
		}
	})

	t.Run("should_place_a_child_at_the_cross_axis_end", func(t *testing.T) {
		if got := paintRow(columnBox(element.BoxAlignEnd)); got != "        hi" {
			t.Fatalf("row = %q, want %q", got, "        hi")
		}
	})

	t.Run("should_center_a_child_on_the_cross_axis_of_a_row", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{
				Flex:   element.StyleFlexRow,
				Width:  4,
				Height: 5,
				Align:  element.BoxAlignCenter,
			},
			Children: []element.Element{element.Text{Child: "x"}},
		}
		frame := newFrameRecorder(4, 5)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 5})

		box.Paint(painter)

		for y, want := range []string{"    ", "    ", "x   ", "    ", "    "} {
			if got := frame.row(y); got != want {
				t.Fatalf("row %d = %q, want %q", y, got, want)
			}
		}
	})

	t.Run("should_stretch_a_child_across_the_cross_axis_by_default", func(t *testing.T) {
		box := columnBox(element.BoxAlignStretch)
		frame := newFrameRecorder(10, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 1})

		box.Paint(painter)

		nodes := painter.Nodes()
		if len(nodes) != 1 {
			t.Fatalf("Nodes() returned %d nodes, want 1", len(nodes))
		}
		if nodes[0].Rect.Width != 10 {
			t.Fatalf("child rect width = %d, want 10", nodes[0].Rect.Width)
		}
	})
}
