package ranch_test

import (
	"testing"

	"github.com/bluespada/ranch"
)

type publicPoint struct{ x, y int }

type publicCell struct {
	rune  rune
	style ranch.Style
}

// publicFrame implements the optional batched, quick, and flush-hook frame
// interfaces the real renderer buffer provides.
type publicFrame struct {
	width, height int
	cells         map[publicPoint]publicCell
	hook          func()
}

func newPublicFrame(width, height int) *publicFrame {
	return &publicFrame{width: width, height: height, cells: make(map[publicPoint]publicCell)}
}

func (f *publicFrame) Size() ranch.Size {
	return ranch.Size{Width: f.width, Height: f.height}
}

func (f *publicFrame) Set(x, y int, r rune, st ranch.Style) {
	f.cells[publicPoint{x, y}] = publicCell{rune: r, style: st}
}

func (f *publicFrame) SetCluster(x, y int, r rune, marks string, st ranch.Style) {
	f.Set(x, y, r, st)
}

func (f *publicFrame) SetRun(x, y, count int, r rune, st ranch.Style) {
	for i := 0; i < count; i++ {
		f.Set(x+i, y, r, st)
	}
}

func (f *publicFrame) SetText(x, y int, s string, st ranch.Style) {
	for i := 0; i < len(s); i++ {
		f.Set(x+i, y, rune(s[i]), st)
	}
}

func (f *publicFrame) SetCellQuick(x, y int, r rune, width int, fg, bg uint32, attrs uint16) {
	f.Set(x, y, r, ranch.Style{Fg: ranch.Color(fg), Bg: ranch.Color(bg), Attrs: ranch.Attrs(attrs)})
}

func (f *publicFrame) SetCellFast(x, y int, r rune, fg, bg uint32, attrs uint16) {
	f.Set(x, y, r, ranch.Style{Fg: ranch.Color(fg), Bg: ranch.Color(bg), Attrs: ranch.Attrs(attrs)})
}

func (f *publicFrame) SetFlushHook(fn func()) { f.hook = fn }

func TestPublicPainterOverlayBatch(t *testing.T) {
	t.Run("should_apply_the_parent_overlay_to_a_batched_border_run", func(t *testing.T) {
		frame := newPublicFrame(5, 3)
		painter := ranch.NewPainter(frame, ranch.Rect{Width: 5, Height: 3})
		painter.Advanced().SetOverlay(ranch.Style{Bg: ranch.ColorBlue})
		box := ranch.Box{Style: ranch.BoxStyle{
			Border: ranch.BorderOutline{},
			Color:  ranch.ColorRed,
		}}

		box.Paint(painter)

		got := frame.cells[publicPoint{2, 0}]
		if got.rune != '─' {
			t.Fatalf("border cell rune = %q, want %q", got.rune, '─')
		}
		if got.style.Fg != ranch.ColorRed || got.style.Bg != ranch.ColorBlue {
			t.Fatalf("border cell style = %+v, want fg Red and bg Blue", got.style)
		}
	})

	t.Run("should_apply_the_box_background_to_a_batched_border_run", func(t *testing.T) {
		frame := newPublicFrame(5, 3)
		painter := ranch.NewPainter(frame, ranch.Rect{Width: 5, Height: 3})
		box := ranch.Box{Style: ranch.BoxStyle{
			Border:     ranch.BorderOutline{},
			Color:      ranch.ColorRed,
			Background: ranch.ColorBlue,
		}}

		box.Paint(painter)

		got := frame.cells[publicPoint{2, 0}]
		if got.style.Fg != ranch.ColorRed || got.style.Bg != ranch.ColorBlue {
			t.Fatalf("border cell style = %+v, want fg Red and bg Blue", got.style)
		}
	})
}

func TestPublicPainterRunSplitting(t *testing.T) {
	t.Run("should_split_runs_when_the_style_changes", func(t *testing.T) {
		frame := newPublicFrame(4, 1)
		painter := ranch.NewPainter(frame, ranch.Rect{Width: 4, Height: 1})
		painter.Set(0, 0, 'a', ranch.Style{Fg: ranch.ColorRed})
		painter.Set(1, 0, 'a', ranch.Style{Fg: ranch.ColorGreen})

		_ = painter.Ink()

		if got := frame.cells[publicPoint{0, 0}].style.Fg; got != ranch.ColorRed {
			t.Fatalf("cell (0,0) fg = %v, want Red", got)
		}
		if got := frame.cells[publicPoint{1, 0}].style.Fg; got != ranch.ColorGreen {
			t.Fatalf("cell (1,0) fg = %v, want Green", got)
		}
	})

	t.Run("should_split_runs_when_the_rune_changes", func(t *testing.T) {
		frame := newPublicFrame(4, 1)
		painter := ranch.NewPainter(frame, ranch.Rect{Width: 4, Height: 1})
		painter.Set(0, 0, 'a', ranch.Style{})
		painter.Set(1, 0, 'b', ranch.Style{})

		_ = painter.Ink()

		if got := frame.cells[publicPoint{0, 0}].rune; got != 'a' {
			t.Fatalf("cell (0,0) rune = %q, want 'a'", got)
		}
		if got := frame.cells[publicPoint{1, 0}].rune; got != 'b' {
			t.Fatalf("cell (1,0) rune = %q, want 'b'", got)
		}
	})

	t.Run("should_not_paint_a_gap_when_the_position_is_not_adjacent", func(t *testing.T) {
		frame := newPublicFrame(4, 1)
		painter := ranch.NewPainter(frame, ranch.Rect{Width: 4, Height: 1})
		painter.Set(0, 0, 'a', ranch.Style{})
		painter.Set(2, 0, 'a', ranch.Style{})

		_ = painter.Ink()

		if got := frame.cells[publicPoint{0, 0}].rune; got != 'a' {
			t.Fatalf("cell (0,0) rune = %q, want 'a'", got)
		}
		if _, ok := frame.cells[publicPoint{1, 0}]; ok {
			t.Fatal("cell (1,0) was painted, want the gap left untouched")
		}
		if got := frame.cells[publicPoint{2, 0}].rune; got != 'a' {
			t.Fatalf("cell (2,0) rune = %q, want 'a'", got)
		}
	})
}

func TestPublicPainterPendingRuns(t *testing.T) {
	t.Run("should_report_ink_including_a_pending_run_when_ink_is_read", func(t *testing.T) {
		frame := newPublicFrame(5, 1)
		painter := ranch.NewPainter(frame, ranch.Rect{Width: 5, Height: 1})
		painter.Set(0, 0, 'a', ranch.Style{})
		painter.Set(1, 0, 'a', ranch.Style{})

		ink := painter.Ink()

		if ink != (ranch.Rect{X: 0, Y: 0, Width: 2, Height: 1}) {
			t.Fatalf("Ink() = %+v, want {X:0 Y:0 Width:2 Height:1}", ink)
		}
		if got := frame.cells[publicPoint{1, 0}].rune; got != 'a' {
			t.Fatalf("frame cell (1,0) = %q, want 'a'", got)
		}
	})

	t.Run("should_report_a_pending_run_when_the_frame_is_read", func(t *testing.T) {
		frame := newPublicFrame(5, 1)
		painter := ranch.NewPainter(frame, ranch.Rect{Width: 5, Height: 1})
		painter.Set(0, 0, 'a', ranch.Style{})
		painter.Set(1, 0, 'a', ranch.Style{})

		_ = painter.Advanced().Frame()

		if got := frame.cells[publicPoint{1, 0}].rune; got != 'a' {
			t.Fatalf("frame cell (1,0) = %q, want 'a'", got)
		}
	})

	t.Run("should_paint_a_child_over_a_pending_parent_run", func(t *testing.T) {
		frame := newPublicFrame(5, 1)
		painter := ranch.NewPainter(frame, ranch.Rect{Width: 5, Height: 1})
		painter.Set(0, 0, 'a', ranch.Style{})
		painter.Set(1, 0, 'a', ranch.Style{})

		painter.Child(ranch.Text{Child: "b"}, ranch.Rect{Width: 1, Height: 1})
		_ = painter.Ink()

		if got := frame.cells[publicPoint{0, 0}].rune; got != 'b' {
			t.Fatalf("frame cell (0,0) = %q, want 'b'", got)
		}
		if got := frame.cells[publicPoint{1, 0}].rune; got != 'a' {
			t.Fatalf("frame cell (1,0) = %q, want 'a'", got)
		}
	})

	t.Run("should_paint_text_over_a_pending_run", func(t *testing.T) {
		frame := newPublicFrame(5, 1)
		painter := ranch.NewPainter(frame, ranch.Rect{Width: 5, Height: 1})
		painter.Set(0, 0, 'a', ranch.Style{})
		painter.Set(1, 0, 'a', ranch.Style{})

		painter.Text(0, 0, "b", ranch.Style{})
		_ = painter.Ink()

		if got := frame.cells[publicPoint{0, 0}].rune; got != 'b' {
			t.Fatalf("frame cell (0,0) = %q, want 'b'", got)
		}
		if got := frame.cells[publicPoint{1, 0}].rune; got != 'a' {
			t.Fatalf("frame cell (1,0) = %q, want 'a'", got)
		}
	})

	t.Run("should_paint_fill_over_a_pending_run", func(t *testing.T) {
		frame := newPublicFrame(5, 1)
		painter := ranch.NewPainter(frame, ranch.Rect{Width: 5, Height: 1})
		painter.Set(0, 0, 'a', ranch.Style{})
		painter.Set(1, 0, 'a', ranch.Style{})

		painter.Fill(ranch.Rect{Width: 1, Height: 1}, 'c', ranch.Style{})
		_ = painter.Ink()

		if got := frame.cells[publicPoint{0, 0}].rune; got != 'c' {
			t.Fatalf("frame cell (0,0) = %q, want 'c'", got)
		}
		if got := frame.cells[publicPoint{1, 0}].rune; got != 'a' {
			t.Fatalf("frame cell (1,0) = %q, want 'a'", got)
		}
	})

	t.Run("should_keep_a_pending_run_before_an_overlay_change", func(t *testing.T) {
		frame := newPublicFrame(5, 1)
		painter := ranch.NewPainter(frame, ranch.Rect{Width: 5, Height: 1})
		painter.Set(0, 0, 'a', ranch.Style{})

		painter.Advanced().SetOverlay(ranch.Style{Bg: ranch.ColorBlue})

		got := frame.cells[publicPoint{0, 0}]
		if got.rune != 'a' || got.style.Bg != ranch.ColorDefault {
			t.Fatalf("frame cell (0,0) = %+v, want 'a' on the default background", got)
		}
	})

	t.Run("should_keep_a_pending_run_before_a_damage_change", func(t *testing.T) {
		frame := newPublicFrame(5, 1)
		painter := ranch.NewPainter(frame, ranch.Rect{Width: 5, Height: 1})
		painter.Set(0, 0, 'a', ranch.Style{})

		painter.Advanced().SetDamage(ranch.Rect{X: 1, Y: 0, Width: 1, Height: 1})

		got := frame.cells[publicPoint{0, 0}]
		if got.rune != 'a' {
			t.Fatalf("frame cell (0,0) = %q, want 'a'", got.rune)
		}
	})

	t.Run("should_keep_a_pending_run_before_a_cluster_write", func(t *testing.T) {
		frame := newPublicFrame(5, 1)
		painter := ranch.NewPainter(frame, ranch.Rect{Width: 5, Height: 1})
		painter.Set(0, 0, 'a', ranch.Style{})
		painter.Set(1, 0, 'a', ranch.Style{})

		painter.Advanced().SetCluster(0, 0, 'b', "", ranch.Style{})
		_ = painter.Ink()

		if got := frame.cells[publicPoint{0, 0}].rune; got != 'b' {
			t.Fatalf("frame cell (0,0) = %q, want 'b'", got)
		}
		if got := frame.cells[publicPoint{1, 0}].rune; got != 'a' {
			t.Fatalf("frame cell (1,0) = %q, want 'a'", got)
		}
	})
}
