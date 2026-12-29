package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
	"github.com/bluespada/ranch/pkg/style"
)

// sizeEngine returns an engine drawing onto a width by height screen in mode.
func sizeEngine(out *strings.Builder, mode screen.Mode, width, height int) *Engine {
	engine := &Engine{
		term:   renderer.OpenTerminal(nil, out),
		state:  state.New(mode, width, height),
		front:  renderer.NewBuffer(width, height),
		back:   renderer.NewBuffer(width, height),
		output: true,
	}
	engine.writer = renderer.NewWriter(engine.term.Writer(), mode == screen.Inline)
	return engine
}

// longText is one line that fits a 20 column frame and wraps in a 10 column one.
func longText(Frame) element.Element {
	return element.Text{Child: "abcdefghijkl"}
}

func TestInlineRepeatedWidthResizeKeepsBlankCells(t *testing.T) {
	var out strings.Builder
	engine := inlineEngine(&out, 20, 10)
	engine.writer = renderer.NewWriter(engine.term.Writer(), true)
	tree := func(Frame) element.Element {
		return element.Box{
			Style: element.BoxStyle{
				Width:   10,
				Height:  3,
				Border:  element.BorderOutline{},
				Padding: element.Padding{Left: 1, Right: 1},
			},
			Children: []element.Element{element.Text{Child: "ab"}},
		}
	}
	for range 2 {
		if err := engine.draw(tree); err != nil {
			t.Fatalf("draw() before resize error = %v", err)
		}
		_ = engine.term.Flush()
	}
	before := out.Len()
	engine.resizeToMode(element.Size{Width: 12, Height: 10})
	if err := engine.draw(tree); err != nil {
		t.Fatalf("draw() after resize error = %v", err)
	}
	_ = engine.term.Flush()
	delta := out.String()[before:]
	if strings.ContainsRune(delta, '\x00') {
		t.Fatalf("resize output contains NUL cells: %q", delta)
	}
}

func TestResizeRepaint(t *testing.T) {
	t.Run("should_run_the_resize_lifecycle_when_forced_at_the_same_size", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 20, 10)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		engine.front.Set(0, 0, 'x', style.Style{})
		engine.back.Set(0, 0, 'y', style.Style{})
		engine.inlineWindowValid = true
		engine.reserved = 3
		engine.blockTop = 4
		engine.drawn = true

		engine.resizeToMode(element.Size{Width: 20, Height: 10})
		_ = engine.term.Flush()

		if engine.inlineWindowValid {
			t.Fatal("inlineWindowValid = true, want false")
		}
		if engine.reserved != 0 {
			t.Fatalf("reserved = %d, want 0", engine.reserved)
		}
		if engine.blockTop != 0 {
			t.Fatalf("blockTop = %d, want 0", engine.blockTop)
		}
		if got := engine.front.RowExtent(0); got != 0 {
			t.Fatalf("front row 0 extent = %d, want cleared buffer", got)
		}
		if !engine.reflow {
			t.Fatal("reflow = false, want true at the same size")
		}
		if out.String() != "[?2026h" {
			t.Fatalf("output = %q, want the synchronized block opened until the next frame", out.String())
		}
	})

	t.Run("should_reflow_when_forced_resize_changes_width", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 20, 10)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)

		engine.resizeToMode(element.Size{Width: 10, Height: 10})

		if !engine.reflow {
			t.Fatal("reflow = false, want true after a forced width resize")
		}
	})

	t.Run("should_resize_both_buffers_to_the_new_geometry", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)

		engine.resizeToMode(element.Size{Width: 7, Height: 2})

		if got := engine.front.Size(); got != (element.Size{Width: 7, Height: 2}) {
			t.Fatalf("front size = %v, want {7 2}", got)
		}
		if got := engine.back.Size(); got != (element.Size{Width: 7, Height: 2}) {
			t.Fatalf("back size = %v, want {7 2}", got)
		}
	})

	t.Run("should_empty_the_previous_frame_when_the_size_changes", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		drawErr := engine.draw(func(Frame) element.Element { return column("ab") })
		_ = engine.term.Flush()

		engine.resizeToMode(element.Size{Width: 7, Height: 2})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if got := engine.front.RowExtent(0); got != 0 {
			t.Fatalf("front row 0 extent = %d, want an empty previous frame", got)
		}
	})

	t.Run("should_rewrap_the_tree_when_only_the_width_changes", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 20, 3)
		firstErr := engine.draw(longText)

		engine.resizeToMode(element.Size{Width: 10, Height: 3})
		secondErr := engine.draw(longText)

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		got := trimmedLines(engine.front)
		if len(got) != 2 || got[0] != "abcdefghij" || got[1] != "kl" {
			t.Fatalf("rows = %v, want [abcdefghij kl]", got)
		}
	})

	t.Run("should_show_the_tail_when_only_the_height_changes", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 20, 5)
		firstErr := engine.draw(func(Frame) element.Element { return column("a", "b", "c", "d") })

		engine.resizeToMode(element.Size{Width: 20, Height: 2})
		secondErr := engine.draw(func(Frame) element.Element { return column("a", "b", "c", "d") })

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		if engine.windowTop != 2 {
			t.Fatalf("windowTop = %d, want the window to start at the third row", engine.windowTop)
		}
		got := trimmedLines(engine.front)
		if len(got) != 4 || got[0] != "a" || got[3] != "d" {
			t.Fatalf("buffer = %v, want the whole frame [a b c d]", got)
		}
	})

	t.Run("should_rewrap_the_tree_when_both_sizes_change", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 20, 5)
		firstErr := engine.draw(longText)

		engine.resizeToMode(element.Size{Width: 10, Height: 2})
		secondErr := engine.draw(longText)

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		got := trimmedLines(engine.front)
		if len(got) != 2 || got[0] != "abcdefghij" || got[1] != "kl" {
			t.Fatalf("rows = %v, want [abcdefghij kl]", got)
		}
	})

	t.Run("should_write_nothing_on_the_frame_after_a_reflow", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 20, 10)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		tree := func(Frame) element.Element { return column("a", "b") }

		engine.resizeToMode(element.Size{Width: 12, Height: 10})
		firstErr := engine.draw(tree)
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(tree)
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		if out.String() != before {
			t.Fatalf("second frame output = %q, want the reflow to leave nothing to paint", out.String()[len(before):])
		}
	})

	t.Run("should_clear_the_scrollback_when_only_the_height_changes", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 20, 10)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		tree := func(Frame) element.Element { return column("a", "b") }

		engine.resizeToMode(element.Size{Width: 20, Height: 8})
		err := engine.draw(tree)
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		if !strings.Contains(out.String(), "\x1b[3J") {
			t.Fatalf("output = %q, want the scrollback cleared and the frame reprinted", out.String())
		}
	})

	t.Run("should_keep_a_scrolled_back_alt_offset_across_a_height_resize", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 20, 4)
		if err := engine.draw(func(Frame) element.Element { return column("a", "b", "c", "d", "e", "f") }); err != nil {
			t.Fatal(err)
		}
		engine.scrollOnLoop(-2)
		if err := engine.draw(func(Frame) element.Element { return column("a", "b", "c", "d", "e", "f") }); err != nil {
			t.Fatal(err)
		}
		before := engine.scrollOffset
		engine.resizeToMode(element.Size{Width: 20, Height: 3})
		if err := engine.draw(func(Frame) element.Element { return column("a", "b", "c", "d", "e", "f") }); err != nil {
			t.Fatal(err)
		}
		if engine.scrollOffset != before {
			t.Fatalf("scrollOffset after resize = %d, want %d", engine.scrollOffset, before)
		}
	})

	t.Run("should_write_every_painted_cell_on_the_frame_after_the_resize", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 20, 3)
		firstErr := engine.draw(longText)
		_ = engine.term.Flush()

		engine.resizeToMode(element.Size{Width: 10, Height: 3})
		before := out.String()
		secondErr := engine.draw(longText)
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		delta := out.String()[len(before):]
		if !strings.Contains(delta, "abcdefghij") || !strings.Contains(delta, "kl") {
			t.Fatalf("frame delta = %q, want both wrapped rows written again", delta)
		}
	})
}
