package renderer_test

import (
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestBufferSet(t *testing.T) {
	t.Run("should_store_rune_and_style_when_cell_is_set", func(t *testing.T) {
		buffer := renderer.NewBuffer(3, 1)

		buffer.Set(1, 0, 'x', style.Style{Fg: style.Red})

		got := buffer.Cell(1, 0)
		want := renderer.Cell{Rune: 'x', Style: style.Style{Fg: style.Red}}
		if got != want {
			t.Fatalf("Cell(1,0) = %+v, want %+v", got, want)
		}
	})

	t.Run("should_mark_continuation_when_rune_is_wide", func(t *testing.T) {
		buffer := renderer.NewBuffer(3, 1)

		buffer.Set(0, 0, '日', style.Style{})

		if got := buffer.Cell(0, 0); got.Rune != '日' || got.Wide {
			t.Fatalf("Cell(0,0) = %+v, want the wide rune and Wide false", got)
		}
		if got := buffer.Cell(1, 0); !got.Wide {
			t.Fatalf("Cell(1,0) = %+v, want Wide true", got)
		}
	})

	t.Run("should_ignore_set_when_coordinates_are_outside_buffer", func(t *testing.T) {
		buffer := renderer.NewBuffer(3, 1)

		buffer.Set(-1, 0, 'a', style.Style{})
		buffer.Set(3, 0, 'b', style.Style{})
		buffer.Set(0, 1, 'c', style.Style{})

		if got := buffer.Lines(); len(got) != 1 || got[0] != "   " {
			t.Fatalf("Lines() = %q, want %q", got, []string{"   "})
		}
	})
}

func TestBufferClearResetsReuseBuffer(t *testing.T) {
	buffer := renderer.NewReuseBuffer(2, 2)
	buffer.Set(0, 0, 'x', style.Style{})
	buffer.Clear()
	got := buffer.Lines()
	want := []string{"  ", "  "}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("Lines() after Clear = %q, want %q", got, want)
	}
}

func TestBufferLines(t *testing.T) {
	t.Run("should_fill_every_row_with_spaces_when_buffer_is_new", func(t *testing.T) {
		buffer := renderer.NewBuffer(2, 2)

		got := buffer.Lines()

		want := []string{"  ", "  "}
		if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Fatalf("Lines() = %q, want %q", got, want)
		}
	})

	t.Run("should_render_runes_when_cells_were_written", func(t *testing.T) {
		buffer := renderer.NewBuffer(4, 1)
		buffer.Set(0, 0, 'h', style.Style{})
		buffer.Set(1, 0, 'i', style.Style{})

		got := buffer.Lines()

		if got[0] != "hi  " {
			t.Fatalf("Lines()[0] = %q, want %q", got[0], "hi  ")
		}
	})
}

func TestBufferResize(t *testing.T) {
	t.Run("should_drop_cells_when_buffer_shrinks", func(t *testing.T) {
		buffer := renderer.NewBuffer(4, 2)
		buffer.Set(3, 1, 'x', style.Style{})

		buffer.Resize(2, 1)

		if got := buffer.Size(); got != (element.Size{Width: 2, Height: 1}) {
			t.Fatalf("Size() = %v, want %v", got, element.Size{Width: 2, Height: 1})
		}
		if got := buffer.Lines(); len(got) != 1 || got[0] != "  " {
			t.Fatalf("Lines() = %q, want %q", got, []string{"  "})
		}
	})

	t.Run("should_clear_cells_when_buffer_grows", func(t *testing.T) {
		buffer := renderer.NewBuffer(2, 1)
		buffer.Set(0, 0, 'x', style.Style{})

		buffer.Resize(3, 2)

		if got := buffer.Lines(); got[0] != "   " || got[1] != "   " {
			t.Fatalf("Lines() = %q, want two blank rows", got)
		}
	})
}

func TestBufferTruncate(t *testing.T) {
	t.Run("should_keep_the_rows_when_the_buffer_shrinks", func(t *testing.T) {
		buffer := renderer.NewBuffer(3, 3)
		buffer.Set(0, 0, 'a', style.Style{})
		buffer.Set(0, 1, 'b', style.Style{})

		buffer.Truncate(2)

		if got := buffer.Size(); got != (element.Size{Width: 3, Height: 2}) {
			t.Fatalf("Size() = %v, want {3 2}", got)
		}
		if got := buffer.Lines(); len(got) != 2 || got[0] != "a  " || got[1] != "b  " {
			t.Fatalf("Lines() = %q, want the kept rows", got)
		}
	})

	t.Run("should_ignore_a_height_that_is_not_smaller", func(t *testing.T) {
		buffer := renderer.NewBuffer(3, 2)
		buffer.Set(0, 1, 'b', style.Style{})

		buffer.Truncate(4)

		if got := buffer.Size(); got != (element.Size{Width: 3, Height: 2}) {
			t.Fatalf("Size() = %v, want {3 2}", got)
		}
		if got := buffer.Lines()[1]; got != "b  " {
			t.Fatalf("row 1 = %q, want %q", got, "b  ")
		}
	})
}

func TestBufferSetText(t *testing.T) {
	t.Run("should_write_a_run_and_report_its_extent_when_tracked", func(t *testing.T) {
		buffer := renderer.NewBuffer(6, 1)
		buffer.Prepare(nil, 6, 1)

		buffer.SetText(1, 0, "abc", style.Style{})

		if got := buffer.Lines()[0]; got != " abc  " {
			t.Fatalf("row = %q, want %q", got, " abc  ")
		}
		if got := buffer.RowExtent(0); got != 4 {
			t.Fatalf("RowExtent(0) = %d, want 4", got)
		}
	})

	t.Run("should_keep_the_extent_when_a_repainted_cell_is_unchanged", func(t *testing.T) {
		previous := renderer.NewBuffer(6, 1)
		previous.SetText(0, 0, "abc", style.Style{})
		buffer := renderer.NewBuffer(6, 1)
		buffer.Prepare(previous, 6, 1)

		buffer.SetText(0, 0, "abc", style.Style{})

		if got := buffer.RowExtent(0); got != 3 {
			t.Fatalf("RowExtent(0) = %d, want 3 after an unchanged repaint", got)
		}
	})
}
