package renderer_test

import (
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/style"
)

func TestDiff(t *testing.T) {
	t.Run("should_return_no_spans_when_buffers_match", func(t *testing.T) {
		previous := renderer.NewBuffer(5, 2)
		next := renderer.NewBuffer(5, 2)

		got := renderer.Diff(previous, next)

		if len(got) != 0 {
			t.Fatalf("Diff() = %+v, want no spans", got)
		}
	})

	t.Run("should_report_one_span_when_single_cell_changes", func(t *testing.T) {
		previous := renderer.NewBuffer(5, 1)
		next := renderer.NewBuffer(5, 1)
		next.Set(1, 0, 'h', style.Style{})

		got := renderer.Diff(previous, next)

		if len(got) != 1 {
			t.Fatalf("Diff() returned %d spans, want 1", len(got))
		}
		if got[0].X != 1 || got[0].Y != 0 {
			t.Fatalf("span origin = (%d,%d), want (1,0)", got[0].X, got[0].Y)
		}
		if len(got[0].Cells) != 1 || got[0].Cells[0].Rune != 'h' {
			t.Fatalf("span cells = %+v, want one cell with rune 'h'", got[0].Cells)
		}
	})

	t.Run("should_report_span_when_only_style_changes", func(t *testing.T) {
		previous := renderer.NewBuffer(5, 1)
		previous.Set(0, 0, 'x', style.Style{})
		next := renderer.NewBuffer(5, 1)
		next.Set(0, 0, 'x', style.Style{Fg: style.Red})

		got := renderer.Diff(previous, next)

		if len(got) != 1 {
			t.Fatalf("Diff() returned %d spans, want 1", len(got))
		}
		if got[0].Cells[0].Fg != style.Red {
			t.Fatalf("span cell foreground = %v, want %v", got[0].Cells[0].Fg, style.Red)
		}
	})

	t.Run("should_report_one_span_per_row_when_several_rows_change", func(t *testing.T) {
		previous := renderer.NewBuffer(5, 3)
		next := renderer.NewBuffer(5, 3)
		next.Set(0, 0, 'a', style.Style{})
		next.Set(0, 2, 'c', style.Style{})

		got := renderer.Diff(previous, next)

		if len(got) != 2 {
			t.Fatalf("Diff() returned %d spans, want 2", len(got))
		}
		if got[0].Y != 0 || got[1].Y != 2 {
			t.Fatalf("span rows = (%d,%d), want (0,2)", got[0].Y, got[1].Y)
		}
	})

	t.Run("should_report_every_row_when_buffer_sizes_differ", func(t *testing.T) {
		previous := renderer.NewBuffer(3, 2)
		next := renderer.NewBuffer(3, 3)

		got := renderer.Diff(previous, next)

		if len(got) != 3 {
			t.Fatalf("Diff() returned %d spans, want 3", len(got))
		}
		if got[0].Y != 0 || got[2].Y != 2 {
			t.Fatalf("span rows = (%d..%d), want (0..2)", got[0].Y, got[2].Y)
		}
	})

	t.Run("should_not_allocate_when_the_same_buffer_is_diffed_again", func(t *testing.T) {
		previous := renderer.NewBuffer(10, 4)
		next := renderer.NewBuffer(10, 4)
		next.Set(2, 1, 'x', style.Style{})
		if got := renderer.Diff(previous, next); len(got) != 1 {
			t.Fatalf("warmup Diff() returned %d spans, want 1", len(got))
		}

		allocs := testing.AllocsPerRun(100, func() {
			if got := renderer.Diff(previous, next); len(got) != 1 {
				t.Fatalf("Diff() returned %d spans, want 1", len(got))
			}
		})

		if allocs != 0 {
			t.Fatalf("repeated Diff() allocated %v times, want 0", allocs)
		}
	})
}
