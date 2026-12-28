package engine

import (
	"errors"
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestNativeCursor(t *testing.T) {
	t.Run("should_show_the_terminal_cursor_at_the_focused_caret", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{
			term:   renderer.OpenTerminal(nil, &out),
			state:  state.New(screen.Alt, 12, 3),
			front:  renderer.NewBuffer(12, 3),
			back:   renderer.NewBuffer(12, 3),
			output: true,
		}
		engine.writer = renderer.NewWriter(engine.term.Writer(), false)
		field := element.Input{
			Value:   "hi",
			Focused: true,
			Style:   element.InputStyle{CursorNative: true},
		}

		if err := engine.draw(func(Frame) element.Element { return field }); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		_ = engine.term.Flush()

		if !strings.Contains(out.String(), "\x1b[?25h") {
			t.Fatalf("output = %q, want the terminal cursor shown", out.String())
		}
		want := element.Rect{X: 2, Y: 0, Width: 1, Height: 1}
		if !engine.nativeCursorShown || engine.nativeCursor != want {
			t.Fatalf("native cursor = %v shown=%v, want %v shown", engine.nativeCursor, engine.nativeCursorShown, want)
		}
	})

	t.Run("should_keep_the_inline_cursor_visible_on_an_incremental_frame", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 12, 3)
		engine.output = true
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		field := element.Input{
			Value:   "a",
			Focused: true,
			Style:   element.InputStyle{CursorNative: true},
		}
		root := func(Frame) element.Element { return field }
		if err := engine.draw(root); err != nil {
			t.Fatalf("first draw() error = %v", err)
		}
		field.Value = "ab"
		if err := engine.draw(root); err != nil {
			t.Fatalf("second draw() error = %v", err)
		}
		want := element.Rect{X: 2, Y: 0, Width: 1, Height: 1}
		if !engine.nativeCursorShown || engine.nativeCursor != want {
			t.Fatalf("native cursor = %v shown=%v, want %v shown", engine.nativeCursor, engine.nativeCursorShown, want)
		}
	})

	t.Run("should_park_the_inline_cursor_from_the_block_top_after_the_block_grows", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{
			term:   renderer.OpenTerminal(nil, &out),
			state:  state.New(screen.Inline, 10, 5),
			output: true,
		}
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		engine.blockTop = 2
		engine.reserved = 1
		engine.treeHeight = 1
		engine.writer.SetCursor(1, 3)

		if err := engine.extendInline(2, 5); err != nil {
			t.Fatalf("extendInline() error = %v", err)
		}
		out.Reset()
		if err := engine.writer.ParkCursor(); err != nil {
			t.Fatalf("ParkCursor() error = %v", err)
		}
		_ = engine.term.Flush()

		if strings.Contains(out.String(), "\x1b[1A") {
			t.Fatalf("output = %q, want the parked cursor to stay on the block top", out.String())
		}
		if !strings.Contains(out.String(), "\x1b[?25l") {
			t.Fatalf("output = %q, want the terminal cursor hidden", out.String())
		}
	})

	t.Run("should_follow_a_controlled_cursor_with_keybinds", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{
			term:   renderer.OpenTerminal(nil, &out),
			state:  state.New(screen.Alt, 12, 3),
			front:  renderer.NewBuffer(12, 3),
			back:   renderer.NewBuffer(12, 3),
			output: true,
		}
		engine.writer = renderer.NewWriter(engine.term.Writer(), false)
		cursor := element.InputCursor{X: 0}
		field := element.Input{
			Value:   "abc",
			Focused: true,
			Cursor:  &cursor,
			Style: element.InputStyle{
				CursorNative: true,
				CurPosHandler: func(key input.Key, x, _ int) (int, int, error) {
					switch key.Code {
					case 'l':
						return x + 1, 0, nil
					case 'h':
						return x - 1, 0, nil
					}
					return 0, 0, errors.New("unhandled")
				},
			},
		}

		if err := engine.draw(func(Frame) element.Element { return field }); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		engine.dispatch(keyPress('l', "l"), Hooks{})
		engine.dispatch(keyPress('l', "l"), Hooks{})
		if err := engine.draw(func(Frame) element.Element { return field }); err != nil {
			t.Fatalf("second draw() error = %v", err)
		}
		if cursor.X != 2 {
			t.Fatalf("cursor.X = %d, want 2 after two keybind moves", cursor.X)
		}
		want := element.Rect{X: 2, Y: 0, Width: 1, Height: 1}
		if engine.nativeCursor != want {
			t.Fatalf("nativeCursor = %v, want %v", engine.nativeCursor, want)
		}
	})

	t.Run("should_hide_the_terminal_cursor_when_the_input_blurs", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{
			term:   renderer.OpenTerminal(nil, &out),
			state:  state.New(screen.Alt, 12, 3),
			front:  renderer.NewBuffer(12, 3),
			back:   renderer.NewBuffer(12, 3),
			output: true,
		}
		engine.writer = renderer.NewWriter(engine.term.Writer(), false)
		focused := element.Input{
			Value:   "hi",
			Focused: true,
			Style:   element.InputStyle{CursorNative: true},
		}
		blurred := focused
		blurred.Focused = false

		if err := engine.draw(func(Frame) element.Element { return focused }); err != nil {
			t.Fatalf("draw() focused error = %v", err)
		}
		_ = engine.term.Flush()
		out.Reset()

		if err := engine.draw(func(Frame) element.Element { return blurred }); err != nil {
			t.Fatalf("draw() blurred error = %v", err)
		}
		_ = engine.term.Flush()

		if !strings.Contains(out.String(), "\x1b[?25l") {
			t.Fatalf("output = %q, want the terminal cursor hidden", out.String())
		}
		if engine.nativeCursorShown {
			t.Fatal("nativeCursorShown = true, want false after blur")
		}
	})
}

func TestApplyNativeCursor(t *testing.T) {
	t.Run("should_place_the_inline_cursor_relative_to_the_window_top", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{
			term:   renderer.OpenTerminal(nil, &out),
			state:  state.New(screen.Inline, 10, 5),
			output: true,
		}
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		engine.nativeCursor = element.Rect{X: 1, Y: 3, Width: 1, Height: 1}
		engine.nativeCursorSet = true
		engine.windowTop = 1

		if err := engine.applyNativeCursor(element.Size{Width: 10, Height: 5}, 4); err != nil {
			t.Fatalf("applyNativeCursor() error = %v", err)
		}
		_ = engine.term.Flush()

		if !strings.Contains(out.String(), "\x1b[2B") {
			t.Fatalf("output = %q, want the cursor moved two rows below the window top", out.String())
		}
		if !strings.Contains(out.String(), "\x1b[?25h") {
			t.Fatalf("output = %q, want the terminal cursor shown", out.String())
		}
	})

	t.Run("should_keep_the_cursor_hidden_when_the_caret_is_outside_the_window", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{
			term:   renderer.OpenTerminal(nil, &out),
			state:  state.New(screen.Inline, 10, 5),
			output: true,
		}
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		engine.nativeCursor = element.Rect{X: 1, Y: 0, Width: 1, Height: 1}
		engine.nativeCursorSet = true
		engine.windowTop = 2

		if err := engine.applyNativeCursor(element.Size{Width: 10, Height: 5}, 3); err != nil {
			t.Fatalf("applyNativeCursor() error = %v", err)
		}
		_ = engine.term.Flush()

		if strings.Contains(out.String(), "\x1b[?25h") {
			t.Fatalf("output = %q, want the cursor hidden above the window", out.String())
		}
	})
}
