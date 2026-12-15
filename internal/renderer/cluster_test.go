package renderer_test

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/style"
)

// A cell can carry zero-width marks after its base rune, which is how a Kitty
// placeholder cell names its row. The writer has to emit them before the next
// cell, and the diff has to treat a different mark set as a changed cell.
func TestWriterCluster(t *testing.T) {
	t.Run("should_write_marks_after_the_base_rune", func(t *testing.T) {
		previous := renderer.NewBuffer(3, 1)
		next := renderer.NewBuffer(3, 1)
		next.SetCluster(0, 0, '\U0010EEEE', "\u0305\u0305", style.Style{Fg: style.RGB(1, 2, 3)})
		next.SetCluster(1, 0, '\U0010EEEE', "", style.Style{Fg: style.RGB(1, 2, 3)})
		next.SetCluster(2, 0, '\U0010EEEE', "", style.Style{Fg: style.RGB(1, 2, 3)})
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)

		if err := writer.Write(previous, next); err != nil {
			t.Fatalf("Write() error = %v", err)
		}

		if !strings.Contains(out.String(), "\U0010EEEE\u0305\u0305") {
			t.Fatalf("output %q does not carry the marks after the base rune", out.String())
		}
		if got := strings.Count(out.String(), "\U0010EEEE"); got != 3 {
			t.Fatalf("placeholder count = %d, want 3", got)
		}
	})

	t.Run("should_treat_a_changed_mark_set_as_a_changed_cell", func(t *testing.T) {
		previous := renderer.NewBuffer(1, 1)
		previous.SetCluster(0, 0, '\U0010EEEE', "\u0305", style.Style{})
		next := renderer.NewBuffer(1, 1)
		next.SetCluster(0, 0, '\U0010EEEE', "\u030D", style.Style{})
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)

		if err := writer.Write(previous, next); err != nil {
			t.Fatalf("Write() error = %v", err)
		}

		if !strings.Contains(out.String(), "\u030D") {
			t.Fatalf("output %q does not repaint the changed mark", out.String())
		}
	})

	t.Run("should_include_marks_in_lines", func(t *testing.T) {
		buffer := renderer.NewBuffer(2, 1)
		buffer.SetCluster(0, 0, 'a', "\u0305", style.Style{})
		buffer.SetCluster(1, 0, 'b', "", style.Style{})

		if got := buffer.Lines()[0]; got != "a\u0305b" {
			t.Fatalf("Lines()[0] = %q, want %q", got, "a\u0305b")
		}
	})
}
