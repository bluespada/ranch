package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func paintText(t *testing.T, text element.Text, width, height int) *frameRecorder {
	t.Helper()
	frame := newFrameRecorder(width, height)
	painter := element.NewPainterIn(frame, element.Rect{Width: width, Height: height}, element.Env{Terminal: element.Size{Width: width, Height: height}})
	text.Paint(painter)
	return frame
}

func TestTextOverflow(t *testing.T) {
	t.Run("should_clip_without_wrapping", func(t *testing.T) {
		text := element.Text{Child: "hello world", Overflow: element.TextOverflowClip}
		if got := text.Measure(element.Constraints{MaxWidth: 4}); got != (element.Size{Width: 4, Height: 1}) {
			t.Fatalf("Measure() = %v, want 4x1", got)
		}
		frame := paintText(t, text, 4, 1)
		if got := frame.row(0); got != "hell" {
			t.Fatalf("row = %q, want %q", got, "hell")
		}
	})

	t.Run("should_add_an_ellipsis_when_clipped", func(t *testing.T) {
		text := element.Text{Child: "hello world", Overflow: element.TextOverflowEllipsis}
		frame := paintText(t, text, 4, 1)
		if got := frame.row(0); got != "hel…" {
			t.Fatalf("row = %q, want %q", got, "hel…")
		}
	})

	t.Run("should_dim_the_trailing_cells_on_fade", func(t *testing.T) {
		text := element.Text{Child: "abcdef", Overflow: element.TextOverflowFade}
		frame := paintText(t, text, 4, 1)
		if first := frame.cells[point{0, 0}].style; first.Attrs&style.Dim != 0 {
			t.Fatalf("cell 0 dim = true, want false")
		}
		if last := frame.cells[point{3, 0}].style; last.Attrs&style.Dim == 0 {
			t.Fatalf("cell 3 dim = false, want fade")
		}
	})

	t.Run("should_clip_each_line_when_not_wrapping", func(t *testing.T) {
		text := element.Text{Child: "ab\ncd", Overflow: element.TextOverflowClip}
		frame := paintText(t, text, 1, 2)
		if frame.row(0) != "a" || frame.row(1) != "c" {
			t.Fatalf("rows = %q %q, want a c", frame.row(0), frame.row(1))
		}
	})

	t.Run("should_limit_lines_and_mark_the_last_one", func(t *testing.T) {
		text := element.Text{
			Child:    "one two three four",
			Overflow: element.TextOverflowEllipsis,
			MaxLine:  2,
			SoftWrap: true,
		}
		if got := text.Measure(element.Constraints{MaxWidth: 5}); got != (element.Size{Width: 4, Height: 2}) {
			t.Fatalf("Measure() = %v, want 4x2", got)
		}
		frame := paintText(t, text, 5, 2)
		if frame.row(0) != "one  " || frame.row(1) != "two… " {
			t.Fatalf("rows = %q %q, want one and two…", frame.row(0), frame.row(1))
		}
	})

	t.Run("should_use_wrap_from_text_style", func(t *testing.T) {
		text := element.Text{
			Child: "hello",
			Style: element.TextStyle{Wrap: element.WrapStyle{Overflow: element.TextOverflowClip}},
		}
		frame := paintText(t, text, 3, 1)
		if got := frame.row(0); got != "hel" {
			t.Fatalf("row = %q, want %q", got, "hel")
		}
	})

	t.Run("should_keep_existing_wrapping_for_the_zero_wrap_style", func(t *testing.T) {
		text := element.Text{Child: "hello world"}
		if got := text.Measure(element.Constraints{MaxWidth: 7}); got != (element.Size{Width: 5, Height: 2}) {
			t.Fatalf("Measure() = %v, want 5x2", got)
		}
	})
}
