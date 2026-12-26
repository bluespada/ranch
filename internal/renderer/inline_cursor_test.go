package renderer_test

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/style"
)

// TestInlineCursorAfterAbsoluteWrite pins that an inline writer tracks rows
// relative to the block's first row after a write that addressed an absolute
// screen row, so the next ShowCursorAt moves from the parked row instead of
// jumping by the whole screen offset.
func TestInlineCursorAfterAbsoluteWrite(t *testing.T) {
	t.Run("should_show_the_cursor_relative_to_the_parked_row_after_WriteAll", func(t *testing.T) {
		frame := renderer.NewBuffer(2, 2)
		frame.Set(0, 0, 'a', style.Style{})
		var out strings.Builder
		writer := renderer.NewWriter(&out, true)
		if err := writer.WriteAll(frame, 6); err != nil {
			t.Fatalf("WriteAll() error = %v, want nil", err)
		}
		out.Reset()

		if err := writer.ShowCursorAt(1, 0); err != nil {
			t.Fatalf("ShowCursorAt() error = %v, want nil", err)
		}
		const want = "\x1b[1B\x1b[?25h"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_show_the_cursor_relative_to_the_parked_row_after_WriteRowsAt", func(t *testing.T) {
		frame := renderer.NewBuffer(2, 2)
		frame.Set(0, 0, 'a', style.Style{})
		var out strings.Builder
		writer := renderer.NewWriter(&out, true)
		if err := writer.WriteRowsAt(frame, 0, 2, 6); err != nil {
			t.Fatalf("WriteRowsAt() error = %v, want nil", err)
		}
		out.Reset()

		if err := writer.ShowCursorAt(1, 0); err != nil {
			t.Fatalf("ShowCursorAt() error = %v, want nil", err)
		}
		const want = "\x1b[1B\x1b[?25h"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})
}
