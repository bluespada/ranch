package renderer_test

import (
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// TestBufferGrow pins that a taller buffer keeps the rows it already holds, which is what
// lets a frame that appended rows diff against the previous one instead of repainting.
func TestBufferGrow(t *testing.T) {
	t.Run("should_keep_the_rows_it_holds_when_the_buffer_grows", func(t *testing.T) {
		buffer := renderer.NewBuffer(3, 2)
		buffer.Set(0, 0, 'a', style.Style{})
		buffer.Set(0, 1, 'b', style.Style{})

		buffer.Grow(4)

		if got := buffer.Size(); got != (element.Size{Width: 3, Height: 4}) {
			t.Fatalf("size = %v, want {3 4}", got)
		}
		if got := buffer.Cell(0, 0).Rune; got != 'a' {
			t.Fatalf("row 0 = %q, want 'a'", got)
		}
		if got := buffer.Cell(0, 1).Rune; got != 'b' {
			t.Fatalf("row 1 = %q, want 'b'", got)
		}
		if got := buffer.Cell(0, 3).Rune; got != ' ' {
			t.Fatalf("row 3 = %q, want a blank", got)
		}
	})

	t.Run("should_keep_the_rows_when_the_height_does_not_grow", func(t *testing.T) {
		buffer := renderer.NewBuffer(3, 2)
		buffer.Set(0, 1, 'b', style.Style{})

		buffer.Grow(2)

		if got := buffer.Cell(0, 1).Rune; got != 'b' {
			t.Fatalf("row 1 = %q, want 'b'", got)
		}
		if got := buffer.Size(); got != (element.Size{Width: 3, Height: 2}) {
			t.Fatalf("size = %v, want {3 2}", got)
		}
	})
}

func TestBufferRowExtentAcrossHeightChanges(t *testing.T) {
	t.Run("should_reset_the_extent_of_a_row_recreated_by_grow", func(t *testing.T) {
		buffer := renderer.NewBuffer(10, 5)
		buffer.Prepare(renderer.NewBuffer(10, 5), 10, 5)
		buffer.Set(0, 4, 'a', style.Style{})
		buffer.Set(8, 4, 'x', style.Style{})
		if got := buffer.RowExtent(4); got != 9 {
			t.Fatalf("RowExtent(4) = %d, want 9 before the shrink", got)
		}

		buffer.Truncate(4)
		buffer.Grow(5)
		if got := buffer.RowExtent(4); got != 0 {
			t.Fatalf("RowExtent(4) = %d, want 0 for the blank row Grow added", got)
		}

		buffer.Set(0, 4, 'b', style.Style{})
		if got := buffer.RowExtent(4); got != 1 {
			t.Fatalf("RowExtent(4) = %d, want 1 after writing the short row", got)
		}
	})
}
