package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestBoxMeasure(t *testing.T) {
	t.Run("should_add_border_and_padding_when_box_has_chrome", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{
				Border:  element.BorderOutline{},
				Padding: element.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			},
			Children: []element.Element{
				element.Text{Child: "hello"},
			},
		}

		got := box.Measure(element.Constraints{MaxWidth: 40, MaxHeight: 20})

		want := element.Size{Width: 11, Height: 5}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_count_only_selected_sides_when_border_has_one_side", func(t *testing.T) {
		box := element.Box{
			Style:    element.BoxStyle{Border: element.BorderOutline{Bottom: true}},
			Children: []element.Element{element.Text{Child: "hello"}},
		}

		got := box.Measure(element.Constraints{MaxWidth: 40, MaxHeight: 20})

		want := element.Size{Width: 5, Height: 2}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_add_no_chrome_when_border_is_none", func(t *testing.T) {
		box := element.Box{
			Style:    element.BoxStyle{Border: element.BorderNone{}},
			Children: []element.Element{element.Text{Child: "hello"}},
		}

		got := box.Measure(element.Constraints{MaxWidth: 40, MaxHeight: 20})

		want := element.Size{Width: 5, Height: 1}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_count_one_gap_per_child_when_box_has_three_children", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Gap: 1},
			Children: []element.Element{
				element.Text{Child: "a"},
				element.Text{Child: "b"},
				element.Text{Child: "c"},
			},
		}

		got := box.Measure(element.Constraints{MaxWidth: 40, MaxHeight: 20})

		want := element.Size{Width: 1, Height: 5}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_sum_child_heights_and_gaps_when_box_is_a_column", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Flex: element.StyleFlexCol, Gap: 1},
			Children: []element.Element{
				element.Text{Child: "a"},
				element.Text{Child: "b"},
			},
		}

		got := box.Measure(element.Constraints{MaxWidth: 40, MaxHeight: 20})

		want := element.Size{Width: 1, Height: 3}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_sum_child_widths_and_gaps_when_box_is_a_row", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{Flex: element.StyleFlexRow, Gap: 1},
			Children: []element.Element{
				element.Text{Child: "a"},
				element.Text{Child: "b"},
			},
		}

		got := box.Measure(element.Constraints{MaxWidth: 40, MaxHeight: 20})

		want := element.Size{Width: 3, Height: 1}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_zero_size_when_box_is_empty", func(t *testing.T) {
		box := element.Box{}

		got := box.Measure(element.Constraints{MaxWidth: 40, MaxHeight: 20})

		want := element.Size{Width: 0, Height: 0}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_clamp_to_constraints_when_content_is_wider", func(t *testing.T) {
		box := element.Box{
			Children: []element.Element{
				element.Text{Child: "hello world"},
			},
		}

		got := box.Measure(element.Constraints{MaxWidth: 5, MaxHeight: 1})

		want := element.Size{Width: 5, Height: 1}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})
}

func TestBoxPaint(t *testing.T) {
	t.Run("should_draw_frame_when_border_is_an_outline", func(t *testing.T) {
		frame := newFrameRecorder(4, 3)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 3})
		box := element.Box{Style: element.BoxStyle{Border: element.BorderOutline{}}}

		box.Paint(painter)

		if got := frame.row(0); got != "┌──┐" {
			t.Fatalf("row 0 = %q, want %q", got, "┌──┐")
		}
		if got := frame.row(1); got != "│  │" {
			t.Fatalf("row 1 = %q, want %q", got, "│  │")
		}
		if got := frame.row(2); got != "└──┘" {
			t.Fatalf("row 2 = %q, want %q", got, "└──┘")
		}
	})

	t.Run("should_draw_only_bottom_line_when_border_selects_bottom", func(t *testing.T) {
		frame := newFrameRecorder(5, 2)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 5, Height: 2})
		box := element.Box{Style: element.BoxStyle{Border: element.BorderOutline{Bottom: true}}}

		box.Paint(painter)

		if got := frame.row(0); got != "     " {
			t.Fatalf("row 0 = %q, want %q", got, "     ")
		}
		if got := frame.row(1); got != "─────" {
			t.Fatalf("row 1 = %q, want %q", got, "─────")
		}
	})

	t.Run("should_draw_two_lines_when_border_selects_top_and_bottom", func(t *testing.T) {
		frame := newFrameRecorder(4, 3)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 3})
		box := element.Box{Style: element.BoxStyle{Border: element.BorderOutline{Top: true, Bottom: true}}}

		box.Paint(painter)

		if got := frame.row(0); got != "────" {
			t.Fatalf("row 0 = %q, want %q", got, "────")
		}
		if got := frame.row(1); got != "    " {
			t.Fatalf("row 1 = %q, want %q", got, "    ")
		}
		if got := frame.row(2); got != "────" {
			t.Fatalf("row 2 = %q, want %q", got, "────")
		}
	})

	t.Run("should_draw_nothing_when_border_is_none", func(t *testing.T) {
		frame := newFrameRecorder(3, 2)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 3, Height: 2})
		box := element.Box{Style: element.BoxStyle{Border: element.BorderNone{}}}

		box.Paint(painter)

		if got := frame.count(); got != 0 {
			t.Fatalf("painted %d cells, want 0", got)
		}
	})

	t.Run("should_offset_children_when_box_has_padding_and_border", func(t *testing.T) {
		frame := newFrameRecorder(6, 4)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 6, Height: 4})
		box := element.Box{
			Style: element.BoxStyle{
				Border:  element.BorderOutline{},
				Padding: element.StylePadding{Top: 1, Left: 1},
			},
			Children: []element.Element{element.Text{Child: "hi"}},
		}

		box.Paint(painter)

		if got := frame.row(2); got != "│ hi │" {
			t.Fatalf("row 2 = %q, want %q", got, "│ hi │")
		}
	})

	t.Run("should_stack_children_with_gap_when_box_is_a_column", func(t *testing.T) {
		frame := newFrameRecorder(3, 3)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 3, Height: 3})
		box := element.Box{
			Style: element.BoxStyle{Gap: 1},
			Children: []element.Element{
				element.Text{Child: "a"},
				element.Text{Child: "b"},
			},
		}

		box.Paint(painter)

		if got := frame.cells[point{0, 0}].rune; got != 'a' {
			t.Fatalf("cell (0,0) = %q, want %q", got, 'a')
		}
		if got := frame.cells[point{0, 2}].rune; got != 'b' {
			t.Fatalf("cell (0,2) = %q, want %q", got, 'b')
		}
	})

	t.Run("should_fill_rect_with_background_when_box_has_one", func(t *testing.T) {
		frame := newFrameRecorder(3, 2)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 3, Height: 2})
		box := element.Box{Style: element.BoxStyle{Background: style.Blue}}

		box.Paint(painter)

		got := frame.cells[point{2, 1}]
		if got.style != (style.Style{Bg: style.Blue}) {
			t.Fatalf("cell style = %+v, want %+v", got.style, style.Style{Bg: style.Blue})
		}
		if got.rune != ' ' {
			t.Fatalf("cell rune = %q, want space", got.rune)
		}
	})

	t.Run("should_color_frame_when_border_has_a_color", func(t *testing.T) {
		frame := newFrameRecorder(3, 3)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 3, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{},
			Color:  style.Red,
		}}

		box.Paint(painter)

		got := frame.cells[point{0, 0}]
		if got.style != (style.Style{Fg: style.Red}) {
			t.Fatalf("corner style = %+v, want %+v", got.style, style.Style{Fg: style.Red})
		}
		if got.rune != '┌' {
			t.Fatalf("corner rune = %q, want %q", got.rune, '┌')
		}
	})
}
