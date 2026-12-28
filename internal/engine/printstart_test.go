package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

// TestPrintStartInline pins what the first inline frame does when the content is taller than
// the screen: every row is printed from the cursor, so the rows that do not fit stay above the
// block in the terminal instead of being lost.
func TestPrintStartInline(t *testing.T) {
	t.Run("should_print_every_row_and_keep_the_block_on_the_first_row", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		engine.printStart = true
		engine.blockTop = 1

		err := engine.draw(func(Frame) element.Element {
			return column("a", "b", "c", "d", "e")
		})
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		const want = "a\r\nb\r\nc\r\nd\r\ne\x1b[1;1H"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
		if engine.blockTop != 0 {
			t.Fatalf("blockTop = %d, want 0", engine.blockTop)
		}
		if engine.reserved != 3 {
			t.Fatalf("reserved = %d, want 3", engine.reserved)
		}
		if engine.windowTop != 2 {
			t.Fatalf("windowTop = %d, want 2", engine.windowTop)
		}
	})

	t.Run("should_keep_the_block_at_the_cursor_when_the_frame_fits", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 5)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		engine.printStart = true
		engine.blockTop = 2

		err := engine.draw(func(Frame) element.Element { return column("a", "b") })
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		const want = "a\r\nb\x1b[3;1H"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
		if engine.blockTop != 2 {
			t.Fatalf("blockTop = %d, want 2", engine.blockTop)
		}
		if engine.reserved != 2 {
			t.Fatalf("reserved = %d, want 2", engine.reserved)
		}
	})

	t.Run("should_track_the_block_row_after_the_first_print_scrolls", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 5)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		engine.printStart = true
		engine.blockTop = 3

		err := engine.draw(func(Frame) element.Element {
			return column("a", "b", "c")
		})
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		const want = "a\r\nb\r\nc\x1b[3;1H"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
		if engine.blockTop != 2 {
			t.Fatalf("blockTop = %d, want 2 after the launch-row scroll", engine.blockTop)
		}
		if engine.reserved != 3 {
			t.Fatalf("reserved = %d, want 3", engine.reserved)
		}
	})

	t.Run("should_paint_nothing_on_the_frame_after_the_first_print", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		engine.printStart = true
		tree := func(Frame) element.Element { return column("a", "b", "c", "d", "e") }

		firstErr := engine.draw(tree)
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(tree)
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		if out.String() != before {
			t.Fatalf("second frame output = %q, want nothing to paint", out.String()[len(before):])
		}
	})
}
