package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

// mirrorBuffer copies the cells of src into a fresh buffer, so a test can diff
// the next window frame against the one that was on screen.
func mirrorBuffer(src *renderer.Buffer) *renderer.Buffer {
	size := src.Size()
	mirror := renderer.NewBuffer(size.Width, size.Height)
	for y := 0; y < size.Height; y++ {
		for x := 0; x < size.Width; x++ {
			cell := src.Cell(x, y)
			mirror.Set(x, y, cell.Rune, cell.Style)
		}
	}
	return mirror
}

// changedRects reports the cells that differ between previous and next, one
// rect per row, the way the differ bounds a frame.
func changedRects(previous, next *renderer.Buffer) []element.Rect {
	size := next.Size()
	var rects []element.Rect
	for y := 0; y < size.Height; y++ {
		first, last := -1, -1
		for x := 0; x < size.Width; x++ {
			a, b := previous.Cell(x, y), next.Cell(x, y)
			if a == b && previous.MarksAt(x, y) == next.MarksAt(x, y) {
				continue
			}
			if first < 0 {
				first = x
			}
			last = x
		}
		if first >= 0 {
			rects = append(rects, element.Rect{X: first, Y: y, Width: last - first + 1, Height: 1})
		}
	}
	return rects
}

func TestInlineWindowBuffer(t *testing.T) {
	t.Run("should_hold_only_the_viewport_rows_when_the_frame_is_taller", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)

		if err := engine.draw(func(Frame) element.Element { return fiveRows(nil) }); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		for name, buffer := range map[string]*renderer.Buffer{"front": engine.front, "back": engine.back} {
			if got := buffer.Size(); got != (element.Size{Width: 10, Height: 3}) {
				t.Fatalf("%s buffer size = %v, want the viewport rows {10 3}", name, got)
			}
		}
		if got := trimmedLines(engine.front); len(got) != 3 || got[0] != "c" || got[1] != "d" || got[2] != "e" {
			t.Fatalf("window rows = %v, want the last three rows [c d e]", got)
		}
	})

	t.Run("should_hold_the_content_rows_when_the_frame_fits", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 4)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)

		if err := engine.draw(func(Frame) element.Element { return column("a", "b") }); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		if got := engine.front.Size(); got != (element.Size{Width: 10, Height: 2}) {
			t.Fatalf("window buffer size = %v, want the content rows {10 2}", got)
		}
	})

	t.Run("should_bound_window_damage_to_the_changed_rows", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)

		if err := engine.draw(func(Frame) element.Element { return fiveRows(nil) }); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		previous := mirrorBuffer(engine.front)
		changed := func(Frame) element.Element {
			return column("a", "b", "c", "D", "e!")
		}
		if err := engine.draw(changed); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		want := changedRects(previous, engine.front)
		delta, ok := engine.front.FrameDelta(previous)
		if !ok || delta.Full {
			t.Fatalf("FrameDelta() = ok %v full %v, want a bounded delta", ok, delta.Full)
		}
		got := delta.Region.Rects()
		covered := func(x, y int) bool {
			for _, rect := range got {
				if x >= rect.X && x < rect.X+rect.Width && y >= rect.Y && y < rect.Y+rect.Height {
					return true
				}
			}
			return false
		}
		for _, rect := range want {
			for x := rect.X; x < rect.X+rect.Width; x++ {
				if !covered(x, rect.Y) {
					t.Fatalf("delta rects = %v, want the changed cell (%d,%d) covered", got, x, rect.Y)
				}
			}
		}
		size := engine.front.Size()
		for y := 0; y < size.Height; y++ {
			if y == 1 || y == 2 {
				continue
			}
			for x := 0; x < size.Width; x++ {
				if covered(x, y) {
					t.Fatalf("delta rects = %v, want row %d untouched", got, y)
				}
			}
		}
	})
}

func TestInlineWindowResize(t *testing.T) {
	rows := func(prefix string) func(Frame) element.Element {
		return func(Frame) element.Element {
			return column(prefix+"1", prefix+"2", prefix+"3", prefix+"4")
		}
	}

	t.Run("should_clear_the_scrollback_and_reprint_on_a_width_change", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 4)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		engine.printStart = true
		if err := engine.draw(rows("")); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		_ = engine.term.Flush()
		mark := out.Len()

		engine.resizeTo(element.Size{Width: 6, Height: 4})
		if err := engine.draw(rows("")); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		_ = engine.term.Flush()
		delta := out.String()[mark:]
		if !strings.Contains(delta, "\x1b[2J\x1b[H\x1b[3J") {
			t.Fatalf("width resize delta = %q, want the screen and scrollback cleared", delta)
		}
		for _, row := range []string{"1", "2", "3", "4"} {
			if !strings.Contains(delta, row) {
				t.Fatalf("width resize delta = %q, want every row reprinted", delta)
			}
		}
	})

	t.Run("should_keep_the_scrollback_and_move_the_window_on_a_height_change", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 4)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		engine.printStart = true
		if err := engine.draw(rows("")); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		_ = engine.term.Flush()
		mark := out.Len()

		engine.resizeTo(element.Size{Width: 10, Height: 2})
		if err := engine.draw(rows("")); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		_ = engine.term.Flush()
		delta := out.String()[mark:]
		if strings.Contains(delta, "\x1b[3J") {
			t.Fatalf("height resize delta = %q, want the scrollback kept", delta)
		}
		if !strings.Contains(delta, "\x1b[2J\x1b[H") {
			t.Fatalf("height resize delta = %q, want the visible screen redrawn", delta)
		}
		if engine.windowTop != 2 {
			t.Fatalf("windowTop = %d, want the window moved down to row 2", engine.windowTop)
		}
		if got := engine.front.Size(); got != (element.Size{Width: 10, Height: 2}) {
			t.Fatalf("window buffer size = %v, want the new viewport rows {10 2}", got)
		}
		for _, want := range []string{"3\x1b[K", "4\x1b[K"} {
			if !strings.Contains(delta, want) {
				t.Fatalf("height resize delta = %q, want the new window row %q written", delta, want)
			}
		}
		for _, gone := range []string{"1\x1b[K", "2\x1b[K"} {
			if strings.Contains(delta, gone) {
				t.Fatalf("height resize delta = %q, want row %q out of the window", delta, gone)
			}
		}
	})
}
