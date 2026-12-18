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

	t.Run("should_draw_rounded_corners_when_variant_is_rounded", func(t *testing.T) {
		frame := newFrameRecorder(4, 3)
		painter := element.NewPainter(frame, element.Rect{X: 0, Y: 0, Width: 4, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{Variant: element.BorderVariantRounded},
		}}

		box.Paint(painter)

		if got := frame.row(0); got != "╭──╮" {
			t.Fatalf("row 0 = %q, want %q", got, "╭──╮")
		}
		if got := frame.row(2); got != "╰──╯" {
			t.Fatalf("row 2 = %q, want %q", got, "╰──╯")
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

func TestBoxBackgroundInheritance(t *testing.T) {
	t.Run("should_fill_the_child_text_background_when_the_text_leaves_it_unset", func(t *testing.T) {
		frame := newFrameRecorder(6, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 6, Height: 1})
		box := element.Box{
			Style:    element.BoxStyle{Background: style.Blue},
			Children: []element.Element{element.Text{Child: "ab"}},
		}

		box.Paint(painter)

		for _, x := range []int{0, 1} {
			got := frame.cells[point{x, 0}]
			if got.style.Bg != style.Blue {
				t.Fatalf("cell %d style = %+v, want bg Blue", x, got.style)
			}
		}
	})

	t.Run("should_keep_the_background_the_child_sets", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		box := element.Box{
			Style: element.BoxStyle{Background: style.Blue},
			Children: []element.Element{element.Text{
				Child: "a",
				Style: element.TextStyle{Background: style.Red},
			}},
		}

		box.Paint(painter)

		if got := frame.cells[point{0, 0}]; got.style.Bg != style.Red {
			t.Fatalf("cell style = %+v, want bg Red", got.style)
		}
	})

	t.Run("should_apply_through_a_nested_box_without_a_background", func(t *testing.T) {
		frame := newFrameRecorder(6, 2)
		painter := element.NewPainter(frame, element.Rect{Width: 6, Height: 2})
		box := element.Box{
			Style: element.BoxStyle{Background: style.Blue},
			Children: []element.Element{element.Box{
				Style:    element.BoxStyle{Padding: element.StylePadding{Top: 1}},
				Children: []element.Element{element.Text{Child: "ab"}},
			}},
		}

		box.Paint(painter)

		if got := frame.cells[point{1, 1}]; got.style.Bg != style.Blue {
			t.Fatalf("nested cell style = %+v, want bg Blue", got.style)
		}
	})

	t.Run("should_fill_the_border_cells_with_the_box_background", func(t *testing.T) {
		frame := newFrameRecorder(3, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 3, Height: 3})
		box := element.Box{
			Style: element.BoxStyle{
				Border:     element.BorderOutline{},
				Color:      style.Red,
				Background: style.Blue,
			},
		}

		box.Paint(painter)

		got := frame.cells[point{0, 0}]
		if got.style.Fg != style.Red || got.style.Bg != style.Blue {
			t.Fatalf("corner style = %+v, want fg Red and bg Blue", got.style)
		}
	})

	t.Run("should_keep_the_overlay_a_parent_installed", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		painter.SetOverlay(style.Style{Fg: style.Green, Bg: style.Red})
		box := element.Box{
			Style:    element.BoxStyle{Background: style.Blue},
			Children: []element.Element{element.Text{Child: "a"}},
		}

		box.Paint(painter)

		if got := frame.cells[point{0, 0}]; got.style.Bg != style.Red {
			t.Fatalf("cell style = %+v, want the parent overlay bg Red", got.style)
		}
	})
}

func TestBoxMargin(t *testing.T) {
	t.Run("should_add_margin_to_the_measured_size", func(t *testing.T) {
		box := element.Box{
			Style:    element.BoxStyle{Margin: element.StylePadding{Top: 1, Bottom: 2, Left: 3, Right: 4}},
			Children: []element.Element{element.Text{Child: "hi"}},
		}
		size := box.Measure(element.Constraints{MaxWidth: 40})
		if size.Width != 2+3+4 || size.Height != 1+1+2 {
			t.Fatalf("size = %+v, want width 9 height 4", size)
		}
	})

	t.Run("should_count_margin_in_a_fixed_width", func(t *testing.T) {
		box := element.Box{
			Style: element.BoxStyle{
				Width:  4,
				Margin: element.StylePadding{Left: 2, Right: 2},
			},
		}
		size := box.Measure(element.Constraints{MaxWidth: 40})
		if size.Width != 8 {
			t.Fatalf("width = %d, want 8", size.Width)
		}
	})

	t.Run("should_paint_the_content_inside_the_margin_and_leave_margin_cells_empty", func(t *testing.T) {
		frame := newFrameRecorder(7, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 7, Height: 3})
		box := element.Box{
			Style: element.BoxStyle{
				Margin:     element.StylePadding{Top: 1, Left: 2},
				Background: style.Blue,
			},
			Children: []element.Element{element.Text{Child: "hi"}},
		}

		box.Paint(painter)

		if _, ok := frame.cells[point{0, 0}]; ok {
			t.Fatalf("margin cell was painted, want untouched")
		}
		if got := frame.cells[point{1, 0}]; got.style.Bg == style.Blue {
			t.Fatalf("top margin cell got the box background: %+v", got.style)
		}
		if got := frame.cells[point{2, 1}]; got.rune != 'h' || got.style.Bg != style.Blue {
			t.Fatalf("content cell = %+v, want 'h' on bg Blue", got)
		}
	})

	t.Run("should_shift_the_border_by_the_margin", func(t *testing.T) {
		frame := newFrameRecorder(6, 4)
		painter := element.NewPainter(frame, element.Rect{Width: 6, Height: 4})
		box := element.Box{
			Style: element.BoxStyle{
				Border: element.BorderOutline{},
				Margin: element.StylePadding{Top: 1, Left: 2},
			},
		}

		box.Paint(painter)

		if _, ok := frame.cells[point{0, 0}]; ok {
			t.Fatalf("margin cell was painted, want untouched")
		}
		if got := frame.cells[point{2, 1}]; got.rune != '┌' {
			t.Fatalf("corner = %q, want ┌", got.rune)
		}
	})

	t.Run("should_keep_the_text_width_inside_the_margin", func(t *testing.T) {
		box := element.Box{
			Style:    element.BoxStyle{Margin: element.StylePadding{Left: 2, Right: 2}},
			Children: []element.Element{element.Text{Child: "abcdefghij"}},
		}
		size := box.Measure(element.Constraints{MaxWidth: 12})
		if size.Width != 12 {
			t.Fatalf("width = %d, want 12", size.Width)
		}
	})
}

func TestBorderStyleCustom(t *testing.T) {
	t.Run("should_draw_the_custom_corner_and_side_glyphs", func(t *testing.T) {
		frame := newFrameRecorder(4, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderStyleCustom{
				TopLeft: '╭', TopRight: '╮', BottomLeft: '╰', BottomRight: '╯',
				Horizontal: '═', Vertical: '║',
			},
		}}

		box.Paint(painter)

		want := map[point]rune{
			{0, 0}: '╭', {3, 0}: '╮', {0, 2}: '╰', {3, 2}: '╯',
			{1, 0}: '═', {0, 1}: '║', {3, 1}: '║', {1, 2}: '═',
		}
		for at, glyph := range want {
			if got := frame.cells[at].rune; got != glyph {
				t.Fatalf("cell %v = %q, want %q", at, got, glyph)
			}
		}
	})

	t.Run("should_fall_back_to_the_light_glyph_for_a_zero_rune", func(t *testing.T) {
		frame := newFrameRecorder(4, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderStyleCustom{TopLeft: '╭', TopRight: '╮'},
		}}

		box.Paint(painter)

		if got := frame.cells[point{2, 0}].rune; got != '─' {
			t.Fatalf("horizontal = %q, want ─", got)
		}
		if got := frame.cells[point{0, 1}].rune; got != '│' {
			t.Fatalf("vertical = %q, want │", got)
		}
		if got := frame.cells[point{0, 2}].rune; got != '└' {
			t.Fatalf("bottom left = %q, want └", got)
		}
	})

	t.Run("should_draw_only_the_selected_sides", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderStyleCustom{Bottom: true, Left: true, Horizontal: '═'},
		}}

		box.Paint(painter)

		if got := frame.cells[point{0, 0}].rune; got != '└' {
			t.Fatalf("left corner = %q, want └", got)
		}
		if got := frame.cells[point{1, 0}].rune; got != '═' {
			t.Fatalf("bottom cell = %q, want ═", got)
		}
		if got := frame.cells[point{3, 0}].rune; got != '═' {
			t.Fatalf("bottom cell past the right side = %q, want ═", got)
		}
	})
}

func TestBorderOutlineLabel(t *testing.T) {
	t.Run("should_draw_the_label_on_the_top_side_with_a_default_gap", func(t *testing.T) {
		frame := newFrameRecorder(17, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 17, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{BorderLabel: "label"},
		}}

		box.Paint(painter)

		if got := frame.row(0); got != "┌─label─────────┐" {
			t.Fatalf("row 0 = %q, want %q", got, "┌─label─────────┐")
		}
		if got := frame.row(2); got != "└───────────────┘" {
			t.Fatalf("row 2 = %q, want %q", got, "└───────────────┘")
		}
	})

	t.Run("should_use_the_requested_gap", func(t *testing.T) {
		frame := newFrameRecorder(17, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 17, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{BorderLabel: "label", BorderLabelGap: 4},
		}}

		box.Paint(painter)

		want := "┌─────label─────┐"
		if got := frame.row(0); got != want {
			t.Fatalf("row 0 = %q, want %q", got, want)
		}
	})

	t.Run("should_draw_the_label_with_gap_two_between_corners", func(t *testing.T) {
		frame := newFrameRecorder(13, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 13, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{BorderLabel: "label", BorderLabelGap: 2},
		}}

		box.Paint(painter)

		want := "┌───label───┐"
		if got := frame.row(0); got != want {
			t.Fatalf("row 0 = %q, want %q", got, want)
		}
	})

	t.Run("should_omit_the_label_when_it_would_overlap_a_corner", func(t *testing.T) {
		frame := newFrameRecorder(8, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 8, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{BorderLabel: "label"},
		}}

		box.Paint(painter)

		if got := frame.row(0); got != "┌──────┐" {
			t.Fatalf("row 0 = %q, want %q", got, "┌──────┐")
		}
	})

	t.Run("should_draw_the_label_when_it_fits_exactly_between_corners", func(t *testing.T) {
		frame := newFrameRecorder(9, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 9, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{BorderLabel: "label"},
		}}

		box.Paint(painter)

		if got := frame.row(0); got != "┌─label─┐" {
			t.Fatalf("row 0 = %q, want %q", got, "┌─label─┐")
		}
	})

	t.Run("should_draw_the_label_with_rounded_corners", func(t *testing.T) {
		frame := newFrameRecorder(10, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{
				Variant:     element.BorderVariantRounded,
				BorderLabel: "label",
			},
		}}

		box.Paint(painter)

		want := "╭─label──╮"
		if got := frame.row(0); got != want {
			t.Fatalf("row 0 = %q, want %q", got, want)
		}
	})

	t.Run("should_draw_the_label_near_the_top_right_when_anchor_is_top_right", func(t *testing.T) {
		frame := newFrameRecorder(17, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 17, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{
				BorderLabel: "label",
				Position:    element.AnchorTopRight,
			},
		}}

		box.Paint(painter)

		want := "┌─────────label─┐"
		if got := frame.row(0); got != want {
			t.Fatalf("row 0 = %q, want %q", got, want)
		}
	})

	t.Run("should_draw_the_label_near_the_bottom_left_when_anchor_is_bottom_left", func(t *testing.T) {
		frame := newFrameRecorder(17, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 17, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{
				BorderLabel: "label",
				Position:    element.AnchorBottomLeft,
			},
		}}

		box.Paint(painter)

		want := "└─label─────────┘"
		if got := frame.row(2); got != want {
			t.Fatalf("row 2 = %q, want %q", got, want)
		}
	})

	t.Run("should_draw_the_label_near_the_bottom_right_when_anchor_is_bottom_right", func(t *testing.T) {
		frame := newFrameRecorder(17, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 17, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{
				BorderLabel: "label",
				Position:    element.AnchorBottomRight,
			},
		}}

		box.Paint(painter)

		want := "└─────────label─┘"
		if got := frame.row(2); got != want {
			t.Fatalf("row 2 = %q, want %q", got, want)
		}
	})

	t.Run("should_draw_the_label_at_the_top_left_when_anchor_is_unknown", func(t *testing.T) {
		frame := newFrameRecorder(17, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 17, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{
				BorderLabel: "label",
				Position:    element.Anchor(99),
			},
		}}

		box.Paint(painter)

		want := "┌─label─────────┐"
		if got := frame.row(0); got != want {
			t.Fatalf("row 0 = %q, want %q", got, want)
		}
	})

	t.Run("should_draw_no_label_when_it_does_not_fit", func(t *testing.T) {
		frame := newFrameRecorder(8, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 8, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{BorderLabel: "long label"},
		}}

		box.Paint(painter)

		if got := frame.row(0); got != "┌──────┐" {
			t.Fatalf("row 0 = %q, want %q", got, "┌──────┐")
		}
	})

	t.Run("should_draw_no_label_when_the_anchor_side_is_not_selected", func(t *testing.T) {
		frame := newFrameRecorder(17, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 17, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{
				Top:         true,
				BorderLabel: "label",
				Position:    element.AnchorBottomLeft,
			},
		}}

		box.Paint(painter)

		if got := frame.row(0); got != "─────────────────" {
			t.Fatalf("top row = %q, want %q", got, "─────────────────")
		}
		if got := frame.row(2); got != "                 " {
			t.Fatalf("bottom row = %q, want blank", got)
		}
	})
}
