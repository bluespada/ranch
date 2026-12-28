package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

// fiveRows returns a column of five one-line rows, which is taller than a three row
// frame, so a test can see which end of it survives.
func fiveRows(last func()) element.Element {
	return element.Box{Children: []element.Element{
		element.Text{Child: "a"},
		element.Text{Child: "b"},
		element.Text{Child: "c"},
		element.Text{Child: "d"},
		element.Text{Child: "e", OnClick: last},
	}}
}

// tailEngine returns an engine drawing onto a 10 by 3 screen.
func tailEngine(out *strings.Builder, mode screen.Mode) *Engine {
	engine := &Engine{
		term:   renderer.OpenTerminal(nil, out),
		state:  state.New(mode, 10, 3),
		front:  renderer.NewBuffer(10, 3),
		back:   renderer.NewBuffer(10, 3),
		output: true,
	}
	engine.writer = renderer.NewWriter(engine.term.Writer(), mode == screen.Inline)
	return engine
}

// trimmedLines reports the rows of a buffer without their trailing blanks.
func trimmedLines(buffer *renderer.Buffer) []string {
	lines := buffer.Lines()
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return lines
}

func TestTailWindow(t *testing.T) {
	t.Run("should_show_the_last_rows_when_the_tree_is_taller_than_the_alternate_screen", func(t *testing.T) {
		var out strings.Builder
		engine := tailEngine(&out, screen.Alt)
		root := func(Frame) element.Element { return fiveRows(nil) }

		err := engine.draw(root)
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		if engine.windowTop != 2 {
			t.Fatalf("windowTop = %d, want 2", engine.windowTop)
		}
		if got := engine.front.Size(); got != (element.Size{Width: 10, Height: 5}) {
			t.Fatalf("buffer size = %v, want the whole frame {10 5}", got)
		}
		const want = "\x1b[1;1Hc\x1b[K\x1b[2;1Hd\x1b[K\x1b[3;1He\x1b[K"
		if out.String() != want {
			t.Fatalf("output = %q, want the last three rows %q", out.String(), want)
		}
	})

	t.Run("should_show_the_last_rows_when_the_tree_is_taller_than_the_inline_block", func(t *testing.T) {
		var out strings.Builder
		engine := tailEngine(&out, screen.Inline)

		err := engine.draw(func(Frame) element.Element { return fiveRows(nil) })
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		if engine.windowTop != 2 {
			t.Fatalf("windowTop = %d, want 2", engine.windowTop)
		}
		if engine.reserved != 3 {
			t.Fatalf("reserved = %d, want the block to hold the viewport height 3", engine.reserved)
		}
		const tail = "\x1b[1;1Hc\x1b[K\x1b[2;1Hd\x1b[K\x1b[3;1He\x1b[K"
		if !strings.Contains(out.String(), tail) {
			t.Fatalf("output = %q, want the last three rows %q", out.String(), tail)
		}
		if size := engine.front.Size(); size.Height != 3 {
			t.Fatalf("window buffer height = %d, want the viewport rows 3", size.Height)
		}
	})

	t.Run("should_click_a_row_that_is_in_the_window", func(t *testing.T) {
		var out strings.Builder
		var clicks int
		engine := tailEngine(&out, screen.Alt)
		root := func(Frame) element.Element {
			return fiveRows(func() { clicks++ })
		}

		drawErr := engine.draw(root)
		engine.dispatch(press(0, 2), Hooks{})
		engine.dispatch(release(0, 2), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if clicks != 1 {
			t.Fatalf("clicks = %d, want 1", clicks)
		}
	})

	t.Run("should_not_click_a_row_that_is_above_the_window", func(t *testing.T) {
		var out strings.Builder
		var clicks int
		engine := tailEngine(&out, screen.Alt)
		root := func(Frame) element.Element {
			return fiveRows(func() { clicks++ })
		}

		drawErr := engine.draw(root)
		engine.dispatch(press(0, 0), Hooks{})
		engine.dispatch(release(0, 0), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if clicks != 0 {
			t.Fatalf("clicks = %d, want 0", clicks)
		}
	})
}
