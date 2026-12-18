package renderer_test

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestBufferMarksLifecycle(t *testing.T) {
	t.Run("should_clear_marks_when_cell_is_overwritten_without_them", func(t *testing.T) {
		buffer := renderer.NewBuffer(3, 1)
		buffer.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		if got := buffer.MarksAt(0, 0); got != "\u0305" {
			t.Fatalf("MarksAt() = %q, want the marks", got)
		}
		buffer.Set(0, 0, 'b', style.Style{})
		if got := buffer.MarksAt(0, 0); got != "" {
			t.Fatalf("MarksAt() after Set = %q, want empty", got)
		}
		if got := buffer.Lines()[0]; strings.Contains(got, "\u0305") {
			t.Fatalf("Lines()[0] = %q, still carries the old mark", got)
		}
	})

	t.Run("should_copy_marks_when_preparing_a_frame", func(t *testing.T) {
		previous := renderer.NewBuffer(2, 1)
		previous.Prepare(nil, 2, 1)
		previous.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		previous.FinishFrame(nil)
		next := renderer.NewBuffer(2, 1)
		next.Prepare(previous, 2, 1)
		if got := next.MarksAt(0, 0); got != "\u0305" {
			t.Fatalf("MarksAt() after Prepare = %q, want copied marks", got)
		}
	})

	t.Run("should_clear_a_stale_cell_and_its_marks_in_finish_frame", func(t *testing.T) {
		previous := renderer.NewBuffer(2, 1)
		seed := renderer.NewBuffer(2, 1)
		previous.Prepare(seed, 2, 1)
		previous.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		previous.FinishFrame(seed)

		next := renderer.NewBuffer(2, 1)
		next.Prepare(previous, 2, 1)
		next.Set(1, 0, 'b', style.Style{})
		next.FinishFrame(previous)
		if got := next.MarksAt(0, 0); got != "" {
			t.Fatalf("MarksAt() after stale clear = %q, want empty", got)
		}
		if got := next.Cell(0, 0); got != (renderer.Cell{Rune: ' '}) {
			t.Fatalf("Cell() after stale clear = %+v, want blank", got)
		}
	})

	t.Run("should_clear_marks_on_clear_and_resize", func(t *testing.T) {
		buffer := renderer.NewBuffer(2, 1)
		buffer.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		buffer.Clear()
		if got := buffer.MarksAt(0, 0); got != "" {
			t.Fatalf("MarksAt() after Clear = %q, want empty", got)
		}
		buffer.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		buffer.Resize(1, 1)
		if got := buffer.MarksAt(0, 0); got != "" {
			t.Fatalf("MarksAt() after Resize = %q, want empty", got)
		}
	})

	t.Run("should_keep_marks_across_grow_and_trim_them_on_truncate", func(t *testing.T) {
		buffer := renderer.NewBuffer(2, 2)
		buffer.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		buffer.SetCluster(1, 1, 'b', "\u030D", style.Style{})
		buffer.Grow(3)
		if got := buffer.MarksAt(0, 0); got != "\u0305" {
			t.Fatalf("MarksAt(0,0) after Grow = %q, want preserved marks", got)
		}
		if got := buffer.MarksAt(1, 1); got != "\u030D" {
			t.Fatalf("MarksAt(1,1) after Grow = %q, want preserved marks", got)
		}
		if got := buffer.MarksAt(0, 2); got != "" {
			t.Fatalf("MarksAt(0,2) on the new row = %q, want empty", got)
		}
		buffer.Truncate(1)
		if got := buffer.MarksAt(0, 0); got != "\u0305" {
			t.Fatalf("MarksAt(0,0) after Truncate = %q, want preserved marks", got)
		}
		buffer.Grow(2)
		if got := buffer.MarksAt(1, 1); got != "" {
			t.Fatalf("MarksAt(1,1) after regrow = %q, want empty", got)
		}
	})

	t.Run("should_copy_dense_marks_when_preparing_a_frame", func(t *testing.T) {
		previous := renderer.NewBuffer(4, 1)
		previous.Prepare(nil, 4, 1)
		previous.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		previous.SetCluster(1, 0, 'b', "\u030D", style.Style{})
		previous.SetCluster(2, 0, 'c', "\u0301", style.Style{})
		previous.FinishFrame(nil)
		next := renderer.NewBuffer(4, 1)
		next.Prepare(previous, 4, 1)
		for x, want := range []string{"\u0305", "\u030D", "\u0301", ""} {
			if got := next.MarksAt(x, 0); got != want {
				t.Fatalf("MarksAt(%d,0) after dense Prepare = %q, want %q", x, got, want)
			}
		}
		next.Set(1, 0, 'z', style.Style{})
		if got := next.MarksAt(1, 0); got != "" {
			t.Fatalf("MarksAt(1,0) after overwrite = %q, want empty", got)
		}
	})

	t.Run("should_promote_dense_marks_and_keep_removing_them", func(t *testing.T) {
		buffer := renderer.NewBuffer(4, 1)
		buffer.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		buffer.SetCluster(1, 0, 'b', "\u030D", style.Style{})
		buffer.SetCluster(2, 0, 'c', "\u0301", style.Style{})
		for x, want := range []string{"\u0305", "\u030D", "\u0301", ""} {
			if got := buffer.MarksAt(x, 0); got != want {
				t.Fatalf("MarksAt(%d,0) = %q, want %q", x, got, want)
			}
		}
		buffer.Set(1, 0, 'z', style.Style{})
		if got := buffer.MarksAt(1, 0); got != "" {
			t.Fatalf("MarksAt(1,0) after overwrite = %q, want empty", got)
		}
		if got := buffer.MarksAt(2, 0); got != "\u0301" {
			t.Fatalf("MarksAt(2,0) after overwrite = %q, want kept", got)
		}
		buffer.Clear()
		if got := buffer.MarksAt(2, 0); got != "" {
			t.Fatalf("MarksAt(2,0) after Clear = %q, want empty", got)
		}
	})

	t.Run("should_count_a_marked_blank_cell_in_row_extent", func(t *testing.T) {
		buffer := renderer.NewBuffer(3, 1)
		buffer.SetCluster(0, 0, ' ', "\u0305", style.Style{})
		if got := buffer.RowExtent(0); got != 1 {
			t.Fatalf("RowExtent(0) = %d, want 1", got)
		}
		if got := buffer.MarksAt(9, 9); got != "" {
			t.Fatalf("MarksAt() outside the buffer = %q, want empty", got)
		}
	})

	t.Run("should_detect_a_mark_only_change_in_diff", func(t *testing.T) {
		previous := renderer.NewBuffer(1, 1)
		previous.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		next := renderer.NewBuffer(1, 1)
		next.SetCluster(0, 0, 'a', "\u030D", style.Style{})
		if spans := renderer.Diff(previous, next); len(spans) != 1 {
			t.Fatalf("Diff() returned %d spans, want 1 for a mark change", len(spans))
		}
		same := renderer.NewBuffer(1, 1)
		same.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		if spans := renderer.Diff(previous, same); len(spans) != 0 {
			t.Fatalf("Diff() returned %d spans, want 0 for equal marks", len(spans))
		}
	})

	t.Run("should_keep_marks_through_selection", func(t *testing.T) {
		buffer := renderer.NewBuffer(1, 1)
		buffer.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		selection := renderer.Selection{
			Anchor: element.Point{X: 0, Y: 0},
			Focus:  element.Point{X: 0, Y: 0},
		}
		if got := selection.Text(buffer); got != "a\u0305" {
			t.Fatalf("Selection.Text() = %q, want marks preserved", got)
		}
		selection.Highlight(buffer)
		if got := buffer.MarksAt(0, 0); got != "\u0305" {
			t.Fatalf("MarksAt() after Highlight = %q, want preserved marks", got)
		}
		if buffer.Cell(0, 0).Style.Attrs&style.Reverse == 0 {
			t.Fatal("Highlight did not reverse the selected cell")
		}
	})
}
