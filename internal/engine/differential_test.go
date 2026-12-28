package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

// TestCellDifferential pins what a frame costs: only the cells whose content changed
// are written, with one cursor move to the first of them. The cells of a word that
// stayed the same are never emitted again, which is what keeps a terminal selection
// over untouched text alive in inline mode.
func TestCellDifferential(t *testing.T) {
	t.Run("should_write_only_the_changed_word_when_a_word_changes_inline", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		first := func(Frame) element.Element { return element.Text{Child: "I love Indonesia"} }
		second := func(Frame) element.Element { return element.Text{Child: "I love Singapore"} }

		firstErr := engine.draw(first)
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(second)
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		delta := out.String()[len(before):]
		const want = "\r\x1b[7CSingapore\r"
		if delta != want {
			t.Fatalf("frame delta = %q, want %q", delta, want)
		}
		if strings.Contains(delta, "I love") {
			t.Fatalf("frame delta = %q, want the unchanged word untouched", delta)
		}
	})

	t.Run("should_write_only_the_changed_cell_when_one_character_changes", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		first := func(Frame) element.Element { return element.Text{Child: "abXcd"} }
		second := func(Frame) element.Element { return element.Text{Child: "abYcd"} }

		firstErr := engine.draw(first)
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(second)
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		delta := out.String()[len(before):]
		const want = "\r\x1b[2CY\r"
		if delta != want {
			t.Fatalf("frame delta = %q, want %q", delta, want)
		}
	})

	t.Run("should_erase_the_tail_when_the_text_shrinks", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		first := func(Frame) element.Element { return element.Text{Child: "I love Indonesia"} }
		second := func(Frame) element.Element { return element.Text{Child: "I love"} }

		firstErr := engine.draw(first)
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(second)
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		delta := out.String()[len(before):]
		const want = "\r\x1b[7C\x1b[K\r"
		if delta != want {
			t.Fatalf("frame delta = %q, want %q", delta, want)
		}
	})

	t.Run("should_write_nothing_when_the_frame_does_not_change", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 40, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		build := func(Frame) element.Element {
			return element.Box{Children: []element.Element{
				element.Text{Child: "first row stays"},
				element.Text{Child: "second row stays"},
			}}
		}

		if err := engine.draw(build); err != nil {
			t.Fatal(err)
		}
		_ = engine.term.Flush()
		before := out.String()
		if err := engine.draw(build); err != nil {
			t.Fatal(err)
		}
		_ = engine.term.Flush()

		if delta := out.String()[len(before):]; delta != "" {
			t.Fatalf("frame delta = %q, want no output", delta)
		}
	})

	t.Run("should_keep_the_next_row_aligned_after_a_span_reaches_the_last_column", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 6, 2)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		first := func(Frame) element.Element { return column("aaaaaa", "bbbbbb") }
		second := func(Frame) element.Element { return column("aaaaa!", "bXbbbb") }

		firstErr := engine.draw(first)
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(second)
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		delta := out.String()[len(before):]
		const want = "\r\x1b[5C!\r\x1b[1B\x1b[1CX\x1b[1A\r"
		if delta != want {
			t.Fatalf("frame delta = %q, want %q", delta, want)
		}
	})

	t.Run("should_write_only_the_changed_cells_when_drawing_on_the_alternate_screen", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{
			term:   renderer.OpenTerminal(nil, &out),
			state:  state.New(screen.Alt, 40, 3),
			front:  renderer.NewBuffer(40, 3),
			back:   renderer.NewBuffer(40, 3),
			output: true,
		}
		engine.writer = renderer.NewWriter(engine.term.Writer(), false)
		first := func(Frame) element.Element {
			return element.Box{Children: []element.Element{
				element.Text{Child: "I love Indonesia"},
				element.Text{Child: "second row stays"},
			}}
		}
		second := func(Frame) element.Element {
			return element.Box{Children: []element.Element{
				element.Text{Child: "I love Singapore"},
				element.Text{Child: "second row stays"},
			}}
		}

		firstErr := engine.draw(first)
		_ = engine.term.Flush()
		before := out.String()
		secondErr := engine.draw(second)
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		delta := out.String()[len(before):]
		const want = "\x1b[1;8HSingapore"
		if delta != want {
			t.Fatalf("frame delta = %q, want %q", delta, want)
		}
		if strings.Contains(delta, "second row stays") {
			t.Fatalf("frame delta = %q, want the unchanged row untouched", delta)
		}
	})
}
