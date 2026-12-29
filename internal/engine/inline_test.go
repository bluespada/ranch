package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

// inlineEngine returns an engine that draws inline into a buffer, so a test can
// read the exact bytes the block management emits. Its block starts out unplaced,
// which is the state a run is in until the terminal reports the cursor row.
func inlineEngine(out *strings.Builder, width, height int) *Engine {
	return &Engine{
		term:     renderer.OpenTerminal(nil, out),
		state:    state.New(screen.Inline, width, height),
		front:    renderer.NewBuffer(width, height),
		back:     renderer.NewBuffer(width, height),
		blockTop: -1,
	}
}

func TestAnchorInline(t *testing.T) {
	t.Run("should_start_block_on_the_cursor_row_when_the_row_is_known", func(t *testing.T) {
		sequence, start := anchorInline(2, 3, 12)

		const want = "\x1b[3;1H\x1b[J\r\n\r\n\x1b[2A\r"
		if sequence != want {
			t.Fatalf("sequence = %q, want %q", sequence, want)
		}
		if start != 2 {
			t.Fatalf("start = %d, want 2", start)
		}
	})

	t.Run("should_keep_block_on_the_cursor_row_when_it_ends_on_the_last_row", func(t *testing.T) {
		sequence, start := anchorInline(9, 3, 12)

		const want = "\x1b[10;1H\x1b[J\r\n\r\n\x1b[2A\r"
		if sequence != want {
			t.Fatalf("sequence = %q, want %q", sequence, want)
		}
		if start != 9 {
			t.Fatalf("start = %d, want 9", start)
		}
	})

	t.Run("should_move_block_up_when_it_does_not_fit_below_the_cursor", func(t *testing.T) {
		sequence, start := anchorInline(10, 3, 12)

		const want = "\x1b[11;1H\x1b[J\r\n\r\n\x1b[2A\r"
		if sequence != want {
			t.Fatalf("sequence = %q, want %q", sequence, want)
		}
		if start != 9 {
			t.Fatalf("start = %d, want 9", start)
		}
	})

	t.Run("should_place_block_on_the_last_row_when_it_is_one_row_tall", func(t *testing.T) {
		sequence, start := anchorInline(11, 1, 12)

		const want = "\x1b[12;1H\x1b[J\r"
		if sequence != want {
			t.Fatalf("sequence = %q, want %q", sequence, want)
		}
		if start != 11 {
			t.Fatalf("start = %d, want 11", start)
		}
	})

	t.Run("should_start_block_at_the_top_when_it_is_taller_than_the_screen", func(t *testing.T) {
		sequence, start := anchorInline(1, 5, 2)

		const want = "\x1b[2;1H\x1b[J\r\n\r\n\r\n\r\n\x1b[4A\r"
		if sequence != want {
			t.Fatalf("sequence = %q, want %q", sequence, want)
		}
		if start != 0 {
			t.Fatalf("start = %d, want 0", start)
		}
	})

	t.Run("should_anchor_to_the_last_row_when_the_row_is_unknown", func(t *testing.T) {
		sequence, start := anchorInline(-1, 3, 12)

		const want = "\x1b[J\x1b[12;1H\r\n\r\n\x1b[2A\r"
		if sequence != want {
			t.Fatalf("sequence = %q, want %q", sequence, want)
		}
		if start != 9 {
			t.Fatalf("start = %d, want 9", start)
		}
	})

	t.Run("should_start_at_the_top_when_an_unplaced_block_is_taller_than_the_screen", func(t *testing.T) {
		sequence, start := anchorInline(-1, 5, 2)

		const want = "\x1b[J\x1b[2;1H\r\n\r\n\r\n\r\n\x1b[4A\r"
		if sequence != want {
			t.Fatalf("sequence = %q, want %q", sequence, want)
		}
		if start != 0 {
			t.Fatalf("start = %d, want 0", start)
		}
	})
}

func TestReanchorInline(t *testing.T) {
	t.Run("should_keep_the_block_row_when_content_height_is_unchanged", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 12)
		engine.blockTop = 2

		err := engine.reanchorInline(3, 12)
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("reanchorInline(3, 12) error = %v, want nil", err)
		}
		const want = "\x1b[3;1H\x1b[J\r\n\r\n\x1b[2A\r"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
		if engine.reserved != 3 {
			t.Fatalf("reserved = %d, want 3", engine.reserved)
		}
		if engine.blockTop != 2 {
			t.Fatalf("blockTop = %d, want 2", engine.blockTop)
		}
	})

	t.Run("should_keep_the_block_row_when_content_height_shrinks", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 12)
		engine.blockTop = 2
		engine.reserved = 5

		err := engine.reanchorInline(2, 12)
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("reanchorInline(2, 12) error = %v, want nil", err)
		}
		const want = "\x1b[3;1H\x1b[J\r\n\x1b[1A\r"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
		if engine.reserved != 2 {
			t.Fatalf("reserved = %d, want 2", engine.reserved)
		}
		if engine.blockTop != 2 {
			t.Fatalf("blockTop = %d, want 2", engine.blockTop)
		}
	})

	t.Run("should_anchor_to_the_bottom_and_learn_the_row_when_the_row_is_unknown", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 12)

		err := engine.reanchorInline(3, 12)
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("reanchorInline(3, 12) error = %v, want nil", err)
		}
		const want = "\x1b[J\x1b[12;1H\r\n\r\n\x1b[2A\r"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
		if engine.blockTop != 9 {
			t.Fatalf("blockTop = %d, want 9", engine.blockTop)
		}
	})

	t.Run("should_move_the_block_up_when_it_no_longer_fits", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 12)
		engine.blockTop = 9
		engine.reserved = 2

		err := engine.reanchorInline(4, 12)
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("reanchorInline(4, 12) error = %v, want nil", err)
		}
		if engine.blockTop != 8 {
			t.Fatalf("blockTop = %d, want 8", engine.blockTop)
		}
		if engine.reserved != 4 {
			t.Fatalf("reserved = %d, want 4", engine.reserved)
		}
	})
}

func TestDrawInlineBlock(t *testing.T) {
	t.Run("should_reserve_at_the_learned_row_when_frame_height_grows", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 20, 10)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		single := func(Frame) element.Element {
			return element.Text{Child: "a"}
		}
		pair := func(Frame) element.Element {
			return element.Box{Children: []element.Element{
				element.Text{Child: "a"},
				element.Text{Child: "b"},
			}}
		}

		firstErr := engine.draw(single)
		secondErr := engine.draw(pair)
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		const extension = "\x1b[10;1H\x1b[J\x1b[9;1H\r"
		if !strings.Contains(out.String(), extension) {
			t.Fatalf("output = %q, want the appended row cleared and the cursor returned %q", out.String(), extension)
		}
		if strings.Contains(out.String(), "\x1b[10;1H\x1b[J\r\n") {
			t.Fatalf("output = %q, want no re-anchor erase of the existing block", out.String())
		}
		if engine.reserved != 2 {
			t.Fatalf("reserved = %d, want 2", engine.reserved)
		}
		if engine.blockTop != 8 {
			t.Fatalf("blockTop = %d, want 8", engine.blockTop)
		}
	})

	t.Run("should_reserve_on_the_reported_row_when_the_block_row_is_known", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 20, 10)
		engine.blockTop = 3
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		single := func(Frame) element.Element {
			return element.Text{Child: "a"}
		}

		err := engine.draw(single)
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		const reservation = "\x1b[4;1H\x1b[J\r"
		if !strings.Contains(out.String(), reservation) {
			t.Fatalf("output = %q, want it to contain the reservation %q", out.String(), reservation)
		}
		if engine.blockTop != 3 {
			t.Fatalf("blockTop = %d, want 3", engine.blockTop)
		}
		if strings.Contains(out.String(), "\x1b[10;1H") {
			t.Fatalf("output = %q, want no jump to the last row", out.String())
		}
	})

	t.Run("should_keep_block_when_frame_height_is_unchanged", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 20, 10)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		single := func(Frame) element.Element {
			return element.Text{Child: "a"}
		}

		firstErr := engine.draw(single)
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(single)
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		const reservation = "\x1b[J"
		if strings.Count(out.String(), reservation) != 1 {
			t.Fatalf("output = %q, want exactly one reservation", out.String())
		}
		if out.String() != before {
			t.Fatalf("second frame output = %q, want no repaint", out.String()[len(before):])
		}
	})

	t.Run("should_close_the_open_block_when_the_redraw_follows_a_height_resize", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 20, 10)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		single := func(Frame) element.Element {
			return element.Text{Child: "a"}
		}

		engine.resizeToMode(element.Size{Width: 20, Height: 12})
		err := engine.draw(single)
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		if !strings.HasPrefix(out.String(), "\x1b[?2026h\x1b[2J\x1b[H") {
			t.Fatalf("output = %q, want the clear to open the block", out.String())
		}
		if !strings.HasSuffix(out.String(), "\x1b[?2026l") {
			t.Fatalf("output = %q, want the frame to close the block", out.String())
		}
		if engine.syncing {
			t.Fatalf("syncing = true, want false")
		}
	})

	t.Run("should_print_the_whole_frame_again_when_a_width_resize_precedes_the_redraw", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 20, 10)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		two := func(Frame) element.Element { return column("a", "b") }

		engine.resizeToMode(element.Size{Width: 12, Height: 10})
		err := engine.draw(two)
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		const want = "\x1b[?2026h\x1b[2J\x1b[H\x1b[3Ja\r\nb\x1b[1;1H\x1b[?2026l"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
		if engine.blockTop != 0 {
			t.Fatalf("blockTop = %d, want 0", engine.blockTop)
		}
		if engine.reserved != 2 {
			t.Fatalf("reserved = %d, want 2", engine.reserved)
		}
	})
}

func TestCloseInlineBlock(t *testing.T) {
	t.Run("should_erase_block_when_clear_on_exit_is_set", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 12)
		engine.config.ClearOnExit = true
		engine.reserved = 3

		engine.closeInlineBlock()
		_ = engine.term.Flush()

		const want = "\x1b[J"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_move_below_block_when_clear_on_exit_is_unset", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 12)
		engine.reserved = 3

		engine.closeInlineBlock()
		_ = engine.term.Flush()

		const want = "\x1b[2B\r\n"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_move_below_block_when_block_is_a_single_row", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 12)
		engine.reserved = 1

		engine.closeInlineBlock()
		_ = engine.term.Flush()

		const want = "\r\n"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})
}

func TestStop(t *testing.T) {
	t.Run("should_erase_block_when_clear_on_exit_is_set", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 12)
		engine.config.ClearOnExit = true
		engine.reserved = 3

		engine.stop()
		_ = engine.term.Flush()

		const want = "\x1b[J"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_leave_alternate_screen_alone_when_clear_on_exit_is_set", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{
			term:   renderer.OpenTerminal(nil, &out),
			state:  state.New(screen.Alt, 40, 12),
			front:  renderer.NewBuffer(40, 12),
			back:   renderer.NewBuffer(40, 12),
			config: Config{ClearOnExit: true},
		}
		engine.reserved = 3

		engine.stop()
		_ = engine.term.Flush()

		if out.String() != "" {
			t.Fatalf("output = %q, want no output", out.String())
		}
	})

	t.Run("should_close_the_open_block_when_the_redraw_never_came", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 12)
		engine.syncing = true

		engine.stop()
		_ = engine.term.Flush()

		const want = "\x1b[?2026l"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})
}

func TestResizeTo(t *testing.T) {
	t.Run("should_reflow_the_whole_frame_when_the_height_changes", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 12)
		engine.reserved = 6
		engine.contentHeight = 6
		engine.blockTop = 3

		engine.resizeToMode(element.Size{Width: 40, Height: 20})
		_ = engine.term.Flush()

		if out.String() != "\x1b[?2026h" {
			t.Fatalf("output = %q, want the synchronized block opened until the next frame", out.String())
		}
		if !engine.reflow {
			t.Fatal("reflow = false, want true after a height resize")
		}
		if engine.reserved != 0 {
			t.Fatalf("reserved = %d, want 0", engine.reserved)
		}
		if engine.contentHeight != 6 {
			t.Fatalf("contentHeight = %d, want the previous content height 6", engine.contentHeight)
		}
		if engine.blockTop != 0 {
			t.Fatalf("blockTop = %d, want 0", engine.blockTop)
		}
		if !engine.syncing {
			t.Fatalf("syncing = false, want true")
		}
	})

	t.Run("should_reflow_instead_of_clearing_when_the_width_changes", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 12)

		engine.resizeToMode(element.Size{Width: 30, Height: 12})
		_ = engine.term.Flush()

		if out.String() != "\x1b[?2026h" {
			t.Fatalf("output = %q, want the synchronized block opened until the next frame", out.String())
		}
		if !engine.reflow {
			t.Fatalf("reflow = false, want true")
		}
		if !engine.syncing {
			t.Fatalf("syncing = false, want true")
		}
	})

	t.Run("should_keep_the_open_block_when_a_second_resize_arrives_before_the_redraw", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 12)

		engine.resizeToMode(element.Size{Width: 40, Height: 20})
		engine.resizeToMode(element.Size{Width: 40, Height: 18})
		_ = engine.term.Flush()

		if out.String() != "\x1b[?2026h" {
			t.Fatalf("output = %q, want the synchronized block opened once", out.String())
		}
		if !engine.reflow {
			t.Fatal("reflow = false, want true")
		}
	})

	t.Run("should_reflow_when_terminal_size_is_unchanged", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 12)
		engine.reserved = 6
		engine.blockTop = 3

		engine.resizeToMode(element.Size{Width: 40, Height: 12})
		_ = engine.term.Flush()

		if out.String() != "[?2026h" {
			t.Fatalf("output = %q, want the synchronized block opened until the next frame", out.String())
		}
		if !engine.reflow {
			t.Fatal("reflow = false, want true on an unchanged size")
		}
		if engine.reserved != 0 {
			t.Fatalf("reserved = %d, want 0", engine.reserved)
		}
		if engine.blockTop != 0 {
			t.Fatalf("blockTop = %d, want 0", engine.blockTop)
		}
	})

	t.Run("should_clear_screen_when_alternate_terminal_resizes", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{
			term:   renderer.OpenTerminal(nil, &out),
			state:  state.New(screen.Alt, 40, 12),
			front:  renderer.NewBuffer(40, 12),
			back:   renderer.NewBuffer(40, 12),
			output: true,
		}

		engine.resizeToMode(element.Size{Width: 60, Height: 20})
		_ = engine.term.Flush()

		const want = "\x1b[?2026h\x1b[2J"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})
}
