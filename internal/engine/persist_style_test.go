package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
	"github.com/bluespada/ranch/pkg/style"
)

// styledColumn is a column of text on a colored background, so a frame ends
// with a non-default SGR background still active.
func styledColumn(rows ...string) func(Frame) element.Element {
	return func(Frame) element.Element {
		children := make([]element.Element, len(rows))
		for i, row := range rows {
			children[i] = element.Text{Child: row, Style: element.TextStyle{Background: style.Red}}
		}
		return element.Box{Children: children}
	}
}

func TestEraseResetsPersistentStyle(t *testing.T) {
	// Terminals fill cells erased with ED/EL using the active background, so a
	// persistent SGR left by the last frame would paint the cleared region.
	assertResetBeforeErase := func(t *testing.T, output string) {
		t.Helper()
		erase := strings.Index(output, "\x1b[J")
		if erase < 0 {
			t.Fatalf("output = %q, want an erase below sequence", output)
		}
		reset := strings.Index(output, "\x1b[0m")
		if reset < 0 || reset > erase {
			t.Fatalf("output = %q, want a style reset before the erase at %d", output, erase)
		}
	}

	t.Run("should_reset_the_style_before_erasing_stale_rows_in_alt_mode", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 5)
		engine.writer.SetPersistStyle(true)
		engine.writer.SetPersistCursor(true)

		if err := engine.draw(styledColumn("a", "b", "c", "d")); err != nil {
			t.Fatalf("draw(tall) error = %v, want nil", err)
		}
		_ = engine.term.Flush()
		before := out.String()
		if err := engine.draw(styledColumn("a", "b")); err != nil {
			t.Fatalf("draw(short) error = %v, want nil", err)
		}
		_ = engine.term.Flush()

		assertResetBeforeErase(t, out.String()[len(before):])
	})

	t.Run("should_reset_the_style_before_erasing_released_inline_rows", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 5)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		engine.writer.SetPersistStyle(true)
		engine.blockTop = 0
		engine.reserved = 2

		previous := renderer.NewBuffer(10, 2)
		frame := renderer.NewBuffer(10, 2)
		frame.Set(0, 0, 'a', style.Style{Bg: style.Red})
		if err := engine.writer.WriteWindow(previous, frame, 0); err != nil {
			t.Fatalf("WriteWindow() error = %v, want nil", err)
		}
		_ = engine.term.Flush()
		before := out.String()
		if err := engine.shrinkInline(1, 5); err != nil {
			t.Fatalf("shrinkInline() error = %v, want nil", err)
		}
		_ = engine.term.Flush()

		assertResetBeforeErase(t, out.String()[len(before):])
	})
}
