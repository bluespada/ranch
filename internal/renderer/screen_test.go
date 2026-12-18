package renderer_test

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestWriterAbsolute(t *testing.T) {
	t.Run("should_position_cursor_when_writing_changed_cells", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(5, 1)
		next := renderer.NewBuffer(5, 1)
		next.Set(0, 0, 'h', style.Style{})
		next.Set(1, 0, 'i', style.Style{})

		err := writer.Write(previous, next)

		if err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		const want = "\x1b[1;1Hhi"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_emit_style_and_reset_when_cell_carries_a_style", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(3, 1)
		next := renderer.NewBuffer(3, 1)
		next.Set(0, 0, 'h', style.Style{Fg: style.Red})

		err := writer.Write(previous, next)

		if err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		const want = "\x1b[1;1H\x1b[31mh\x1b[0m"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_erase_line_when_row_content_shrinks", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(5, 1)
		for i, r := range "hello" {
			previous.Set(i, 0, r, style.Style{})
		}
		next := renderer.NewBuffer(5, 1)
		next.Set(0, 0, 'h', style.Style{})
		next.Set(1, 0, 'e', style.Style{})

		err := writer.Write(previous, next)

		if err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		const want = "\x1b[1;3H\x1b[K"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_skip_continuation_cell_when_rune_is_wide", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(4, 1)
		next := renderer.NewBuffer(4, 1)
		next.Set(0, 0, '日', style.Style{})

		err := writer.Write(previous, next)

		if err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		const want = "\x1b[1;1H日"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_encode_only_the_style_delta_between_cells", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(4, 1)
		next := renderer.NewBuffer(4, 1)
		bold := style.Style{Fg: style.Red, Attrs: style.Bold}
		next.Set(0, 0, 'a', bold)
		next.Set(1, 0, 'b', style.Style{Fg: style.Blue, Attrs: style.Bold})
		next.Set(2, 0, 'c', style.Style{Fg: style.Blue, Attrs: style.Italic})
		next.Set(3, 0, 'd', style.Style{})

		if err := writer.Write(previous, next); err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		const want = "\x1b[1;1H\x1b[1;31ma\x1b[34mb\x1b[22;3mc\x1b[0md"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_encode_the_same_frame_independently_of_writer_history", func(t *testing.T) {
		previous := renderer.NewBuffer(4, 2)
		next := renderer.NewBuffer(4, 2)
		next.Set(1, 0, 'x', style.Style{Fg: style.Red, Attrs: style.Bold})
		next.Set(2, 1, '日', style.Style{Bg: style.Blue})

		var freshOut strings.Builder
		fresh := renderer.NewWriter(&freshOut, false)
		if err := fresh.Write(previous, next); err != nil {
			t.Fatalf("fresh Write() error = %v, want nil", err)
		}

		var reusedOut strings.Builder
		reused := renderer.NewWriter(&reusedOut, false)
		noisePrevious := renderer.NewBuffer(3, 1)
		noiseNext := renderer.NewBuffer(3, 1)
		noiseNext.Set(0, 0, 'n', style.Style{Fg: style.Green})
		if err := reused.Write(noisePrevious, noiseNext); err != nil {
			t.Fatalf("noise Write() error = %v, want nil", err)
		}
		before := reusedOut.Len()
		if err := reused.Write(previous, next); err != nil {
			t.Fatalf("reused Write() error = %v, want nil", err)
		}
		delta := reusedOut.String()[before:]

		if delta != freshOut.String() {
			t.Fatalf("reused output = %q, want fresh output %q", delta, freshOut.String())
		}
	})

	t.Run("should_write_nothing_when_frames_match", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(4, 2)
		next := renderer.NewBuffer(4, 2)
		previous.Set(1, 1, 'x', style.Style{})
		next.Set(1, 1, 'x', style.Style{})

		err := writer.Write(previous, next)

		if err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		if out.String() != "" {
			t.Fatalf("output = %q, want no output", out.String())
		}
	})
}

func TestWriterInline(t *testing.T) {
	t.Run("should_move_relative_to_first_row_when_writing_inline", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, true)
		previous := renderer.NewBuffer(5, 2)
		next := renderer.NewBuffer(5, 2)
		next.Set(0, 1, 'o', style.Style{})
		next.Set(1, 1, 'k', style.Style{})

		err := writer.Write(previous, next)

		if err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		const want = "\x1b[1B\rok\x1b[1A\r"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_return_cursor_to_first_row_when_frame_ends", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, true)
		previous := renderer.NewBuffer(5, 3)
		next := renderer.NewBuffer(5, 3)
		next.Set(0, 0, 'a', style.Style{})
		next.Set(0, 2, 'c', style.Style{})

		err := writer.Write(previous, next)

		if err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		const want = "\ra\x1b[2B\rc\x1b[2A\r"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_move_from_the_last_column_after_a_span_fills_the_row", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, true)
		previous := renderer.NewBuffer(5, 2)
		next := renderer.NewBuffer(5, 2)
		next.Prepare(previous, 5, 2)
		next.SetRun(0, 0, 5, 'a', style.Style{})
		next.Set(2, 1, 'x', style.Style{})
		next.FinishFrame(previous)

		err := writer.WriteWindow(previous, next, 0)

		if err != nil {
			t.Fatalf("WriteWindow() error = %v, want nil", err)
		}
		const want = "\raaaaa\r\x1b[1B\x1b[2Cx\x1b[1A\r"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_move_from_the_last_column_when_a_delta_span_fills_the_row", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, true)
		previous := renderer.NewBuffer(5, 2)
		next := renderer.NewBuffer(5, 2)
		next.Prepare(previous, 5, 2)
		next.SetRun(0, 0, 5, 'a', style.Style{})
		next.Set(2, 1, 'x', style.Style{})
		next.FinishFrame(previous)
		delta, ok := next.FrameDelta(previous)
		if !ok {
			t.Fatalf("FrameDelta() = false, want a delta")
		}

		err := writer.WriteDelta(previous, next, delta)

		if err != nil {
			t.Fatalf("WriteDelta() error = %v, want nil", err)
		}
		const want = "\raaaaa\r\x1b[1B\x1b[2Cx\x1b[1A\r"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})
}

// TestWriterCellUpdates pins the promise that a frame is differential at cell
// level: a text change repaints the cells that changed, never a whole row.
func TestWriterCellUpdates(t *testing.T) {
	t.Run("should_paint_only_the_digit_when_text_changes_inside_a_border", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(5, 3)
		next := renderer.NewBuffer(5, 3)
		paint := func(buffer *renderer.Buffer, digit string) {
			buffer.Clear()
			box := element.Box{
				Style:    element.BoxStyle{Border: element.BorderOutline{}},
				Children: []element.Element{element.Text{Child: digit}},
			}
			box.Paint(element.NewPainter(buffer, element.Rect{Width: 5, Height: 3}))
		}
		paint(previous, "1")
		paint(next, "2")

		err := writer.Write(previous, next)

		if err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		const want = "\x1b[2;2H2"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_paint_nothing_when_only_the_frame_buffer_is_repainted", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(5, 3)
		next := renderer.NewBuffer(5, 3)
		paint := func(buffer *renderer.Buffer) {
			buffer.Clear()
			box := element.Box{
				Style:    element.BoxStyle{Border: element.BorderOutline{}},
				Children: []element.Element{element.Text{Child: "1"}},
			}
			box.Paint(element.NewPainter(buffer, element.Rect{Width: 5, Height: 3}))
		}
		paint(previous)
		paint(next)

		err := writer.Write(previous, next)

		if err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		if out.String() != "" {
			t.Fatalf("output = %q, want no output", out.String())
		}
	})
}

func TestWriterEraseResetsStyle(t *testing.T) {
	t.Run("should_reset_the_style_before_erasing_the_rest_of_the_row", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(5, 1)
		for i, r := range "hello" {
			previous.Set(i, 0, r, style.Style{})
		}
		next := renderer.NewBuffer(5, 1)
		link := style.Style{Fg: style.Blue, Attrs: style.Underline}
		next.Set(0, 0, 'h', link)
		next.Set(1, 0, 'i', link)

		if err := writer.Write(previous, next); err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		if !strings.Contains(out.String(), "\x1b[0m\x1b[K") {
			t.Fatalf("output = %q, want the style reset before the erase", out.String())
		}
	})
}

func TestWriterHyperlink(t *testing.T) {
	linked := func(text, href string, width int) *renderer.Buffer {
		buffer := renderer.NewBuffer(width, 1)
		for i, r := range text {
			buffer.Set(i, 0, r, style.Style{Link: href})
		}
		return buffer
	}

	t.Run("should_wrap_linked_cells_in_osc_8_and_close_before_the_next_cell", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(3, 1)
		next := renderer.NewBuffer(3, 1)
		for i, r := range "ab" {
			next.Set(i, 0, r, style.Style{Link: "https://x.test"})
		}
		next.Set(2, 0, 'c', style.Style{})

		if err := writer.Write(previous, next); err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		const want = "\x1b[1;1H\x1b]8;;https://x.test\x1b\\ab\x1b]8;;\x1b\\c"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_close_the_link_at_the_end_of_the_frame", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(2, 1)
		next := linked("ab", "https://x.test", 2)

		if err := writer.Write(previous, next); err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		const want = "\x1b[1;1H\x1b]8;;https://x.test\x1b\\ab\x1b]8;;\x1b\\"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_repaint_a_cell_when_only_the_link_changes", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(1, 1)
		previous.Set(0, 0, 'a', style.Style{})
		next := renderer.NewBuffer(1, 1)
		next.Set(0, 0, 'a', style.Style{Link: "https://x.test"})

		if err := writer.Write(previous, next); err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		const want = "\x1b[1;1H\x1b]8;;https://x.test\x1b\\a\x1b]8;;\x1b\\"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_drop_control_characters_from_the_href", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(1, 1)
		next := renderer.NewBuffer(1, 1)
		next.Set(0, 0, 'a', style.Style{Link: "https://x.test/\x1b[31m\x07"})

		if err := writer.Write(previous, next); err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		if strings.Contains(out.String(), "\x1b[31m") || strings.Contains(out.String(), "\x07") {
			t.Fatalf("output = %q, want control characters dropped from the link", out.String())
		}
	})

	t.Run("should_close_the_link_before_erasing_a_row_tail", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := linked("hello", "https://x.test", 5)
		next := linked("hi", "https://x.test", 5)

		if err := writer.Write(previous, next); err != nil {
			t.Fatalf("Write() error = %v, want nil", err)
		}
		if !strings.Contains(out.String(), "\x1b]8;;\x1b\\\x1b[K") {
			t.Fatalf("output = %q, want the link closed before the erase", out.String())
		}
	})
}
