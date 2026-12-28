package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

// column returns the strings as a column of one-line rows.
func column(rows ...string) element.Element {
	children := make([]element.Element, len(rows))
	for i, row := range rows {
		children[i] = element.Text{Child: row}
	}
	return element.Box{Children: children}
}

// TestInlineAppend pins what an appended row costs once the block fills the screen: the
// terminal scrolls, the rows above stay in its scrollback, and only the new row is
// written. It is what makes an inline log grow by scrolling rather than repainting.
func TestInlineAppend(t *testing.T) {
	t.Run("should_scroll_and_write_only_the_new_row_when_the_block_is_full", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		full := func(Frame) element.Element { return column("a", "b", "c") }
		grown := func(Frame) element.Element { return column("a", "b", "c", "d") }

		firstErr := engine.draw(full)
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(grown)
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		delta := out.String()[len(before):]
		const want = "\x1b[3;1H\r\n\x1b[1;1H" + "\x1b[2B\rd\x1b[2A\r"
		if delta != want {
			t.Fatalf("frame delta = %q, want %q", delta, want)
		}
		if engine.treeHeight != 4 {
			t.Fatalf("treeHeight = %d, want 4", engine.treeHeight)
		}
		if engine.reserved != 3 {
			t.Fatalf("reserved = %d, want the block to stay at the viewport height 3", engine.reserved)
		}
	})

	t.Run("should_show_the_new_row_at_the_bottom_after_the_scroll", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)

		firstErr := engine.draw(func(Frame) element.Element { return column("a", "b", "c") })
		secondErr := engine.draw(func(Frame) element.Element { return column("a", "b", "c", "d") })

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		if engine.windowTop != 1 {
			t.Fatalf("windowTop = %d, want the window to start at the second row", engine.windowTop)
		}
		got := trimmedLines(engine.front)
		if len(got) != 3 || got[0] != "b" || got[2] != "d" {
			t.Fatalf("window buffer = %v, want the window rows [b c d]", got)
		}
		if size := engine.front.Size(); size.Height != 3 {
			t.Fatalf("window buffer height = %d, want the viewport rows 3", size.Height)
		}
	})

	t.Run("should_append_without_rewriting_existing_rows_when_the_block_is_not_full", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)

		firstErr := engine.draw(func(Frame) element.Element { return column("a") })
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(func(Frame) element.Element { return column("a", "b") })
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		delta := out.String()[len(before):]
		const want = "\x1b[3;1H\r\n\x1b[3;1H\x1b[J\x1b[2;1H\r" + "\x1b[1B\rb\x1b[1A\r"
		if delta != want {
			t.Fatalf("frame delta = %q, want %q", delta, want)
		}
		if strings.Contains(delta, "\ra") {
			t.Fatalf("frame delta = %q, want the existing row left untouched", delta)
		}
	})

	t.Run("should_update_an_existing_row_by_diff_when_a_row_is_appended", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 4)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)

		firstErr := engine.draw(func(Frame) element.Element { return column("a") })
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(func(Frame) element.Element { return column("z", "b") })
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		delta := out.String()[len(before):]
		if !strings.Contains(delta, "\rz") {
			t.Fatalf("frame delta = %q, want the changed first row written by diff", delta)
		}
		if !strings.Contains(delta, "\rb") {
			t.Fatalf("frame delta = %q, want the appended row written", delta)
		}
		if strings.Contains(delta, "\ra") {
			t.Fatalf("frame delta = %q, want no rewrite of the previous value", delta)
		}
	})

	t.Run("should_clear_only_the_removed_rows_when_the_block_shrinks", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 4)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)

		firstErr := engine.draw(func(Frame) element.Element { return column("a", "b", "c") })
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(func(Frame) element.Element { return column("a", "b") })
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		delta := out.String()[len(before):]
		if !strings.Contains(delta, "\x1b[J") {
			t.Fatalf("frame delta = %q, want the removed rows cleared", delta)
		}
		if strings.Contains(delta, "\ra") || strings.Contains(delta, "\rb") {
			t.Fatalf("frame delta = %q, want the remaining rows left untouched", delta)
		}
		if engine.reserved != 2 {
			t.Fatalf("reserved = %d, want 2", engine.reserved)
		}
	})

	t.Run("should_repaint_the_window_when_a_full_block_shrinks", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)

		grownErr := engine.draw(func(Frame) element.Element { return column("a", "b", "c", "d") })
		_ = engine.term.Flush()
		before := out.String()
		shrunkErr := engine.draw(func(Frame) element.Element { return column("a", "b", "c") })
		_ = engine.term.Flush()

		if grownErr != nil || shrunkErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", grownErr, shrunkErr)
		}
		if engine.windowTop != 0 {
			t.Fatalf("windowTop = %d, want 0 after the window moved back", engine.windowTop)
		}
		delta := out.String()[len(before):]
		if strings.Contains(delta, "\x1b[2J") || strings.Contains(delta, "\x1b[H") || strings.Contains(delta, "\x1b[3J") {
			t.Fatalf("frame delta = %q, want no screen clear or scrollback erase", delta)
		}
		if strings.Contains(delta, "\r\n") {
			t.Fatalf("frame delta = %q, want no terminal scroll", delta)
		}
		for row, want := range map[string]string{"a": "\x1b[1;1Ha", "b": "\x1b[2;1Hb", "c": "\x1b[3;1Hc"} {
			if !strings.Contains(delta, want) {
				t.Fatalf("frame delta = %q, want row %q repainted in place", delta, row)
			}
		}
	})

	t.Run("should_scroll_by_every_appended_row_when_several_arrive_at_once", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)

		firstErr := engine.draw(func(Frame) element.Element { return column("a", "b", "c") })
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(func(Frame) element.Element { return column("a", "b", "c", "d", "e") })
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		delta := out.String()[len(before):]
		const want = "\x1b[3;1H\r\n\r\n\x1b[1;1H" + "\x1b[1B\rd\x1b[1B\re\x1b[2A\r"
		if delta != want {
			t.Fatalf("frame delta = %q, want %q", delta, want)
		}
	})
}

// TestInlineBigGrowth pins what a frame that jumps by a whole screen or more
// costs: the previous screen scrolls away whole, so the rows in between must
// be printed in order instead of diffed into a window that skipped them.
func TestInlineBigGrowth(t *testing.T) {
	t.Run("should_print_every_row_in_order_when_the_block_grows_past_a_screen", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)

		firstErr := engine.draw(func(Frame) element.Element { return column("a", "b", "c") })
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(func(Frame) element.Element { return column("a", "b", "c", "d", "e", "f") })
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		delta := out.String()[len(before):]
		const want = "\x1b[1;1H\x1b[J" +
			"a\x1b[K\r\nb\x1b[K\r\nc\x1b[K\r\nd\x1b[K\r\ne\x1b[K\r\nf\x1b[K" +
			"\x1b[1;1H"
		if delta != want {
			t.Fatalf("frame delta = %q, want %q", delta, want)
		}
		if engine.windowTop != 3 {
			t.Fatalf("windowTop = %d, want 3", engine.windowTop)
		}
	})
}
