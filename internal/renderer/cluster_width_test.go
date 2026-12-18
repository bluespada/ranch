package renderer_test

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/style"
)

func TestClusterWidthFromMarks(t *testing.T) {
	t.Run("should_mark_the_continuation_when_marks_widen_the_base_rune", func(t *testing.T) {
		buffer := renderer.NewBuffer(4, 1)
		buffer.SetCluster(0, 0, '❤', "\uFE0F", style.Style{})
		if !buffer.Cell(1, 0).Wide {
			t.Fatalf("cell 1 Wide = false, want true for the variation selector cluster")
		}
	})

	t.Run("should_clear_the_continuation_when_a_widened_cluster_is_overwritten", func(t *testing.T) {
		buffer := renderer.NewBuffer(4, 1)
		buffer.SetCluster(0, 0, '❤', "\uFE0F", style.Style{})
		buffer.Set(0, 0, 'a', style.Style{})
		if buffer.Cell(1, 0).Wide {
			t.Fatalf("cell 1 Wide = true after overwriting the cluster, want false")
		}
		if got := buffer.Cell(1, 0).Rune; got != ' ' {
			t.Fatalf("cell 1 rune = %q, want a blank", got)
		}
	})

	t.Run("should_keep_marks_when_an_unchanged_cluster_is_repainted", func(t *testing.T) {
		previous := renderer.NewBuffer(2, 1)
		previous.Prepare(nil, 2, 1)
		previous.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		previous.FinishFrame(nil)
		next := renderer.NewBuffer(2, 1)
		next.Prepare(previous, 2, 1)
		next.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		next.FinishFrame(previous)
		if got := next.MarksAt(0, 0); got != "\u0305" {
			t.Fatalf("MarksAt(0,0) after repaint = %q, want the marks", got)
		}
	})

	t.Run("should_emit_the_cluster_bytes_without_a_gap_cell", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(4, 1)
		next := renderer.NewBuffer(4, 1)
		next.SetCluster(0, 0, '❤', "\uFE0F", style.Style{})
		next.Set(2, 0, 'x', style.Style{})
		if err := writer.Write(previous, next); err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		if !strings.Contains(out.String(), "❤\uFE0Fx") {
			t.Fatalf("output = %q, want the cluster followed by x", out.String())
		}
	})
}
