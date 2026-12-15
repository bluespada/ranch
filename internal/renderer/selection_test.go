package renderer_test

import (
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// textBuffer returns a 6 by 3 buffer holding one letter per cell, so a test can read
// back what a selection copied: abcdef, ghijkl, mnopqr.
func textBuffer() *renderer.Buffer {
	buffer := renderer.NewBuffer(6, 3)
	rows := []string{"abcdef", "ghijkl", "mnopqr"}
	for y, row := range rows {
		for x, r := range row {
			buffer.Set(x, y, r, style.Style{})
		}
	}
	return buffer
}

func TestSelectionRange(t *testing.T) {
	t.Run("should_report_the_pressed_and_released_cells_when_dragged_down", func(t *testing.T) {
		selection := renderer.Selection{
			Anchor: element.Point{X: 2, Y: 0},
			Focus:  element.Point{X: 3, Y: 2},
		}

		start, end := selection.Range()

		if start != (element.Point{X: 2, Y: 0}) {
			t.Fatalf("Range() start = %v, want {2 0}", start)
		}
		if end != (element.Point{X: 3, Y: 2}) {
			t.Fatalf("Range() end = %v, want {3 2}", end)
		}
	})

	t.Run("should_report_reading_order_when_dragged_up", func(t *testing.T) {
		selection := renderer.Selection{
			Anchor: element.Point{X: 3, Y: 2},
			Focus:  element.Point{X: 2, Y: 0},
		}

		start, end := selection.Range()

		if start != (element.Point{X: 2, Y: 0}) {
			t.Fatalf("Range() start = %v, want {2 0}", start)
		}
		if end != (element.Point{X: 3, Y: 2}) {
			t.Fatalf("Range() end = %v, want {3 2}", end)
		}
	})

	t.Run("should_report_one_cell_when_nothing_was_dragged", func(t *testing.T) {
		selection := renderer.Selection{
			Anchor: element.Point{X: 1, Y: 1},
			Focus:  element.Point{X: 1, Y: 1},
		}

		start, end := selection.Range()

		if start != (element.Point{X: 1, Y: 1}) || end != (element.Point{X: 1, Y: 1}) {
			t.Fatalf("Range() = %v, %v, want {1 1}, {1 1}", start, end)
		}
	})
}

func TestSelectionContains(t *testing.T) {
	selection := renderer.Selection{
		Anchor: element.Point{X: 2, Y: 0},
		Focus:  element.Point{X: 3, Y: 2},
	}

	t.Run("should_cover_the_first_row_from_the_anchor", func(t *testing.T) {
		if !selection.Contains(5, 0) {
			t.Fatalf("Contains(5,0) = false, want true")
		}
		if selection.Contains(1, 0) {
			t.Fatalf("Contains(1,0) = true, want false")
		}
	})

	t.Run("should_cover_a_middle_row_completely", func(t *testing.T) {
		if !selection.Contains(0, 1) || !selection.Contains(5, 1) {
			t.Fatalf("Contains(0,1) = %v, Contains(5,1) = %v, want both true", selection.Contains(0, 1), selection.Contains(5, 1))
		}
	})

	t.Run("should_cover_the_last_row_up_to_the_focus", func(t *testing.T) {
		if !selection.Contains(3, 2) {
			t.Fatalf("Contains(3,2) = false, want true")
		}
		if selection.Contains(4, 2) {
			t.Fatalf("Contains(4,2) = true, want false")
		}
	})

	t.Run("should_not_cover_a_row_outside_the_range", func(t *testing.T) {
		if selection.Contains(1, 3) {
			t.Fatalf("Contains(1,3) = true, want false")
		}
	})
}

func TestSelectionText(t *testing.T) {
	t.Run("should_join_the_selected_rows_with_newlines", func(t *testing.T) {
		selection := renderer.Selection{
			Anchor: element.Point{X: 2, Y: 0},
			Focus:  element.Point{X: 3, Y: 2},
		}

		got := selection.Text(textBuffer())

		const want = "cdef\nghijkl\nmnop"
		if got != want {
			t.Fatalf("Text() = %q, want %q", got, want)
		}
	})

	t.Run("should_trim_trailing_blanks_of_each_row", func(t *testing.T) {
		buffer := renderer.NewBuffer(6, 1)
		buffer.Set(0, 0, 'a', style.Style{})
		buffer.Set(1, 0, 'b', style.Style{})
		selection := renderer.Selection{Anchor: element.Point{X: 0, Y: 0}, Focus: element.Point{X: 5, Y: 0}}

		if got := selection.Text(buffer); got != "ab" {
			t.Fatalf("Text() = %q, want %q", got, "ab")
		}
	})

	t.Run("should_count_a_wide_rune_once", func(t *testing.T) {
		buffer := renderer.NewBuffer(4, 1)
		buffer.Set(0, 0, '界', style.Style{})
		buffer.Set(2, 0, 'x', style.Style{})
		selection := renderer.Selection{Anchor: element.Point{X: 0, Y: 0}, Focus: element.Point{X: 3, Y: 0}}

		if got := selection.Text(buffer); got != "界x" {
			t.Fatalf("Text() = %q, want %q", got, "界x")
		}
	})

	t.Run("should_report_the_wide_rune_when_its_continuation_cell_is_selected", func(t *testing.T) {
		buffer := renderer.NewBuffer(4, 1)
		buffer.Set(0, 0, '界', style.Style{})
		selection := renderer.Selection{Anchor: element.Point{X: 1, Y: 0}, Focus: element.Point{X: 1, Y: 0}}

		if got := selection.Text(buffer); got != "" {
			t.Fatalf("Text() = %q, want %q", got, "")
		}
	})
}

func TestSelectionHighlight(t *testing.T) {
	t.Run("should_mark_the_selected_cells_reversed", func(t *testing.T) {
		buffer := textBuffer()
		selection := renderer.Selection{Anchor: element.Point{X: 1, Y: 1}, Focus: element.Point{X: 2, Y: 1}}

		selection.Highlight(buffer)

		if got := buffer.Cell(1, 1).Style.Attrs; got != style.Reverse {
			t.Fatalf("cell(1,1) attrs = %v, want reverse", got)
		}
		if got := buffer.Cell(2, 1).Style.Attrs; got != style.Reverse {
			t.Fatalf("cell(2,1) attrs = %v, want reverse", got)
		}
		if got := buffer.Cell(0, 1).Style.Attrs; got != 0 {
			t.Fatalf("cell(0,1) attrs = %v, want none", got)
		}
		if got := buffer.Cell(3, 1).Style.Attrs; got != 0 {
			t.Fatalf("cell(3,1) attrs = %v, want none", got)
		}
	})

	t.Run("should_reverse_each_cell_style_when_no_selection_colors_are_set", func(t *testing.T) {
		buffer := renderer.NewBuffer(4, 1)
		buffer.Set(0, 0, 'x', style.Style{Fg: style.Red, Bg: style.Blue, Attrs: style.Bold})
		selection := renderer.Selection{Anchor: element.Point{X: 0, Y: 0}, Focus: element.Point{X: 0, Y: 0}}

		selection.Highlight(buffer)

		want := style.Style{Fg: style.Red, Bg: style.Blue, Attrs: style.Bold | style.Reverse}
		if got := buffer.Cell(0, 0).Style; got != want {
			t.Fatalf("cell(0,0) style = %v, want %v", got, want)
		}
	})

	t.Run("should_use_reported_selection_colors", func(t *testing.T) {
		buffer := renderer.NewBuffer(4, 1)
		buffer.Set(0, 0, 'x', style.Style{Fg: style.Red, Bg: style.Blue, Attrs: style.Bold | style.Reverse})
		selection := renderer.Selection{
			Anchor: element.Point{X: 0, Y: 0},
			Focus:  element.Point{X: 0, Y: 0},
			Style:  renderer.SelectionStyle{Foreground: style.Black, Background: style.Yellow},
		}

		selection.Highlight(buffer)

		want := style.Style{Fg: style.Black, Bg: style.Yellow, Attrs: style.Bold}
		if got := buffer.Cell(0, 0).Style; got != want {
			t.Fatalf("cell(0,0) style = %v, want %v", got, want)
		}
	})

	t.Run("should_mark_both_halves_of_a_wide_rune", func(t *testing.T) {
		buffer := renderer.NewBuffer(4, 1)
		buffer.Set(0, 0, '界', style.Style{})
		selection := renderer.Selection{Anchor: element.Point{X: 1, Y: 0}, Focus: element.Point{X: 1, Y: 0}}

		selection.Highlight(buffer)

		if got := buffer.Cell(0, 0).Style.Attrs; got != style.Reverse {
			t.Fatalf("base cell attrs = %v, want reverse", got)
		}
		if got := buffer.Cell(1, 0).Style.Attrs; got != style.Reverse {
			t.Fatalf("continuation cell attrs = %v, want reverse", got)
		}
	})

	t.Run("should_clip_the_selection_to_its_bounds", func(t *testing.T) {
		buffer := textBuffer()
		selection := renderer.Selection{
			Anchor: element.Point{X: 1, Y: 0},
			Focus:  element.Point{X: 4, Y: 2},
			Bounds: element.Rect{X: 2, Y: 0, Width: 3, Height: 2},
		}

		if got := selection.Text(buffer); got != "cde\nijk" {
			t.Fatalf("Text() = %q, want %q", got, "cde\nijk")
		}
		if selection.Contains(1, 0) {
			t.Fatalf("Contains(1,0) = true, want false outside the bounds")
		}
		if !selection.Contains(2, 0) || !selection.Contains(4, 0) {
			t.Fatalf("Contains(2,0) and Contains(4,0) = %v, %v, want true", selection.Contains(2, 0), selection.Contains(4, 0))
		}
		if selection.Contains(5, 0) || selection.Contains(2, 2) {
			t.Fatalf("selection leaked outside its bounds")
		}

		selection.Highlight(buffer)
		if got := buffer.Cell(1, 0).Style.Attrs; got != 0 {
			t.Fatalf("cell(1,0) attrs = %v, want none outside the bounds", got)
		}
		if got := buffer.Cell(2, 0).Style.Attrs; got != style.Reverse {
			t.Fatalf("cell(2,0) attrs = %v, want reverse", got)
		}
		if got := buffer.Cell(4, 1).Style.Attrs; got != style.Reverse {
			t.Fatalf("cell(4,1) attrs = %v, want reverse", got)
		}
		if got := buffer.Cell(2, 2).Style.Attrs; got != 0 {
			t.Fatalf("cell(2,2) attrs = %v, want none below the bounds", got)
		}
	})
}
