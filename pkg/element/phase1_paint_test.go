package element_test

import (
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestPhase1BoxTextPaint(t *testing.T) {
	t.Run("should_batch_a_bordered_box_and_its_child_text", func(t *testing.T) {
		buffer := renderer.NewBuffer(7, 3)
		box := element.Box{
			Style: element.BoxStyle{Border: element.BorderOutline{}},
			Children: []element.Element{
				element.Text{Child: "hi"},
			},
		}
		box.Paint(element.NewPainter(buffer, element.Rect{Width: 7, Height: 3}))

		want := []string{"┌─────┐", "│hi   │", "└─────┘"}
		got := buffer.Lines()
		for y := range want {
			if got[y] != want[y] {
				t.Fatalf("row %d = %q, want %q", y, got[y], want[y])
			}
		}
	})

	t.Run("should_batch_printable_ascii_text_through_the_renderer_frame", func(t *testing.T) {
		buffer := renderer.NewBuffer(6, 1)
		painter := element.NewPainter(buffer, element.Rect{Width: 6, Height: 1})
		painter.Text(0, 0, "hello!", style.Style{Fg: style.Red})

		if got := buffer.Lines()[0]; got != "hello!" {
			t.Fatalf("row = %q, want %q", got, "hello!")
		}
		if got := buffer.Cell(0, 0).Style.Fg; got != style.Red {
			t.Fatalf("style.Fg = %v, want Red", got)
		}
	})

	t.Run("should_keep_the_cell_fallback_for_custom_frames", func(t *testing.T) {
		frame := newFrameRecorder(7, 3)
		box := element.Box{
			Style: element.BoxStyle{Border: element.BorderOutline{}},
			Children: []element.Element{
				element.Text{Child: "hi"},
			},
		}
		box.Paint(element.NewPainter(frame, element.Rect{Width: 7, Height: 3}))

		want := "┌─────┐│hi   │└─────┘"
		if got := frame.row(0) + frame.row(1) + frame.row(2); got != want {
			t.Fatalf("frame = %q, want %q", got, want)
		}
	})
}

func BenchmarkPhase1BoxPaint(b *testing.B) {
	tree := benchTree()
	buffer := renderer.NewBuffer(120, 40)
	env := element.Env{Terminal: element.Size{Width: 120, Height: 40}, Element: element.Size{Width: 120, Height: 40}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkSize = tree.Measure(element.Constraints{MaxWidth: 120, MaxHeight: 40, Env: env})
		painter := element.NewPainterIn(buffer, element.Rect{Width: 120, Height: 40}, env)
		tree.Paint(painter)
	}
}

func BenchmarkPhase1TextPaint(b *testing.B) {
	buffer := renderer.NewBuffer(120, 1)
	painter := element.NewPainter(buffer, element.Rect{Width: 120, Height: 1})
	text := "ranch paints runs of text, fills, and border cells in batches"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		painter.Text(0, 0, text, style.Style{})
	}
}
