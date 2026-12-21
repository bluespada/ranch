package renderer

import (
	"testing"

	"github.com/bluespada/ranch/pkg/style"
)

func TestPreviousExtentOf(t *testing.T) {
	t.Run("should_report_zero_when_previous_is_nil_or_row_is_outside", func(t *testing.T) {
		buffer := NewBuffer(4, 1)
		buffer.Set(0, 0, 'a', style.Style{})

		if got := previousExtentOf(nil, 0); got != 0 {
			t.Fatalf("previousExtentOf(nil, 0) = %d, want 0", got)
		}
		if got := previousExtentOf(buffer, 1); got != 0 {
			t.Fatalf("previousExtentOf(buffer, 1) = %d, want 0", got)
		}
	})

	t.Run("should_report_the_column_after_the_last_non_blank_cell", func(t *testing.T) {
		buffer := NewBuffer(5, 1)
		buffer.Set(1, 0, 'a', style.Style{})
		buffer.Set(3, 0, 'b', style.Style{})

		if got := previousExtentOf(buffer, 0); got != 4 {
			t.Fatalf("previousExtentOf(buffer, 0) = %d, want 4", got)
		}
	})

	t.Run("should_count_a_marked_blank_cell_as_content", func(t *testing.T) {
		buffer := NewBuffer(5, 1)
		buffer.SetCluster(2, 0, ' ', "\u0305", style.Style{})

		if got := previousExtentOf(buffer, 0); got != 3 {
			t.Fatalf("previousExtentOf(buffer, 0) = %d, want 3", got)
		}
	})
}

func TestTrimDeltaSpan(t *testing.T) {
	t.Run("should_drop_trailing_blanks_and_keep_a_marked_blank", func(t *testing.T) {
		next := NewBuffer(4, 1)
		next.SetCluster(1, 0, ' ', "\u0305", style.Style{})
		next.Set(2, 0, 'x', style.Style{})
		span := Span{Y: 0, X: 1, Cells: next.cells[1:4]}

		cells, erase := trimDeltaSpan(nil, next, span, nil)

		if len(cells) != 2 || cells[0].Rune != ' ' || cells[1].Rune != 'x' {
			t.Fatalf("trimDeltaSpan() cells = %+v, want the marked blank then x", cells)
		}
		if erase {
			t.Fatal("trimDeltaSpan() erase = true, want false")
		}
	})

	t.Run("should_keep_a_marked_blank_tail", func(t *testing.T) {
		next := NewBuffer(4, 1)
		next.SetCluster(2, 0, ' ', "\u0305", style.Style{})
		span := Span{Y: 0, X: 0, Cells: next.cells[0:4]}

		cells, _ := trimDeltaSpan(nil, next, span, nil)

		if len(cells) != 3 {
			t.Fatalf("len(cells) = %d, want 3 so the marked blank at 2 stays", len(cells))
		}
	})

	t.Run("should_request_erase_when_the_previous_row_was_longer", func(t *testing.T) {
		next := NewBuffer(5, 1)
		span := Span{Y: 0, X: 2, Cells: next.cells[2:5]}

		cells, erase := trimDeltaSpan(nil, next, span, []int{5})

		if len(cells) != 0 {
			t.Fatalf("len(cells) = %d, want 0 when the span starts past the new extent", len(cells))
		}
		if !erase {
			t.Fatal("trimDeltaSpan() erase = false, want true")
		}
	})

	t.Run("should_keep_a_styled_space_cursor_at_the_end_of_a_row", func(t *testing.T) {
		next := NewBuffer(4, 1)
		next.Prepare(nil, 4, 1)
		next.Set(2, 0, ' ', style.Style{Attrs: style.Reverse})
		span := Span{Y: 0, X: 2, Cells: next.cells[2:3]}

		cells, erase := trimDeltaSpan(nil, next, span, []int{2})

		if len(cells) != 1 || cells[0].Rune != ' ' || cells[0].style().Attrs != style.Reverse {
			t.Fatalf("trimDeltaSpan() cells = %+v, want the styled space cursor", cells)
		}
		if erase {
			t.Fatal("trimDeltaSpan() erase = true, want false")
		}
	})

	t.Run("should_drop_an_unstyled_space_at_the_end_of_a_row", func(t *testing.T) {
		next := NewBuffer(4, 1)
		next.Prepare(nil, 4, 1)
		span := Span{Y: 0, X: 2, Cells: next.cells[2:3]}

		cells, erase := trimDeltaSpan(nil, next, span, []int{3})

		if len(cells) != 0 {
			t.Fatalf("trimDeltaSpan() cells = %+v, want none for the unstyled space", cells)
		}
		if !erase {
			t.Fatal("trimDeltaSpan() erase = false, want true")
		}
	})

	t.Run("should_erase_after_the_new_content_when_previous_was_longer", func(t *testing.T) {
		next := NewBuffer(6, 1)
		next.Set(1, 0, 'a', style.Style{})
		span := Span{Y: 0, X: 0, Cells: next.cells[0:6]}

		cells, erase := trimDeltaSpan(nil, next, span, []int{6})

		if len(cells) != 2 {
			t.Fatalf("len(cells) = %d, want 2", len(cells))
		}
		if !erase {
			t.Fatal("trimDeltaSpan() erase = false, want true")
		}
	})

	t.Run("should_read_the_previous_extent_from_the_previous_buffer_when_no_cache_is_given", func(t *testing.T) {
		previous := NewBuffer(5, 1)
		for i, r := range "hello" {
			previous.Set(i, 0, r, style.Style{})
		}
		next := NewBuffer(5, 1)
		span := Span{Y: 0, X: 3, Cells: next.cells[3:5]}

		cells, erase := trimDeltaSpan(previous, next, span, nil)

		if len(cells) != 0 || !erase {
			t.Fatalf("trimDeltaSpan() = %d cells, erase %v, want empty with erase", len(cells), erase)
		}
	})
}

func TestRowDiffBounds(t *testing.T) {
	t.Run("should_report_no_bounds_for_equal_rows", func(t *testing.T) {
		previous := NewBuffer(4, 1)
		next := NewBuffer(4, 1)

		first, last := rowDiffBounds(previous, next, 0)

		if first != -1 || last != -1 {
			t.Fatalf("rowDiffBounds() = %d, %d, want -1, -1", first, last)
		}
	})

	t.Run("should_report_the_changed_span", func(t *testing.T) {
		previous := NewBuffer(4, 1)
		next := NewBuffer(4, 1)
		next.Set(1, 0, 'a', style.Style{})
		next.Set(2, 0, 'b', style.Style{})

		first, last := rowDiffBounds(previous, next, 0)

		if first != 1 || last != 2 {
			t.Fatalf("rowDiffBounds() = %d, %d, want 1, 2", first, last)
		}
	})

	t.Run("should_see_a_mark_only_change", func(t *testing.T) {
		previous := NewBuffer(4, 1)
		next := NewBuffer(4, 1)
		next.SetCluster(1, 0, ' ', "\u0305", style.Style{})

		first, last := rowDiffBounds(previous, next, 0)

		if first != 1 || last != 1 {
			t.Fatalf("rowDiffBounds() = %d, %d, want 1, 1", first, last)
		}
	})
}

func TestAppendMovement(t *testing.T) {
	t.Run("should_move_up_when_the_row_delta_is_negative", func(t *testing.T) {
		if got := string(appendVertical(nil, -2)); got != "\x1b[2A" {
			t.Fatalf("appendVertical(-2) = %q, want %q", got, "\x1b[2A")
		}
		if got := string(appendVertical(nil, 3)); got != "\x1b[3B" {
			t.Fatalf("appendVertical(3) = %q, want %q", got, "\x1b[3B")
		}
	})

	t.Run("should_move_left_forward_or_not_at_all", func(t *testing.T) {
		if got := string(appendHorizontalRelative(nil, -2)); got != "\x1b[2D" {
			t.Fatalf("appendHorizontalRelative(-2) = %q, want %q", got, "\x1b[2D")
		}
		if got := string(appendHorizontalRelative(nil, 0)); got != "" {
			t.Fatalf("appendHorizontalRelative(0) = %q, want no bytes", got)
		}
	})

	t.Run("should_start_with_a_carriage_return_when_the_column_is_unknown", func(t *testing.T) {
		writer := &Writer{col: -1}

		if got := string(writer.appendHorizontal(nil, 0)); got != "\r" {
			t.Fatalf("appendHorizontal(0) = %q, want %q", got, "\r")
		}
		if got := string(writer.appendHorizontal(nil, 3)); got != "\r\x1b[3C" {
			t.Fatalf("appendHorizontal(3) = %q, want %q", got, "\r\x1b[3C")
		}
	})

	t.Run("should_prefer_returning_home_when_it_is_shorter", func(t *testing.T) {
		writer := &Writer{col: 130}

		got := string(writer.appendHorizontal(nil, 5))

		if got != "\r\x1b[5C" {
			t.Fatalf("appendHorizontal(5) from column 130 = %q, want the home route", got)
		}
	})
}

func TestWriterErrorPropagation(t *testing.T) {
	t.Run("should_keep_painting_without_tracking_when_the_buffer_is_untracked", func(t *testing.T) {
		buffer := NewBuffer(3, 1)

		buffer.SetCluster(0, 0, '界', "", style.Style{})

		if got := buffer.Cell(1, 0); !got.Wide {
			t.Fatalf("Cell(1,0) = %+v, want a wide continuation cell", got)
		}
		if got := buffer.Lines()[0]; got != "界 " {
			t.Fatalf("Lines()[0] = %q, want %q", got, "界 ")
		}
	})
}
