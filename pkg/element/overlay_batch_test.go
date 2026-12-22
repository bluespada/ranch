package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// batchFrameRecorder is a frameRecorder that also implements the painter's
// batched run interfaces, so tests exercise the SetRun/SetText path the real
// renderer buffer uses.
type batchFrameRecorder struct {
	*frameRecorder
}

func newBatchFrameRecorder(width, height int) *batchFrameRecorder {
	return &batchFrameRecorder{frameRecorder: newFrameRecorder(width, height)}
}

func (f *batchFrameRecorder) SetRun(x, y, count int, r rune, st style.Style) {
	for i := 0; i < count; i++ {
		f.Set(x+i, y, r, st)
	}
}

func (f *batchFrameRecorder) SetText(x, y int, s string, st style.Style) {
	for i := 0; i < len(s); i++ {
		f.Set(x+i, y, rune(s[i]), st)
	}
}

func TestOverlayBatchRuns(t *testing.T) {
	t.Run("should_apply_the_parent_overlay_to_a_batched_border_run", func(t *testing.T) {
		frame := newBatchFrameRecorder(5, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 5, Height: 3})
		painter.Advanced().SetOverlay(style.Style{Bg: style.Blue})
		box := element.Box{Style: element.BoxStyle{
			Border: element.BorderOutline{},
			Color:  style.Red,
		}}

		box.Paint(painter)

		got := frame.cells[point{2, 0}]
		if got.rune != '─' {
			t.Fatalf("border cell rune = %q, want %q", got.rune, '─')
		}
		if got.style.Fg != style.Red || got.style.Bg != style.Blue {
			t.Fatalf("border cell style = %+v, want fg Red and bg Blue", got.style)
		}
	})

	t.Run("should_apply_the_box_background_to_a_batched_border_run", func(t *testing.T) {
		frame := newBatchFrameRecorder(5, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 5, Height: 3})
		box := element.Box{Style: element.BoxStyle{
			Border:     element.BorderOutline{},
			Color:      style.Red,
			Background: style.Blue,
		}}

		box.Paint(painter)

		got := frame.cells[point{2, 0}]
		if got.style.Fg != style.Red || got.style.Bg != style.Blue {
			t.Fatalf("border cell style = %+v, want fg Red and bg Blue", got.style)
		}
	})

	t.Run("should_apply_the_overlay_to_batched_text", func(t *testing.T) {
		frame := newBatchFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		painter.Advanced().SetOverlay(style.Style{Bg: style.Blue})

		painter.Text(0, 0, "abc", style.Style{Fg: style.Red})

		got := frame.cells[point{1, 0}]
		if got.rune != 'b' || got.style.Fg != style.Red || got.style.Bg != style.Blue {
			t.Fatalf("text cell = %+v, want rune b, fg Red, bg Blue", got)
		}
	})

	t.Run("should_apply_the_overlay_to_a_batched_fill", func(t *testing.T) {
		frame := newBatchFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		painter.Advanced().SetOverlay(style.Style{Bg: style.Blue})

		painter.Fill(element.Rect{Width: 3, Height: 1}, ' ', style.Style{})

		got := frame.cells[point{2, 0}]
		if got.style.Bg != style.Blue {
			t.Fatalf("fill cell style = %+v, want bg Blue", got.style)
		}
	})

	t.Run("should_keep_an_explicit_background_in_a_batched_run", func(t *testing.T) {
		frame := newBatchFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		painter.Advanced().SetOverlay(style.Style{Bg: style.Blue})

		painter.Fill(element.Rect{Width: 3, Height: 1}, ' ', style.Style{Bg: style.Yellow})

		got := frame.cells[point{2, 0}]
		if got.style.Bg != style.Yellow {
			t.Fatalf("fill cell style = %+v, want bg Yellow", got.style)
		}
	})
}
