package element

import (
	"testing"

	"github.com/bluespada/ranch/pkg/style"
)

type runRecorder struct {
	runs  int
	cells int
}

func (r *runRecorder) Size() Size { return Size{Width: 20, Height: 2} }

func (r *runRecorder) Set(x, y int, ru rune, st style.Style) {
	r.cells++
}

func (r *runRecorder) SetRun(x, y, count int, ru rune, st style.Style) {
	r.runs++
	r.cells += count
}

func TestPhase1BatchedPainterRuns(t *testing.T) {
	t.Run("should_batch_a_printable_ascii_text_run", func(t *testing.T) {
		frame := &runRecorder{}
		painter := NewPainter(frame, Rect{Width: 10, Height: 1})

		painter.Text(0, 0, "aaabb", style.Style{})

		if frame.runs != 2 || frame.cells != 5 {
			t.Fatalf("runs/cells = (%d,%d), want (2,5)", frame.runs, frame.cells)
		}
	})

	t.Run("should_batch_a_fill_one_row_at_a_time", func(t *testing.T) {
		frame := &runRecorder{}
		painter := NewPainter(frame, Rect{Width: 4, Height: 2})

		painter.Fill(Rect{Width: 4, Height: 2}, ' ', style.Style{})

		if frame.runs != 2 || frame.cells != 8 {
			t.Fatalf("runs/cells = (%d,%d), want (2,8)", frame.runs, frame.cells)
		}
	})

	t.Run("should_batch_border_middles_and_keep_corners_individual", func(t *testing.T) {
		frame := &runRecorder{}
		painter := NewPainter(frame, Rect{Width: 5, Height: 2})

		drawBorder(painter, Rect{Width: 5, Height: 2}, BorderOutline{}, style.Style{})

		if frame.runs != 2 || frame.cells != 10 {
			t.Fatalf("runs/cells = (%d,%d), want (2,10)", frame.runs, frame.cells)
		}
	})

	t.Run("should_apply_an_overlay_once_per_run", func(t *testing.T) {
		frame := &cellFrame{}
		painter := NewPainter(frame, Rect{Width: 3, Height: 1})
		painter.SetOverlay(style.Style{Bg: style.Blue})

		painter.Text(0, 0, "abc", style.Style{})

		for _, cell := range frame.cells {
			if cell.style.Bg != style.Blue {
				t.Fatalf("cell style = %+v, want overlay background", cell.style)
			}
		}
	})
}

type cellFrame struct {
	cells []cellSnapshot
}

type cellSnapshot struct {
	r     rune
	style style.Style
}

func (f *cellFrame) Size() Size { return Size{Width: 3, Height: 1} }

func (f *cellFrame) Set(x, y int, r rune, st style.Style) {
	f.cells = append(f.cells, cellSnapshot{r: r, style: st})
}

func (f *cellFrame) SetRun(x, y, count int, r rune, st style.Style) {
	for i := 0; i < count; i++ {
		f.cells = append(f.cells, cellSnapshot{r: r, style: st})
	}
}
