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
		text := element.Text{Child: "hello world", Style: element.TextStyle{Wrap: element.WrapStyle{Overflow: element.TextOverflowClip}}}
		if got := text.Measure(element.Constraints{MaxWidth: 4}); got != (element.Size{Width: 4, Height: 1}) {
			t.Fatalf("Measure() = %v, want 4x1", got)
		}
		frame := paintText(t, text, 4, 1)
		if got := frame.row(0); got != "hell" {
			t.Fatalf("row = %q, want %q", got, "hell")
		}
	})

	t.Run("should_add_an_ellipsis_when_clipped", func(t *testing.T) {
		text := element.Text{Child: "hello world", Style: element.TextStyle{Wrap: element.WrapStyle{Overflow: element.TextOverflowEllipsis}}}
		frame := paintText(t, text, 4, 1)
		if got := frame.row(0); got != "hel…" {
			t.Fatalf("row = %q, want %q", got, "hel…")
		}
	})

	t.Run("should_dim_the_trailing_cells_on_fade", func(t *testing.T) {
		text := element.Text{Child: "abcdef", Style: element.TextStyle{Wrap: element.WrapStyle{Overflow: element.TextOverflowFade}}}
		frame := paintText(t, text, 4, 1)
		if first := frame.cells[point{0, 0}].style; first.Attrs&style.Dim != 0 {
			t.Fatalf("cell 0 dim = true, want false")
		}
		if last := frame.cells[point{3, 0}].style; last.Attrs&style.Dim == 0 {
			t.Fatalf("cell 3 dim = false, want fade")
		}
	})

	t.Run("should_clip_each_line_when_not_wrapping", func(t *testing.T) {
		text := element.Text{Child: "ab\ncd", Style: element.TextStyle{Wrap: element.WrapStyle{Overflow: element.TextOverflowClip}}}
		frame := paintText(t, text, 1, 2)
		if frame.row(0) != "a" || frame.row(1) != "c" {
			t.Fatalf("rows = %q %q, want a c", frame.row(0), frame.row(1))
		}
	})

	t.Run("should_limit_lines_and_mark_the_last_one", func(t *testing.T) {
		text := element.Text{
			Child: "one two three four",
			Style: element.TextStyle{Wrap: element.WrapStyle{
				Overflow: element.TextOverflowEllipsis,
				MaxLine:  2,
				SoftWrap: true,
			}},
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

	t.Run("should_cap_lines_with_max_line_and_clip_overflow", func(t *testing.T) {
		// SoftWrap=false + Clip: lines break only at newlines, each clipped;
		// MaxLine then drops the rest without an ellipsis mark (clip default).
		text := element.Text{
			Child: "ab\ncdef\ngh",
			Style: element.TextStyle{Wrap: element.WrapStyle{
				Overflow: element.TextOverflowClip,
				MaxLine:  2,
			}},
		}
		if got := text.Measure(element.Constraints{MaxWidth: 3}); got != (element.Size{Width: 3, Height: 2}) {
			t.Fatalf("Measure() = %v, want 3x2", got)
		}
		frame := paintText(t, text, 3, 2)
		if frame.row(0) != "ab " || frame.row(1) != "cde" {
			t.Fatalf("rows = %q %q, want ab and cde", frame.row(0), frame.row(1))
		}
	})

	t.Run("should_fade_the_last_line_when_max_line_truncates", func(t *testing.T) {
		text := element.Text{
			Child: "one two three four",
			Style: element.TextStyle{Wrap: element.WrapStyle{
				Overflow: element.TextOverflowFade,
				MaxLine:  1,
				SoftWrap: true,
			}},
		}
		frame := paintText(t, text, 5, 1)
		if got := frame.row(0); got != "one  " {
			t.Fatalf("row = %q, want one and blank", got)
		}
		if cell := frame.cells[point{2, 0}]; cell.style.Attrs&style.Dim == 0 {
			t.Fatalf("last visible cell = %+v, want dim fade", cell.style)
		}
	})

	t.Run("should_not_mark_the_last_line_when_max_line_does_not_truncate", func(t *testing.T) {
		text := element.Text{
			Child: "ab\ncd",
			Style: element.TextStyle{Wrap: element.WrapStyle{
				Overflow: element.TextOverflowEllipsis,
				MaxLine:  2,
			}},
		}
		frame := paintText(t, text, 4, 2)
		if frame.row(0) != "ab  " || frame.row(1) != "cd  " {
			t.Fatalf("rows = %q %q, want ab and cd without ellipsis", frame.row(0), frame.row(1))
		}
	})

	t.Run("should_show_an_ellipsis_alone_at_width_one", func(t *testing.T) {
		text := element.Text{Child: "hello", Style: element.TextStyle{Wrap: element.WrapStyle{Overflow: element.TextOverflowEllipsis}}}
		frame := paintText(t, text, 1, 1)
		if got := frame.row(0); got != "…" {
			t.Fatalf("row = %q, want …", got)
		}
	})
}
