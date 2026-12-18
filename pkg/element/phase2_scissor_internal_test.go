package element

import (
	"testing"

	"github.com/bluespada/ranch/pkg/style"
)

type phase2Element struct {
	painted bool
}

func (e *phase2Element) Measure(Constraints) Size { return Size{Width: 1, Height: 1} }

func (e *phase2Element) Paint(p *Painter) {
	e.painted = true
	p.Text(0, 0, "x", style.Style{})
}

func TestPhase2PainterDamageScissor(t *testing.T) {
	t.Run("should_record_layout_but_suppress_cells_outside_damage", func(t *testing.T) {
		frame := &runRecorder{}
		painter := NewPainter(frame, Rect{Width: 8, Height: 2})
		painter.SetDamage(Rect{X: 4, Y: 1, Width: 2, Height: 1})

		painter.Text(0, 0, "abcdefgh", style.Style{})
		painter.Fill(Rect{X: 0, Y: 1, Width: 8, Height: 1}, ' ', style.Style{})
		child := &phase2Element{}
		painter.Child(child, Rect{X: 0, Y: 0, Width: 8, Height: 2})

		if !child.painted {
			t.Fatal("child was not painted outside damage")
		}
		if frame.runs != 1 || frame.cells != 2 {
			t.Fatalf("runs/cells = (%d,%d), want (1,2)", frame.runs, frame.cells)
		}
		if got := len(painter.Nodes()); got != 1 {
			t.Fatalf("Nodes() = %d, want 1", got)
		}
	})

	t.Run("should_keep_painting_inside_damage", func(t *testing.T) {
		frame := &runRecorder{}
		painter := NewPainter(frame, Rect{Width: 8, Height: 2})
		painter.SetDamage(Rect{X: 4, Y: 1, Width: 2, Height: 1})

		painter.Fill(Rect{X: 3, Y: 0, Width: 3, Height: 2}, 'x', style.Style{})

		if frame.runs != 1 || frame.cells != 2 {
			t.Fatalf("runs/cells = (%d,%d), want (1,2)", frame.runs, frame.cells)
		}
	})

	t.Run("should_restore_full_frame_when_damage_is_cleared", func(t *testing.T) {
		frame := &runRecorder{}
		painter := NewPainter(frame, Rect{Width: 8, Height: 2})
		painter.SetDamage(Rect{X: 4, Y: 1, Width: 2, Height: 1})
		painter.SetDamage(Rect{})

		painter.Fill(Rect{Width: 8, Height: 2}, 'x', style.Style{})

		if frame.runs != 2 || frame.cells != 16 {
			t.Fatalf("runs/cells = (%d,%d), want (2,16)", frame.runs, frame.cells)
		}
	})

	t.Run("should_keep_custom_frame_fallback_inside_damage", func(t *testing.T) {
		frame := &cellFrame{}
		painter := NewPainter(frame, Rect{Width: 3, Height: 1})
		painter.SetDamage(Rect{X: 1, Y: 0, Width: 1, Height: 1})

		painter.Text(0, 0, "abc", style.Style{})

		if len(frame.cells) != 1 || frame.cells[0].r != 'b' {
			t.Fatalf("cells = %+v, want only b", frame.cells)
		}
	})
}
