package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

// inlineColumn returns a column of one-line rows, the shape a transcript or
// editor pane paints inline. It is used to drive an inline frame through a
// shrink: the window buffer drops rows through Buffer.Truncate, and the cells
// the shorter frame no longer paints must go blank instead of keeping the
// taller frame's text.
func inlineColumn(rows ...string) func(Frame) element.Element {
	return func(Frame) element.Element { return column(rows...) }
}

func TestInlineShrinkClearsLeftoverText(t *testing.T) {
	t.Run("should_clear_the_old_taller_text_when_the_frame_shrinks", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 12, 20)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		tall := []string{"hello world", "hello world", "hello world", "hello world", "hello world", "hello world", "hello world", "hello world", "hello world", "hello world", "hello world", "hello world"}

		engine.draw(inlineColumn(tall...))
		engine.draw(inlineColumn("hi", "hi", "hi", "hi"))

		want := []string{"hi", "hi", "hi", "hi"}
		got := trimmedLines(engine.front)
		if len(got) != len(want) {
			t.Fatalf("rows = %q, want %q", got, want)
		}
		if got[0] != want[0] {
			t.Fatalf("row 0 = %q, want %q (leftover from the taller frame)", got[0], want[0])
		}
		if got[1] != want[1] {
			t.Fatalf("row 1 = %q, want %q", got[1], want[1])
		}
		if got[2] != want[2] {
			t.Fatalf("row 2 = %q, want %q", got[2], want[2])
		}
		if got[3] != want[3] {
			t.Fatalf("row 3 = %q, want %q", got[3], want[3])
		}
	})
}
