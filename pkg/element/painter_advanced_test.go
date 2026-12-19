package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestPainterPublicAccessors(t *testing.T) {
	t.Run("should_report_rect_clip_size_and_env", func(t *testing.T) {
		frame := newFrameRecorder(20, 10)
		env := element.Env{Terminal: element.Size{Width: 20, Height: 10}, Element: element.Size{Width: 8, Height: 3}}
		painter := element.NewPainterIn(frame, element.Rect{X: 2, Y: 1, Width: 8, Height: 3}, env)
		if painter.Rect() != (element.Rect{X: 2, Y: 1, Width: 8, Height: 3}) {
			t.Fatalf("Rect() = %v", painter.Rect())
		}
		if painter.ClipRect() != painter.Rect() {
			t.Fatalf("ClipRect() = %v, want the full rect at the root", painter.ClipRect())
		}
		if painter.Size() != (element.Size{Width: 8, Height: 3}) {
			t.Fatalf("Size() = %v", painter.Size())
		}
		if painter.Env().Terminal != env.Terminal {
			t.Fatalf("Env().Terminal = %v, want %v", painter.Env().Terminal, env.Terminal)
		}
	})

	t.Run("should_clip_writes_to_the_painter_rect", func(t *testing.T) {
		frame := newFrameRecorder(6, 2)
		painter := element.NewPainter(frame, element.Rect{X: 2, Y: 0, Width: 2, Height: 1})
		painter.Text(0, 0, "abcd", style.Style{})
		if got := frame.row(0); got != "  ab  " {
			t.Fatalf("row = %q, want ab clipped inside the rect", got)
		}
		if painter.Ink() != (element.Rect{X: 2, Y: 0, Width: 2, Height: 1}) {
			t.Fatalf("Ink() = %v, want only the painted cells", painter.Ink())
		}
	})

	t.Run("should_report_no_ink_when_nothing_is_painted", func(t *testing.T) {
		frame := newFrameRecorder(4, 2)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 2})
		if painter.Ink() != (element.Rect{}) {
			t.Fatalf("Ink() = %v, want zero", painter.Ink())
		}
	})
}

func TestPainterAdvanced(t *testing.T) {
	t.Run("should_expose_the_frame_and_nodes", func(t *testing.T) {
		frame := newFrameRecorder(6, 2)
		painter := element.NewPainter(frame, element.Rect{Width: 6, Height: 2})
		painter.Child(element.Text{Child: "hi"}, element.Rect{Width: 2, Height: 1})
		if painter.Advanced().Frame() == nil {
			t.Fatalf("Frame() = nil, want the recorder")
		}
		if got := len(painter.Advanced().Nodes()); got != 1 {
			t.Fatalf("Nodes() = %d, want 1", got)
		}
	})

	t.Run("should_round_trip_the_overlay", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		painter.Advanced().SetOverlay(style.Style{Bg: style.Blue})
		if got := painter.Advanced().Overlay(); got.Bg != style.Blue {
			t.Fatalf("Overlay() = %+v, want bg Blue", got)
		}
		painter.Advanced().SetOverlay(style.Style{})
		if got := painter.Advanced().Overlay(); got != (style.Style{}) {
			t.Fatalf("Overlay() after clear = %+v, want zero", got)
		}
	})

	t.Run("should_write_a_cluster_through_the_advanced_api", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		painter.Advanced().SetCluster(1, 0, 'e', "́", style.Style{Fg: style.Red})
		cell := frame.cells[point{1, 0}]
		if cell.rune != 'e' || cell.marks != "́" || cell.style.Fg != style.Red {
			t.Fatalf("cluster cell = %+v, want e with combining mark and fg Red", cell)
		}
	})

	t.Run("should_suppress_writes_outside_the_damage_region", func(t *testing.T) {
		frame := newFrameRecorder(6, 2)
		painter := element.NewPainter(frame, element.Rect{Width: 6, Height: 2})
		painter.Advanced().SetDamage(element.Rect{X: 0, Y: 0, Width: 3, Height: 2})
		painter.Text(0, 0, "abcd", style.Style{})
		// Cells at x>=3 fall outside the damage rect: suppressed, and the
		// miss is reported. Layout ink still covers them.
		if frame.drew(3, 0) {
			t.Fatalf("cell outside the damage region was written")
		}
		if !painter.Advanced().DamageMiss() {
			t.Fatalf("DamageMiss() = false, want true after a suppressed write")
		}
		if painter.Ink().Width != 3 {
			t.Fatalf("Ink() = %v, want only the damaged cells inked", painter.Ink())
		}
	})

	t.Run("should_restore_full_painting_with_a_zero_damage_rect", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		painter.Advanced().SetDamage(element.Rect{Width: 1, Height: 1})
		painter.Advanced().SetDamage(element.Rect{})
		painter.Text(2, 0, "x", style.Style{})
		if !frame.drew(2, 0) {
			t.Fatalf("cell not drawn after clearing the damage region")
		}
	})

	t.Run("should_adopt_a_cached_node_without_repainting", func(t *testing.T) {
		frame := newFrameRecorder(10, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 3})
		painter.Child(element.Text{Child: "hi", OnClick: func() {}}, element.Rect{Width: 2, Height: 1})
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 1 {
			t.Fatalf("Nodes() = %d, want 1", len(nodes))
		}

		fresh := element.NewPainter(newFrameRecorder(10, 3), element.Rect{Width: 10, Height: 3})
		fresh.Advanced().RestoreNode(nodes[0])
		adopted := fresh.Advanced().Nodes()
		if len(adopted) != 1 || adopted[0].Rect != nodes[0].Rect {
			t.Fatalf("adopted = %v, want the cached node geometry", adopted)
		}
	})

	t.Run("should_skip_a_cached_node_outside_the_clip", func(t *testing.T) {
		painter := element.NewPainter(newFrameRecorder(4, 2), element.Rect{Width: 4, Height: 2})
		far := element.Node{
			Rect: element.Rect{X: 50, Y: 50, Width: 3, Height: 1},
			Ink:  element.Rect{X: 50, Y: 50, Width: 3, Height: 1},
		}
		painter.Advanced().RestoreNode(far)
		if got := len(painter.Advanced().Nodes()); got != 0 {
			t.Fatalf("Nodes() = %d, want 0 for an out-of-clip node", got)
		}
	})

	t.Run("should_not_panic_resetting_painters_via_nil_safe_chain", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		painter.Child(element.Text{Child: "a"}, element.Rect{Width: 1, Height: 1})
		painter.Advanced().ResetPainters() // must not panic
	})
}
