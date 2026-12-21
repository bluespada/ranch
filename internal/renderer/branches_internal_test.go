package renderer

import (
	"errors"
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestBufferMarkEdges(t *testing.T) {
	t.Run("should_report_no_mark_for_an_out_of_range_dense_index", func(t *testing.T) {
		buffer := NewBuffer(2, 1)
		buffer.marks = map[int]string{0: "a", 1: "b"}
		buffer.markCount = 2
		buffer.promoteMarks()

		if got := buffer.markAt(5); got != "" {
			t.Fatalf("markAt(5) = %q, want empty", got)
		}
		if got := buffer.markAt(-1); got != "" {
			t.Fatalf("markAt(-1) = %q, want empty", got)
		}
	})

	t.Run("should_ignore_set_mark_for_an_out_of_range_index", func(t *testing.T) {
		buffer := NewBuffer(2, 1)

		buffer.setMark(9, "x")

		if got := buffer.markCount; got != 0 {
			t.Fatalf("markCount = %d, want 0", got)
		}
	})

	t.Run("should_ignore_clear_mark_for_a_negative_index", func(t *testing.T) {
		buffer := NewBuffer(2, 1)
		buffer.marks = map[int]string{0: "x"}
		buffer.markCount = 1

		buffer.clearMark(-1)

		if got := buffer.markCount; got != 1 {
			t.Fatalf("markCount = %d, want 1", got)
		}
	})

	t.Run("should_drop_dense_marks_when_the_last_mark_is_cleared", func(t *testing.T) {
		buffer := NewBuffer(2, 1)
		buffer.marks = map[int]string{0: "x", 1: "y"}
		buffer.markCount = 2
		buffer.promoteMarks()

		buffer.clearMark(0)
		buffer.clearMark(1)

		if got := buffer.markCount; got != 0 {
			t.Fatalf("markCount = %d, want 0 after clearing every mark", got)
		}
		if buffer.denseMarks != nil {
			t.Fatal("denseMarks = non-nil, want marks dropped once empty")
		}
	})

	t.Run("should_drop_sparse_marks_when_the_last_mark_is_cleared", func(t *testing.T) {
		buffer := NewBuffer(8, 1)
		buffer.marks = map[int]string{0: "x"}
		buffer.markCount = 1

		buffer.clearMark(0)

		if got := buffer.markCount; got != 0 || buffer.marks != nil {
			t.Fatalf("markCount = %d marks = %v, want dropped", got, buffer.marks)
		}
	})

	t.Run("should_drop_marks_when_a_promoted_buffer_clears_its_last_cell", func(t *testing.T) {
		buffer := NewBuffer(4, 1)
		buffer.marks = map[int]string{0: "a", 1: "b", 2: "c"}
		buffer.markCount = 3
		buffer.promoteMarks()

		if got := buffer.markCount; got != 3 {
			t.Fatalf("markCount after promote = %d, want 3", got)
		}
		buffer.clearMarks()
		if got := buffer.markCount; got != 0 {
			t.Fatalf("markCount after clearMarks = %d, want 0", got)
		}
	})

	t.Run("should_ignore_promoting_a_buffer_with_no_cells", func(t *testing.T) {
		buffer := NewBuffer(0, 0)
		buffer.marks = map[int]string{0: "x"}

		buffer.promoteMarks()

		if buffer.denseMarks != nil {
			t.Fatal("denseMarks = non-nil, want promote skipped for an empty cell slice")
		}
	})

	t.Run("should_ignore_copying_marks_from_itself", func(t *testing.T) {
		buffer := NewBuffer(2, 1)
		buffer.marks = map[int]string{0: "x"}
		buffer.markCount = 1

		buffer.copyMarks(buffer)

		if got := buffer.MarksAt(0, 0); got != "x" {
			t.Fatalf("MarksAt(0,0) = %q, want the mark kept", got)
		}
	})

	t.Run("should_copy_dense_marks_into_a_dense_buffer_of_the_same_size", func(t *testing.T) {
		source := NewBuffer(4, 1)
		source.marks = map[int]string{0: "a", 1: "b", 2: "c"}
		source.markCount = 3
		source.promoteMarks()
		target := NewBuffer(4, 1)
		target.denseMarks = []string{"old", "", "", ""}

		target.copyMarks(source)

		if got := target.MarksAt(0, 0); got != "a" {
			t.Fatalf("MarksAt(0,0) = %q, want copied a", got)
		}
		if got := target.MarksAt(1, 0); got != "b" {
			t.Fatalf("MarksAt(1,0) = %q, want copied b", got)
		}
		if got := target.markCount; got != 3 {
			t.Fatalf("markCount = %d, want 3", got)
		}
	})

	t.Run("should_recount_marks_when_copying_a_dense_source_into_a_larger_buffer", func(t *testing.T) {
		source := NewBuffer(2, 1)
		source.marks = map[int]string{0: "a", 1: "b"}
		source.markCount = 2
		source.promoteMarks()
		target := NewBuffer(4, 1)

		target.copyMarks(source)

		if got := target.markCount; got != 2 {
			t.Fatalf("markCount = %d, want 2 after recounting", got)
		}
		if got := target.MarksAt(1, 0); got != "b" {
			t.Fatalf("MarksAt(1,0) = %q, want copied b", got)
		}
	})

	t.Run("should_clear_dense_marks_when_copying_a_sparse_source", func(t *testing.T) {
		source := NewBuffer(4, 1)
		source.marks = map[int]string{0: "a"}
		source.markCount = 1
		target := NewBuffer(4, 1)
		target.denseMarks = []string{"old", "old", "", ""}

		target.copyMarks(source)

		if target.denseMarks != nil {
			t.Fatal("denseMarks = non-nil, want switched to sparse marks")
		}
		if got := target.MarksAt(0, 0); got != "a" {
			t.Fatalf("MarksAt(0,0) = %q, want copied a", got)
		}
	})

	t.Run("should_clear_existing_sparse_marks_before_copying", func(t *testing.T) {
		source := NewBuffer(4, 1)
		source.marks = map[int]string{0: "a"}
		source.markCount = 1
		target := NewBuffer(4, 1)
		target.marks = map[int]string{2: "stale"}
		target.markCount = 1

		target.copyMarks(source)

		if got := target.MarksAt(2, 0); got != "" {
			t.Fatalf("MarksAt(2,0) = %q, want the stale mark cleared", got)
		}
		if got := target.MarksAt(0, 0); got != "a" {
			t.Fatalf("MarksAt(0,0) = %q, want copied a", got)
		}
	})

	t.Run("should_drop_marks_when_the_copied_source_has_no_marks", func(t *testing.T) {
		source := NewBuffer(4, 1)
		target := NewBuffer(4, 1)
		target.marks = map[int]string{0: "old"}
		target.markCount = 1

		target.copyMarks(source)

		if target.marks != nil || target.markCount != 0 {
			t.Fatalf("marks = %v count = %d, want dropped", target.marks, target.markCount)
		}
	})

	t.Run("should_trim_dense_marks_to_a_limit_beyond_the_cell_count", func(t *testing.T) {
		buffer := NewBuffer(2, 1)
		buffer.marks = map[int]string{0: "a", 1: "b"}
		buffer.markCount = 2
		buffer.promoteMarks()

		buffer.trimMarks(100)

		if got := buffer.markCount; got != 2 {
			t.Fatalf("markCount = %d, want 2 kept when the limit covers the cells", got)
		}
	})

	t.Run("should_trim_dense_marks_and_drop_them_when_everything_is_cut", func(t *testing.T) {
		buffer := NewBuffer(2, 1)
		buffer.marks = map[int]string{0: "a", 1: "b"}
		buffer.markCount = 2
		buffer.promoteMarks()

		buffer.trimMarks(0)

		if got := buffer.markCount; got != 0 {
			t.Fatalf("markCount = %d, want 0 after trimming every cell", got)
		}
		if buffer.denseMarks != nil {
			t.Fatal("denseMarks = non-nil, want dropped after trimming every cell")
		}
	})

	t.Run("should_drop_sparse_marks_when_trimming_removes_all_of_them", func(t *testing.T) {
		buffer := NewBuffer(4, 1)
		buffer.marks = map[int]string{0: "a"}
		buffer.markCount = 1

		buffer.trimMarks(0)

		if buffer.marks != nil || buffer.markCount != 0 {
			t.Fatalf("marks = %v count = %d, want dropped", buffer.marks, buffer.markCount)
		}
	})

	t.Run("should_write_spaces_for_an_empty_rune_cell_in_Lines", func(t *testing.T) {
		buffer := NewBuffer(2, 1)
		buffer.cells[0] = rawCell{}

		if got := buffer.Lines()[0]; got != "  " {
			t.Fatalf("Lines()[0] = %q, want two spaces", got)
		}
	})

	t.Run("should_ignore_resetting_a_cell_outside_the_buffer", func(t *testing.T) {
		buffer := NewBuffer(2, 1)

		buffer.resetCell(5, 0)

		if got := buffer.Cell(0, 0).Rune; got != ' ' {
			t.Fatalf("Cell(0,0) = %q, want untouched", got)
		}
	})

	t.Run("should_grow_extents_when_truncate_has_fewer_rows_cached", func(t *testing.T) {
		buffer := NewBuffer(2, 2)
		buffer.extents = buffer.extents[:1]

		buffer.Truncate(0)

		if got := len(buffer.extents); got != 0 {
			t.Fatalf("len(extents) = %d, want 0 for a zero-height buffer", got)
		}
	})

	t.Run("should_resize_a_prepared_buffer_to_a_new_size", func(t *testing.T) {
		buffer := NewBuffer(2, 1)
		buffer.Prepare(nil, 2, 1)

		buffer.Prepare(nil, 3, 2)

		if got := buffer.Size(); got != (element.Size{Width: 3, Height: 2}) {
			t.Fatalf("Size() = %v, want {3 2}", got)
		}
		if got := buffer.Cell(2, 1); got.Rune != 0 {
			t.Fatalf("Cell(2,1) = %+v, want the zero cell of a newly allocated grid", got)
		}
	})

	t.Run("should_ignore_changed_bits_beyond_the_cell_count", func(t *testing.T) {
		buffer := NewBuffer(2, 1)
		buffer.Prepare(nil, 2, 1)
		buffer.changed = append(buffer.changed, 0b111)

		buffer.computeDirty(nil)

		if got := buffer.rowDirty(0); got {
			t.Fatal("rowDirty(0) = true, want false when only out-of-range bits are set", got)
		}
	})
}

func TestBufferMarkPaintedRange(t *testing.T) {
	t.Run("should_ignore_a_range_on_an_untracked_buffer", func(t *testing.T) {
		buffer := NewBuffer(4, 1)

		buffer.markPaintedRange(0, 2)

		if buffer.painted != nil {
			t.Fatalf("painted = %v, want nil on an untracked buffer", buffer.painted)
		}
	})

	t.Run("should_record_every_cell_of_a_range", func(t *testing.T) {
		buffer := NewBuffer(4, 1)
		buffer.Prepare(nil, 4, 1)

		buffer.markPaintedRange(1, 2)

		if buffer.painted[0]&(1<<1) == 0 || buffer.painted[0]&(1<<2) == 0 {
			t.Fatalf("painted = %b, want cells 1 and 2 marked", buffer.painted[0])
		}
	})
}

func TestRegionUnionEdges(t *testing.T) {
	t.Run("should_report_no_union_for_rects_that_do_not_touch", func(t *testing.T) {
		if _, ok := unionRects(element.Rect{X: 0, Y: 0, Width: 1, Height: 1}, element.Rect{X: 5, Y: 5, Width: 1, Height: 1}); ok {
			t.Fatal("unionRects() ok = true, want false for separate rects")
		}
	})

	t.Run("should_take_the_other_width_when_the_first_is_zero_wide", func(t *testing.T) {
		got, ok := unionRects(element.Rect{X: 2, Y: 0, Width: 0, Height: 1}, element.Rect{X: 0, Y: 0, Width: 4, Height: 1})

		want := element.Rect{X: 0, Y: 0, Width: 4, Height: 1}
		if !ok || got != want {
			t.Fatalf("unionRects() = %v, %v, want %v", got, ok, want)
		}
	})

	t.Run("should_take_the_first_width_when_the_second_is_zero_wide", func(t *testing.T) {
		got, ok := unionRects(element.Rect{X: 0, Y: 0, Width: 4, Height: 1}, element.Rect{X: 2, Y: 0, Width: 0, Height: 1})

		want := element.Rect{X: 0, Y: 0, Width: 4, Height: 1}
		if !ok || got != want {
			t.Fatalf("unionRects() = %v, %v, want %v", got, ok, want)
		}
	})

	t.Run("should_take_the_other_height_when_the_first_is_zero_tall", func(t *testing.T) {
		got, ok := unionRects(element.Rect{X: 0, Y: 2, Width: 1, Height: 0}, element.Rect{X: 0, Y: 0, Width: 1, Height: 4})

		want := element.Rect{X: 0, Y: 0, Width: 1, Height: 4}
		if !ok || got != want {
			t.Fatalf("unionRects() = %v, %v, want %v", got, ok, want)
		}
	})

	t.Run("should_take_the_first_height_when_the_second_is_zero_tall", func(t *testing.T) {
		got, ok := unionRects(element.Rect{X: 0, Y: 0, Width: 1, Height: 4}, element.Rect{X: 0, Y: 2, Width: 1, Height: 0})

		want := element.Rect{X: 0, Y: 0, Width: 1, Height: 4}
		if !ok || got != want {
			t.Fatalf("unionRects() = %v, %v, want %v", got, ok, want)
		}
	})
}

func TestSelectionColumnClamps(t *testing.T) {
	t.Run("should_report_no_columns_when_the_row_is_outside_the_bounds", func(t *testing.T) {
		selection := Selection{
			Anchor: element.Point{X: 0, Y: 0},
			Focus:  element.Point{X: 0, Y: 2},
			Bounds: element.Rect{X: 0, Y: 0, Width: 4, Height: 1},
		}

		if _, _, ok := selection.columns(1, element.Point{X: 0, Y: 0}, element.Point{X: 0, Y: 2}, 10, 10); ok {
			t.Fatal("columns(1) ok = true, want false outside the bounds")
		}
	})

	t.Run("should_clamp_to_an_empty_range_when_the_anchor_starts_past_the_end", func(t *testing.T) {
		selection := Selection{
			Anchor: element.Point{X: 8, Y: 0},
			Focus:  element.Point{X: 9, Y: 0},
			Bounds: element.Rect{X: 0, Y: 0, Width: 4, Height: 1},
		}

		from, to, ok := selection.columns(0, element.Point{X: 8, Y: 0}, element.Point{X: 9, Y: 0}, 10, 10)
		if !ok || from != 4 || to != 4 {
			t.Fatalf("columns(0) = %d, %d, %v, want 4, 4, true", from, to, ok)
		}
	})

	t.Run("should_skip_empty_rows_in_damage", func(t *testing.T) {
		selection := Selection{
			Anchor: element.Point{X: 8, Y: 0},
			Focus:  element.Point{X: 9, Y: 0},
			Bounds: element.Rect{X: 0, Y: 0, Width: 4, Height: 1},
		}

		if got := selection.Damage(nil); len(got) != 0 {
			t.Fatalf("Damage() = %v, want no rects for an empty row", got)
		}
	})
}

func TestWriterRemainingBranches(t *testing.T) {
	t.Run("should_return_a_stream_error_when_a_full_delta_span_fails", func(t *testing.T) {
		writer := NewWriter(refusingRenderWriter{}, false)
		next := NewBuffer(2, 1)
		next.Set(0, 0, 'a', style.Style{})

		err := writer.WriteDelta(nil, next, FrameDelta{})

		if !errors.Is(err, errRenderRefused) {
			t.Fatalf("WriteDelta() error = %v, want %v", err, errRenderRefused)
		}
	})

	t.Run("should_return_a_stream_error_when_a_row_in_a_different_size_fails", func(t *testing.T) {
		writer := NewWriter(refusingRenderWriter{}, false)
		previous := NewBuffer(2, 1)
		next := NewBuffer(3, 2)

		err := writer.WriteWindow(previous, next, 0)

		if !errors.Is(err, errRenderRefused) {
			t.Fatalf("WriteWindow() error = %v, want %v", err, errRenderRefused)
		}
	})

	t.Run("should_return_a_stream_error_when_an_untracked_span_fails", func(t *testing.T) {
		writer := NewWriter(refusingRenderWriter{}, false)
		previous := NewBuffer(2, 1)
		next := NewBuffer(2, 1)
		next.Set(0, 0, 'a', style.Style{})

		err := writer.WriteWindow(previous, next, 0)

		if !errors.Is(err, errRenderRefused) {
			t.Fatalf("WriteWindow() error = %v, want %v", err, errRenderRefused)
		}
	})

	t.Run("should_skip_a_row_not_in_the_delta_region", func(t *testing.T) {
		var out strings.Builder
		writer := NewWriter(&out, false)
		previous := NewBuffer(3, 2)
		next := NewBuffer(3, 2)
		next.Set(0, 1, 'b', style.Style{})
		delta := FrameDelta{Region: Region{rects: []element.Rect{{X: 0, Y: 1, Width: 1, Height: 1}}, clips: true, width: 3, height: 2}}

		if err := writer.WriteDelta(previous, next, delta); err != nil {
			t.Fatalf("WriteDelta() error = %v, want nil", err)
		}
		if !strings.Contains(out.String(), "b") {
			t.Fatalf("output = %q, want the damaged row written", out.String())
		}
	})

	t.Run("should_skip_a_row_with_no_bounds_in_the_delta_region", func(t *testing.T) {
		var out strings.Builder
		writer := NewWriter(&out, false)
		previous := NewBuffer(3, 1)
		next := NewBuffer(3, 1)
		delta := FrameDelta{Region: Region{rects: []element.Rect{{X: 0, Y: 1, Width: 1, Height: 1}}, clips: true, width: 3, height: 1}}

		if err := writer.WriteDelta(previous, next, delta); err != nil {
			t.Fatalf("WriteDelta() error = %v, want nil", err)
		}
		if out.String() != "" {
			t.Fatalf("output = %q, want nothing", out.String())
		}
	})

	t.Run("should_return_false_for_a_row_outside_the_region", func(t *testing.T) {
		region := Region{rects: []element.Rect{{X: 0, Y: 0, Width: 1, Height: 1}}, clips: true, width: 3, height: 3}

		if rowInRegion(region, 2) {
			t.Fatal("rowInRegion(2) = true, want false")
		}
	})

	t.Run("should_report_no_bounds_for_a_row_outside_the_region", func(t *testing.T) {
		region := Region{rects: []element.Rect{{X: 0, Y: 0, Width: 1, Height: 1}}, clips: true, width: 3, height: 3}

		first, last := rowBoundsInRegion(region, 2)
		if first != -1 || last != -1 {
			t.Fatalf("rowBoundsInRegion(2) = %d, %d, want -1, -1", first, last)
		}
	})

	t.Run("should_reset_the_cursor_for_a_zero_width_frame", func(t *testing.T) {
		writer := &Writer{col: 3, wrapped: true}

		writer.finishSpan(3, 0)

		if writer.col != 0 || writer.wrapped {
			t.Fatalf("finishSpan(3, 0) left col %d wrapped %v, want 0 false", writer.col, writer.wrapped)
		}
	})

	t.Run("should_keep_blank_cells_when_the_new_row_extends_past_the_span", func(t *testing.T) {
		next := NewBuffer(4, 1)
		next.Set(2, 0, 'a', style.Style{})
		span := Span{Y: 0, X: 0, Cells: next.cells[0:2]}

		cells, _ := trimDeltaSpan(nil, next, span, []int{0})
		if len(cells) != 2 {
			t.Fatalf("len(cells) = %d, want 2", len(cells))
		}
	})

	t.Run("should_use_the_cup_sequence_when_it_is_shorter_than_a_relative_move", func(t *testing.T) {
		writer := NewWriter(&strings.Builder{}, false)
		writer.row = 0
		writer.col = 0

		err := writer.move(40, 80)
		if err != nil {
			t.Fatalf("move() error = %v, want nil", err)
		}
		if !strings.HasPrefix(string(writer.frame), "\x1b[41;81H") {
			t.Fatalf("frame = %q, want the absolute position sequence", string(writer.frame))
		}
	})

	t.Run("should_reuse_a_cached_style_sequence", func(t *testing.T) {
		writer := NewWriter(&strings.Builder{}, false)
		red := style.Style{Fg: style.Red}

		first := writer.sgrSequence(style.Style{}, red)
		second := writer.sgrSequence(style.Style{}, red)

		if first != "\x1b[31m" || second != first {
			t.Fatalf("sgrSequence() = %q then %q, want the cached \x1b[31m", first, second)
		}
	})

	t.Run("should_reset_when_a_style_change_has_no_sequence", func(t *testing.T) {
		writer := NewWriter(&strings.Builder{}, false)
		red := style.Style{Fg: style.Red}

		if got := writer.sgrSequence(red, red); got != resetStyle {
			t.Fatalf("sgrSequence(same, same) = %q, want %q", got, resetStyle)
		}
	})

	t.Run("should_keep_a_marked_blank_tail_in_trimSpan", func(t *testing.T) {
		previous := NewBuffer(4, 1)
		next := NewBuffer(4, 1)
		next.SetCluster(2, 0, ' ', "\u0305", style.Style{})
		span := Span{Y: 0, X: 0, Cells: next.cells[0:4]}

		cells, _ := trimSpan(previous, next, span)
		if len(cells) < 3 {
			t.Fatalf("len(cells) = %d, want the marked blank at 2 kept", len(cells))
		}
	})

	t.Run("should_skip_wide_cells_in_WriteAll", func(t *testing.T) {
		frame := NewBuffer(4, 1)
		frame.SetCluster(0, 0, '界', "", style.Style{})
		var out strings.Builder
		writer := NewWriter(&out, true)

		if err := writer.WriteAll(frame, 0); err != nil {
			t.Fatalf("WriteAll() error = %v, want nil", err)
		}
		if !strings.Contains(out.String(), "界") {
			t.Fatalf("output = %q, want the wide rune", out.String())
		}
	})
}

func TestScreenHelperBranches(t *testing.T) {
	t.Run("should_report_no_bounds_for_a_row_in_a_full_region", func(t *testing.T) {
		region := FullRegion(4, 3)

		first, last := rowBoundsInRegion(region, 1)
		if first != 0 || last != 3 {
			t.Fatalf("rowBoundsInRegion(full, 1) = %d, %d, want 0, 3", first, last)
		}
	})

	t.Run("should_treat_a_zero_width_region_as_full_rows", func(t *testing.T) {
		region := Region{clips: true}

		if !rowInRegion(region, 5) {
			t.Fatal("rowInRegion(0-width region, 5) = false, want true")
		}
		first, last := rowBoundsInRegion(region, 5)
		if first != 0 || last != -1 {
			t.Fatalf("rowBoundsInRegion(0-width region, 5) = %d, %d, want 0, -1", first, last)
		}
	})
}
