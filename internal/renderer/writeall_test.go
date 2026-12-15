package renderer_test

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/style"
)

// TestWriteAll pins how a whole frame is printed again after a width change: every row in
// order, separated by newlines so a taller-than-screen frame scrolls, and the cursor left
// on the row the block starts on.
func TestWriteAll(t *testing.T) {
	t.Run("should_print_every_row_and_park_the_cursor_on_the_first_row", func(t *testing.T) {
		frame := renderer.NewBuffer(3, 2)
		frame.Set(0, 0, 'a', style.Style{})
		frame.Set(1, 0, 'b', style.Style{})
		frame.Set(0, 1, 'c', style.Style{})
		var out strings.Builder
		writer := renderer.NewWriter(&out, true)

		err := writer.WriteAll(frame, 0)

		if err != nil {
			t.Fatalf("WriteAll() error = %v, want nil", err)
		}
		const want = "ab\r\nc\x1b[1;1H"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_skip_the_blank_tail_of_a_row", func(t *testing.T) {
		frame := renderer.NewBuffer(6, 1)
		frame.Set(0, 0, 'a', style.Style{})
		var out strings.Builder
		writer := renderer.NewWriter(&out, true)

		err := writer.WriteAll(frame, 0)

		if err != nil {
			t.Fatalf("WriteAll() error = %v, want nil", err)
		}
		const want = "a\x1b[1;1H"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_park_the_cursor_on_the_row_it_is_given", func(t *testing.T) {
		frame := renderer.NewBuffer(3, 3)
		frame.Set(0, 0, 'a', style.Style{})
		var out strings.Builder
		writer := renderer.NewWriter(&out, true)

		err := writer.WriteAll(frame, 2)

		if err != nil {
			t.Fatalf("WriteAll() error = %v, want nil", err)
		}
		const want = "a\r\n\r\n\x1b[3;1H"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})
}

func TestWriteAllClosesHyperlink(t *testing.T) {
	var out strings.Builder
	writer := renderer.NewWriter(&out, false)
	buffer := renderer.NewBuffer(2, 1)
	buffer.Set(0, 0, 'a', style.Style{Link: "https://x.test"})
	if err := writer.WriteAll(buffer, 0); err != nil {
		t.Fatalf("WriteAll() error = %v, want nil", err)
	}
	if !strings.HasSuffix(out.String(), "\x1b]8;;\x1b\\\x1b[1;1H") {
		t.Fatalf("output = %q, want the hyperlink closed before parking", out.String())
	}
}
