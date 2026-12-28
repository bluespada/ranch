package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

// TestInlineRevalidate pins what a rebuild that changes rows already printed
// costs: the scrollback holds the old rows, so the frame is cleared and printed
// whole again, the way a width change reprints it.
func TestInlineRevalidate(t *testing.T) {
	t.Run("should_clear_and_print_the_whole_frame_when_revalidated", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)

		firstErr := engine.draw(func(Frame) element.Element { return column("a", "b", "c") })
		_ = engine.term.Flush()
		before := out.String()
		engine.RequestReflow()
		secondErr := engine.draw(func(Frame) element.Element { return column("A", "b", "c") })
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		delta := out.String()[len(before):]
		clear := eraseScreen + cursorHome + eraseScrollback
		if !strings.HasPrefix(delta, clear) {
			t.Fatalf("frame delta = %q, want it prefixed with %q", delta, clear)
		}
		for _, row := range []string{"A", "b", "c"} {
			if !strings.Contains(delta, row) {
				t.Fatalf("frame delta = %q, want row %q printed again", delta, row)
			}
		}
		if engine.reflow {
			t.Fatal("reflow = true after the frame, want it consumed")
		}
	})
}
