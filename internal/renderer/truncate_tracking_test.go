package renderer

import (
	"testing"

	"github.com/bluespada/ranch/pkg/style"
)

// Contract for Truncate on a tracked buffer: the height drops, the rows it
// keeps stay, and the tracking arrays stay usable so FinishFrame still clears
// cells the next frame stopped painting and FrameDelta still bounds the damage.

func TestBufferTruncateKeepsTracking(t *testing.T) {
	t.Run("should_keep_the_tracking_arrays_when_the_slab_shrinks", func(t *testing.T) {
		buffer := NewBuffer(4, 2)
		buffer.Grow(32)
		buffer.Prepare(nil, 4, 32)
		buffer.Set(0, 0, 'a', style.Style{})

		buffer.Truncate(4)

		if got := buffer.rowCap; got != 4 {
			t.Fatalf("rowCap after Truncate = %d, want 4", got)
		}
		if len(buffer.painted) == 0 {
			t.Fatal("painted after Truncate = empty, want tracking arrays kept")
		}
		if len(buffer.changed) == 0 {
			t.Fatal("changed after Truncate = empty, want tracking arrays kept")
		}
		if len(buffer.dirtyRows) == 0 {
			t.Fatal("dirtyRows after Truncate = empty, want tracking arrays kept")
		}
	})

	t.Run("should_clear_cells_the_next_frame_stops_painting_after_a_slab_shrink", func(t *testing.T) {
		previous := NewBuffer(4, 2)
		previous.Grow(32)
		previous.Prepare(nil, 4, 32)
		previous.Set(0, 0, 'h', style.Style{})
		previous.Set(1, 0, 'e', style.Style{})
		previous.Set(2, 0, 'l', style.Style{})
		previous.Set(3, 0, 'l', style.Style{})
		previous.FinishFrame(nil)
		previous.Truncate(4)

		next := NewBuffer(4, 4)
		next.Prepare(previous, 4, 4)
		next.Set(0, 0, 'h', style.Style{})
		next.Set(1, 0, 'i', style.Style{})
		next.FinishFrame(previous)

		if got := next.Cell(2, 0).Rune; got != ' ' {
			t.Fatalf("Cell(2,0) after FinishFrame = %q, want a blank from the dropped cell", got)
		}
		if got := next.Cell(0, 0).Rune; got != 'h' {
			t.Fatalf("Cell(0,0) after FinishFrame = %q, want 'h' kept", got)
		}
	})

	t.Run("should_report_a_delta_from_a_truncated_buffer_without_a_nil_tracking_panic", func(t *testing.T) {
		other := NewBuffer(4, 4)
		other.Prepare(nil, 4, 4)
		other.Set(0, 0, 'b', style.Style{})
		other.FinishFrame(nil)
		buffer := NewBuffer(4, 2)
		buffer.Grow(32)
		buffer.Prepare(nil, 4, 32)
		buffer.Set(0, 0, 'a', style.Style{})
		buffer.FinishFrame(nil)
		buffer.Truncate(4)

		delta, ok := buffer.FrameDelta(other)

		if !ok {
			t.Fatal("FrameDelta() ok = false, want true")
		}
		if delta.Full {
			t.Fatal("FrameDelta() full = true, want a bounded delta for the same size")
		}
		if len(delta.Region.rects) != 1 || delta.Region.rects[0].Y != 0 || delta.Region.rects[0].Width != 1 {
			t.Fatalf("delta rects = %+v, want the changed cell at row 0 width 1", delta.Region.rects)
		}
	})
}
