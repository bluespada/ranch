package renderer_test

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/style"
)

// fiveLineBuffers returns an empty and a filled buffer of five one-letter rows, so a test
// can ask for the rows that sit below an offset.
func fiveLineBuffers() (*renderer.Buffer, *renderer.Buffer) {
	previous := renderer.NewBuffer(4, 5)
	next := renderer.NewBuffer(4, 5)
	for y, r := range []rune{'a', 'b', 'c', 'd', 'e'} {
		next.Set(0, y, r, style.Style{})
	}
	return previous, next
}

func TestWriteWindow(t *testing.T) {
	t.Run("should_write_only_the_rows_on_screen_when_the_buffer_is_taller", func(t *testing.T) {
		previous, next := fiveLineBuffers()
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)

		err := writer.WriteWindow(previous, next, 3)

		if err != nil {
			t.Fatalf("WriteWindow() error = %v, want nil", err)
		}
		const want = "\x1b[1;1Hd\x1b[2;1He"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_write_every_row_when_nothing_scrolled_away", func(t *testing.T) {
		previous, next := fiveLineBuffers()
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)

		err := writer.WriteWindow(previous, next, 0)

		if err != nil {
			t.Fatalf("WriteWindow() error = %v, want nil", err)
		}
		const want = "\x1b[1;1Ha\x1b[2;1Hb\x1b[3;1Hc\x1b[4;1Hd\x1b[5;1He"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_write_nothing_when_only_scrolled_away_rows_changed", func(t *testing.T) {
		previous, next := fiveLineBuffers()
		var out strings.Builder
		writer := renderer.NewWriter(&out, true)

		err := writer.WriteWindow(previous, next, 5)

		if err != nil {
			t.Fatalf("WriteWindow() error = %v, want nil", err)
		}
		if out.String() != "" {
			t.Fatalf("output = %q, want nothing", out.String())
		}
	})
}
