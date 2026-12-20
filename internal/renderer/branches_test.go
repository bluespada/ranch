package renderer

import (
	"errors"
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestBufferRemainingBranches(t *testing.T) {
	t.Run("should_grow_a_tracked_buffer_that_holds_dense_marks", func(t *testing.T) {
		buffer := NewBuffer(4, 1)
		buffer.Prepare(nil, 4, 1)
		buffer.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		buffer.SetCluster(1, 0, 'b', "\u030D", style.Style{})
		buffer.SetCluster(2, 0, 'c', "\u0301", style.Style{})
		buffer.FinishFrame(nil)

		buffer.Grow(3)

		if got := buffer.MarksAt(0, 0); got != "\u0305" {
			t.Fatalf("MarksAt(0,0) = %q, want the mark kept", got)
		}
		if got := buffer.MarksAt(0, 2); got != "" {
			t.Fatalf("MarksAt(0,2) = %q, want empty on the new row", got)
		}
	})

	t.Run("should_trim_dense_marks_when_truncating", func(t *testing.T) {
		buffer := NewBuffer(4, 2)
		buffer.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		buffer.SetCluster(1, 0, 'b', "\u030D", style.Style{})
		buffer.SetCluster(2, 0, 'c', "\u0301", style.Style{})
		buffer.SetCluster(0, 1, 'd', "\u0305", style.Style{})
		buffer.Truncate(1)

		if got := buffer.MarksAt(0, 0); got != "\u0305" {
			t.Fatalf("MarksAt(0,0) = %q, want the mark on the kept row", got)
		}
		if got := buffer.markCount; got != 3 {
			t.Fatalf("markCount = %d, want 3 after dropping the mark on row 1", got)
		}
	})

	t.Run("should_extend_extents_when_truncate_needs_more_rows_than_cached", func(t *testing.T) {
		buffer := NewBuffer(2, 2)
		buffer.extents = buffer.extents[:1]
		buffer.Set(0, 0, 'a', style.Style{})

		buffer.Truncate(1)

		if got := buffer.RowExtent(0); got != 1 {
			t.Fatalf("RowExtent(0) = %d, want 1", got)
		}
	})

	t.Run("should_report_blank_for_a_cell_outside_the_buffer", func(t *testing.T) {
		buffer := NewBuffer(2, 1)

		if got := buffer.Cell(5, 0); got != (Cell{Rune: ' '}) {
			t.Fatalf("Cell(5,0) = %+v, want a blank cell", got)
		}
	})

	t.Run("should_ignore_a_zero_width_cluster", func(t *testing.T) {
		buffer := NewBuffer(2, 1)

		buffer.SetCluster(0, 0, '\u0301', "", style.Style{})

		if got := buffer.Cell(0, 0).Rune; got != ' ' {
			t.Fatalf("Cell(0,0) = %q, want a blank when the cluster has no width", got)
		}
	})

	t.Run("should_clear_the_leading_cell_when_a_wide_rune_sits_before_the_one_being_overwritten", func(t *testing.T) {
		buffer := NewBuffer(4, 1)
		buffer.Prepare(nil, 4, 1)
		buffer.SetCluster(0, 0, '界', "\u0305", style.Style{})
		buffer.FinishFrame(nil)

		buffer.Set(1, 0, 'x', style.Style{})

		if got := buffer.Cell(0, 0); got != (Cell{Rune: ' '}) {
			t.Fatalf("Cell(0,0) = %+v, want the wide rune cleared", got)
		}
		if got := buffer.MarksAt(0, 0); got != "" {
			t.Fatalf("MarksAt(0,0) = %q, want the mark cleared with the wide rune", got)
		}
	})

	t.Run("should_keep_a_dense_mark_count_when_rewriting_a_marked_cell", func(t *testing.T) {
		buffer := NewBuffer(4, 1)
		buffer.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		buffer.SetCluster(1, 0, 'b', "\u030D", style.Style{})
		buffer.SetCluster(2, 0, 'c', "\u0301", style.Style{})

		buffer.SetCluster(0, 0, 'a', "\u0300", style.Style{})

		if got := buffer.MarksAt(0, 0); got != "\u0300" {
			t.Fatalf("MarksAt(0,0) = %q, want the replacement mark", got)
		}
	})
}

func TestBufferPrepareReuseAndFrameDeltaEdges(t *testing.T) {
	t.Run("should_copy_into_a_reuse_buffer_on_prepare", func(t *testing.T) {
		previous := NewBuffer(3, 1)
		previous.Set(1, 0, 'a', style.Style{})
		reuse := NewReuseBuffer(3, 1)

		reuse.Prepare(previous, 3, 1)

		if got := reuse.Cell(1, 0).Rune; got != 'a' {
			t.Fatalf("Cell(1,0) = %q, want the copied a", got)
		}
	})

	t.Run("should_compute_extents_when_the_previous_extents_do_not_match", func(t *testing.T) {
		previous := NewBuffer(3, 2)
		previous.Set(2, 0, 'x', style.Style{})
		next := NewBuffer(3, 2)
		next.Prepare(previous, 3, 2)
		next.Set(2, 0, 'y', style.Style{})
		next.FinishFrame(previous)
		next.prevExtents = nil

		delta, ok := next.FrameDelta(previous)

		if !ok || delta.Full {
			t.Fatalf("FrameDelta() = %+v, %v, want a partial delta", delta, ok)
		}
	})

	t.Run("should_report_an_empty_hint_when_the_buffer_is_untracked", func(t *testing.T) {
		buffer := NewBuffer(2, 1)

		if got := buffer.DamageHint(); !got.Empty() {
			t.Fatalf("DamageHint() = %v, want empty for an untracked buffer", got)
		}
	})

	t.Run("should_ignore_finish_frame_on_an_untracked_buffer", func(t *testing.T) {
		buffer := NewBuffer(2, 1)
		buffer.Set(0, 0, 'a', style.Style{})

		buffer.FinishFrame(nil)

		if got := buffer.Cell(0, 0).Rune; got != 'a' {
			t.Fatalf("Cell(0,0) = %q, want the cell kept", got)
		}
	})
}

func TestBoundsHelpersAndSelectionClamps(t *testing.T) {
	t.Run("should_report_count_for_a_full_region", func(t *testing.T) {
		region := NewRegion(4, 2)
		region.Full()

		if got := region.count(4, 2); got != 8 {
			t.Fatalf("count(4, 2) = %d, want 8 for a full region", got)
		}
	})

	t.Run("should_clamp_a_selection_to_an_empty_bounded_range", func(t *testing.T) {
		selection := Selection{
			Anchor: element.Point{X: 0, Y: 0},
			Focus:  element.Point{X: 0, Y: 0},
			Bounds: element.Rect{X: 5, Y: 0, Width: 2, Height: 1},
		}

		from, to, ok := selection.columns(0, element.Point{X: 0, Y: 0}, element.Point{X: 0, Y: 0}, 10, 1)
		if !ok || from != 5 || to != 5 {
			t.Fatalf("columns(0) = %d, %d, %v, want an empty range inside the bounds", from, to, ok)
		}
	})

	t.Run("should_report_no_columns_when_the_bounds_are_outside_the_frame", func(t *testing.T) {
		selection := Selection{
			Anchor: element.Point{X: 0, Y: 0},
			Focus:  element.Point{X: 2, Y: 0},
			Bounds: element.Rect{X: 20, Y: 0, Width: 2, Height: 1},
		}

		if _, _, ok := selection.columns(0, element.Point{X: 0, Y: 0}, element.Point{X: 2, Y: 0}, 10, 1); ok {
			t.Fatal("columns() ok = true, want false when the bounds leave the frame")
		}
	})
}

var errRenderRefused = errors.New("render refused")

type refusingRenderWriter struct{}

func (refusingRenderWriter) Write([]byte) (int, error) { return 0, errRenderRefused }

func TestScreenFailurePaths(t *testing.T) {
	t.Run("should_return_the_stream_error_when_the_inline_return_fails", func(t *testing.T) {
		writer := NewWriter(refusingRenderWriter{}, true)
		previous := NewBuffer(3, 2)
		next := NewBuffer(3, 2)
		next.Set(0, 0, 'a', style.Style{})
		next.Set(0, 1, 'b', style.Style{})

		err := writer.WriteDelta(previous, next, FrameDelta{Full: true})

		if !errors.Is(err, errRenderRefused) {
			t.Fatalf("WriteDelta() error = %v, want %v", err, errRenderRefused)
		}
	})

	t.Run("should_return_the_stream_error_when_a_tracked_span_fails_in_a_window", func(t *testing.T) {
		writer := NewWriter(refusingRenderWriter{}, false)
		previous := NewBuffer(3, 1)
		next := NewBuffer(3, 1)
		next.Prepare(previous, 3, 1)
		next.Set(0, 0, 'a', style.Style{})
		next.FinishFrame(previous)

		err := writer.WriteWindow(previous, next, 0)

		if !errors.Is(err, errRenderRefused) {
			t.Fatalf("WriteWindow() error = %v, want %v", err, errRenderRefused)
		}
	})

	t.Run("should_skip_wide_continuation_cells_when_writing_rows", func(t *testing.T) {
		frame := NewBuffer(4, 1)
		frame.SetCluster(0, 0, '界', "", style.Style{})
		var out strings.Builder
		writer := NewWriter(&out, false)

		if err := writer.WriteRows(frame, 0, 1); err != nil {
			t.Fatalf("WriteRows() error = %v, want nil", err)
		}
		if !strings.Contains(out.String(), "界") {
			t.Fatalf("output = %q, want the wide rune written once", out.String())
		}
	})

	t.Run("should_write_marks_with_WriteRows", func(t *testing.T) {
		frame := NewBuffer(2, 1)
		frame.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		var out strings.Builder
		writer := NewWriter(&out, false)

		if err := writer.WriteRows(frame, 0, 1); err != nil {
			t.Fatalf("WriteRows() error = %v, want nil", err)
		}
		if !strings.Contains(out.String(), "a\u0305") {
			t.Fatalf("output = %q, want the mark after the rune", out.String())
		}
	})

	t.Run("should_return_the_stream_error_when_a_full_delta_fails", func(t *testing.T) {
		writer := NewWriter(refusingRenderWriter{}, false)
		previous := NewBuffer(2, 1)
		next := NewBuffer(2, 1)
		next.Set(0, 0, 'a', style.Style{})

		err := writer.WriteDelta(previous, next, FrameDelta{Full: true})

		if !errors.Is(err, errRenderRefused) {
			t.Fatalf("WriteDelta() error = %v, want %v", err, errRenderRefused)
		}
	})
}
