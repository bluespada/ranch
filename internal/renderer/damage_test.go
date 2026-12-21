package renderer

import (
	"testing"

	"github.com/bluespada/ranch/pkg/style"
)

func TestBufferDamage(t *testing.T) {
	t.Run("should_restore_painted_cells_when_preparing", func(t *testing.T) {
		previous := NewBuffer(4, 1)
		previous.Prepare(nil, 4, 1)
		previous.Set(1, 0, 'x', style.Style{})
		previous.FinishFrame(nil)
		buffer := NewBuffer(4, 1)

		buffer.Prepare(previous, 4, 1)

		if got := buffer.Cell(1, 0); got.Rune != 'x' {
			t.Fatalf("Cell(1,0) = %+v, want the copied cell", got)
		}
		if buffer.rowDirty(0) {
			t.Fatal("rowDirty(0) = true, want clean after Prepare")
		}
	})

	t.Run("should_mark_a_changed_cell_dirty", func(t *testing.T) {
		previous := NewBuffer(4, 1)
		previous.Set(1, 0, 'x', style.Style{})
		buffer := NewBuffer(4, 1)
		buffer.Prepare(previous, 4, 1)

		buffer.Set(1, 0, 'y', style.Style{})
		buffer.FinishFrame(previous)

		if !buffer.rowDirty(0) {
			t.Fatal("rowDirty(0) = false, want dirty")
		}
		if buffer.dirtyMin[0] != 1 || buffer.dirtyMax[0] != 1 {
			t.Fatalf("dirty range = (%d,%d), want (1,1)", buffer.dirtyMin[0], buffer.dirtyMax[0])
		}
	})

	t.Run("should_leave_an_unchanged_frame_clean", func(t *testing.T) {
		previous := NewBuffer(4, 1)
		previous.Set(1, 0, 'x', style.Style{})
		buffer := NewBuffer(4, 1)
		buffer.Prepare(previous, 4, 1)

		buffer.Set(1, 0, 'x', style.Style{})
		buffer.FinishFrame(previous)

		if buffer.rowDirty(0) {
			t.Fatal("rowDirty(0) = true, want clean")
		}
	})

	t.Run("should_clear_a_cell_the_new_frame_does_not_paint", func(t *testing.T) {
		previous := NewBuffer(4, 1)
		previous.Prepare(nil, 4, 1)
		previous.Set(1, 0, 'x', style.Style{})
		previous.FinishFrame(nil)
		buffer := NewBuffer(4, 1)
		buffer.Prepare(previous, 4, 1)

		buffer.FinishFrame(previous)

		if got := buffer.Cell(1, 0); got != blank {
			t.Fatalf("Cell(1,0) = %+v, want blank", got)
		}
		if !buffer.rowDirty(0) {
			t.Fatal("rowDirty(0) = false, want dirty after clearing")
		}
	})
}

func TestBufferRowExtentCache(t *testing.T) {
	t.Run("should_follow_cells_when_the_tail_is_overwritten", func(t *testing.T) {
		buffer := NewBuffer(5, 1)
		buffer.Set(3, 0, 'x', style.Style{})
		if got := buffer.RowExtent(0); got != 4 {
			t.Fatalf("RowExtent(0) = %d, want 4", got)
		}

		buffer.Set(3, 0, ' ', style.Style{})

		if got := buffer.RowExtent(0); got != 0 {
			t.Fatalf("RowExtent(0) = %d, want 0 after clearing the tail", got)
		}
	})

	t.Run("should_keep_extent_when_a_blank_is_written_before_content", func(t *testing.T) {
		buffer := NewBuffer(5, 1)
		buffer.Set(3, 0, 'x', style.Style{})
		buffer.Set(1, 0, ' ', style.Style{})

		if got := buffer.RowExtent(0); got != 4 {
			t.Fatalf("RowExtent(0) = %d, want 4", got)
		}
	})

	t.Run("should_count_a_styled_space_when_it_is_written_past_the_extent", func(t *testing.T) {
		buffer := NewBuffer(5, 1)
		buffer.Prepare(nil, 5, 1)

		buffer.Set(3, 0, ' ', style.Style{Attrs: style.Reverse})

		if got := buffer.RowExtent(0); got != 4 {
			t.Fatalf("RowExtent(0) = %d, want 4 for the styled space", got)
		}
	})

	t.Run("should_not_count_an_unstyled_space_when_it_is_written_past_the_extent", func(t *testing.T) {
		buffer := NewBuffer(5, 1)
		buffer.Prepare(nil, 5, 1)

		buffer.Set(3, 0, ' ', style.Style{})

		if got := buffer.RowExtent(0); got != 0 {
			t.Fatalf("RowExtent(0) = %d, want 0 for the unstyled space", got)
		}
	})

	t.Run("should_count_a_styled_space_when_it_is_repainted_unchanged", func(t *testing.T) {
		reverse := style.Style{Attrs: style.Reverse}
		previous := NewBuffer(5, 1)
		previous.Set(2, 0, ' ', reverse)
		buffer := NewBuffer(5, 1)
		buffer.Prepare(previous, 5, 1)

		buffer.Set(2, 0, ' ', reverse)

		if got := buffer.RowExtent(0); got != 3 {
			t.Fatalf("RowExtent(0) = %d, want 3 after the unchanged repaint", got)
		}
	})

	t.Run("should_drop_the_extent_when_a_styled_space_is_overwritten_unstyled", func(t *testing.T) {
		buffer := NewBuffer(5, 1)
		buffer.Prepare(nil, 5, 1)
		buffer.Set(2, 0, ' ', style.Style{Attrs: style.Reverse})

		buffer.Set(2, 0, ' ', style.Style{})

		if got := buffer.RowExtent(0); got != 0 {
			t.Fatalf("RowExtent(0) = %d, want 0 after the unstyled overwrite", got)
		}
	})

	t.Run("should_drop_the_extent_when_a_prepared_glyph_is_blanked", func(t *testing.T) {
		previous := NewBuffer(5, 1)
		previous.Set(3, 0, 'x', style.Style{})
		buffer := NewBuffer(5, 1)
		buffer.Prepare(previous, 5, 1)

		buffer.Set(3, 0, ' ', style.Style{})

		if got := buffer.RowExtent(0); got != 0 {
			t.Fatalf("RowExtent(0) = %d, want 0 after blanking the inherited glyph", got)
		}
	})

	t.Run("should_recompute_a_cached_extent_when_the_cell_changes", func(t *testing.T) {
		buffer := NewBuffer(5, 1)
		buffer.Prepare(nil, 5, 1)
		buffer.Set(2, 0, ' ', style.Style{Attrs: style.Reverse})
		if got := buffer.RowExtent(0); got != 3 {
			t.Fatalf("RowExtent(0) = %d, want 3 before the overwrite", got)
		}

		buffer.Set(2, 0, ' ', style.Style{})

		if got := buffer.RowExtent(0); got != 0 {
			t.Fatalf("RowExtent(0) = %d, want 0 after the cached extent was invalidated", got)
		}
	})
}
