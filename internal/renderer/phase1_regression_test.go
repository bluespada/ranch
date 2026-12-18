package renderer

import (
	"io"
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func paintTrackedFrame(t *testing.T, previous *Buffer, width, height int, tree element.Element) *Buffer {
	t.Helper()
	back := NewBuffer(width, height)
	back.Prepare(previous, width, height)
	tree.Paint(element.NewPainter(back, element.Rect{Width: width, Height: height}))
	back.FinishFrame(previous)
	return back
}

func TestPhase1DamageRegression(t *testing.T) {
	t.Run("should_emit_nothing_when_a_background_and_child_text_restore_previous_cells", func(t *testing.T) {
		tree := element.Box{
			Style: element.BoxStyle{
				Background: style.Blue,
				Border:     element.BorderOutline{},
			},
			Children: []element.Element{element.Text{Child: "hi"}},
		}
		previous := paintTrackedFrame(t, nil, 6, 3, tree)
		next := paintTrackedFrame(t, previous, 6, 3, tree)
		var out strings.Builder
		writer := NewWriter(&out, false)

		if err := writer.Write(previous, next); err != nil {
			t.Fatalf("Write() error = %v", err)
		}
		if out.String() != "" {
			t.Fatalf("output = %q, want no bytes", out.String())
		}
	})

	t.Run("should_emit_nothing_when_a_wide_rune_is_repainted_unchanged", func(t *testing.T) {
		previous := NewBuffer(4, 1)
		previous.Prepare(nil, 4, 1)
		previous.Set(0, 0, '日', style.Style{})
		previous.FinishFrame(nil)
		next := NewBuffer(4, 1)
		next.Prepare(previous, 4, 1)
		next.Set(0, 0, '日', style.Style{})
		next.FinishFrame(previous)
		var out strings.Builder
		writer := NewWriter(&out, false)

		if err := writer.Write(previous, next); err != nil {
			t.Fatalf("Write() error = %v", err)
		}
		if out.String() != "" {
			t.Fatalf("output = %q, want no bytes", out.String())
		}
	})

	t.Run("should_damage_only_the_final_value_after_intermediate_writes", func(t *testing.T) {
		previous := NewBuffer(5, 1)
		previous.Prepare(nil, 5, 1)
		previous.Set(1, 0, 'x', style.Style{})
		previous.FinishFrame(nil)
		buffer := NewBuffer(5, 1)
		buffer.Prepare(previous, 5, 1)

		buffer.Set(2, 0, 'z', style.Style{})
		buffer.Set(1, 0, 'y', style.Style{})
		buffer.Set(2, 0, ' ', style.Style{})
		buffer.Set(1, 0, 'x', style.Style{})
		buffer.FinishFrame(previous)

		if buffer.rowDirty(0) {
			t.Fatalf("dirty range = (%d,%d), want no dirty cells", buffer.dirtyMin[0], buffer.dirtyMax[0])
		}
	})

	t.Run("should_keep_a_restored_cell_and_its_marks_blank_when_not_repainted", func(t *testing.T) {
		previous := NewBuffer(3, 1)
		previous.Prepare(nil, 3, 1)
		previous.SetCluster(1, 0, 'a', "\u0305", style.Style{})
		previous.FinishFrame(nil)
		next := NewBuffer(3, 1)
		next.Prepare(previous, 3, 1)
		next.Set(2, 0, 'b', style.Style{})
		next.FinishFrame(previous)

		if got := next.Cell(1, 0); got != (Cell{Rune: ' '}) {
			t.Fatalf("Cell(1,0) = %+v, want blank", got)
		}
		if got := next.MarksAt(1, 0); got != "" {
			t.Fatalf("MarksAt(1,0) = %q, want empty", got)
		}
		if got := next.Cell(2, 0).Rune; got != 'b' {
			t.Fatalf("Cell(2,0) = %q, want b", got)
		}
	})

	t.Run("should_restore_a_reused_frame_after_its_tree_changes", func(t *testing.T) {
		previous := NewBuffer(3, 1)
		previous.Prepare(nil, 3, 1)
		previous.Set(0, 0, 'a', style.Style{})
		previous.FinishFrame(nil)

		next := NewBuffer(3, 1)
		next.Prepare(previous, 3, 1)
		next.Set(0, 0, 'a', style.Style{})
		next.Set(1, 0, 'b', style.Style{})
		next.FinishFrame(previous)

		if got := next.Lines()[0]; got != "ab " {
			t.Fatalf("Lines()[0] = %q, want %q", got, "ab ")
		}
	})

	t.Run("should_repaint_a_frame_that_grows_after_a_tracked_frame", func(t *testing.T) {
		previous := NewBuffer(3, 2)
		previous.Prepare(nil, 3, 2)
		previous.Set(0, 1, 'b', style.Style{})
		previous.FinishFrame(nil)
		next := NewBuffer(3, 3)
		next.Prepare(previous, 3, 3)
		next.Set(0, 1, 'b', style.Style{})
		next.FinishFrame(previous)

		if got := next.Cell(0, 1).Rune; got != 'b' {
			t.Fatalf("Cell(0,1) = %q, want repainted b", got)
		}
		if got := next.Lines()[2]; got != "   " {
			t.Fatalf("new row = %q, want blanks", got)
		}
	})
}

func TestPhase1FullScreenWriter(t *testing.T) {
	t.Run("should_write_all_rows_from_cached_extents", func(t *testing.T) {
		buffer := NewBuffer(6, 2)
		buffer.Set(0, 0, 'a', style.Style{Fg: style.Red})
		buffer.Set(2, 0, 'b', style.Style{})
		buffer.Set(0, 1, 'c', style.Style{Fg: style.Green})
		var out strings.Builder
		writer := NewWriter(&out, false)

		if err := writer.WriteAll(buffer, 0); err != nil {
			t.Fatalf("WriteAll() error = %v", err)
		}
		const want = "\x1b[31ma\x1b[0m b\r\n\x1b[32mc\x1b[0m\x1b[1;1H"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_write_a_window_of_rows_and_erase_their_tails", func(t *testing.T) {
		buffer := NewBuffer(5, 4)
		for y, r := range []rune{'a', 'b', 'c', 'd'} {
			buffer.Set(0, y, r, style.Style{})
		}
		var out strings.Builder
		writer := NewWriter(&out, false)

		if err := writer.WriteRows(buffer, 2, 2); err != nil {
			t.Fatalf("WriteRows() error = %v", err)
		}
		const want = "\x1b[1;1Hc\x1b[K\x1b[2;1Hd\x1b[K"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_write_a_resized_frame_through_the_full_screen_fast_path", func(t *testing.T) {
		previous := NewBuffer(3, 1)
		next := NewBuffer(5, 1)
		next.Set(0, 0, 'a', style.Style{})
		var out strings.Builder
		writer := NewWriter(&out, false)

		if err := writer.WriteWindow(previous, next, 0); err != nil {
			t.Fatalf("WriteWindow() error = %v", err)
		}
		const want = "\x1b[1;1Ha"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})
}

func BenchmarkPhase1UnchangedTrackedFrame(b *testing.B) {
	tree := element.Box{
		Style: element.BoxStyle{Background: style.Blue, Border: element.BorderOutline{}},
		Children: []element.Element{
			element.Text{Child: "hello benchmark"},
		},
	}
	previous := NewBuffer(30, 3)
	previous.Prepare(nil, 30, 3)
	tree.Paint(element.NewPainter(previous, element.Rect{Width: 30, Height: 3}))
	previous.FinishFrame(nil)
	next := NewBuffer(30, 3)
	writer := NewWriter(io.Discard, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		next.Prepare(previous, 30, 3)
		tree.Paint(element.NewPainter(next, element.Rect{Width: 30, Height: 3}))
		next.FinishFrame(previous)
		if err := writer.Write(previous, next); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPhase1WriteAll(b *testing.B) {
	buffer := NewBuffer(120, 40)
	for y := 0; y < buffer.Size().Height; y++ {
		for x := 0; x < buffer.Size().Width; x++ {
			buffer.Set(x, y, 'a', style.Style{})
		}
	}
	writer := NewWriter(io.Discard, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writer.WriteAll(buffer, 0); err != nil {
			b.Fatal(err)
		}
	}
}
