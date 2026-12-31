package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
)

func TestBracketedPasteProtocol(t *testing.T) {
	t.Run("should_enable_bracketed_paste_once_when_asked", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{term: renderer.OpenTerminal(nil, &out)}

		first := engine.enableBracketedPaste()
		second := engine.enableBracketedPaste()
		_ = engine.term.Flush()

		if first != nil || second != nil {
			t.Fatalf("enableBracketedPaste errors = %v, %v, want nil", first, second)
		}
		if out.String() != "\x1b[?2004h" {
			t.Fatalf("output = %q, want %q", out.String(), "\x1b[?2004h")
		}
		if !engine.bracketedPaste {
			t.Fatal("bracketedPaste = false, want true")
		}
	})

	t.Run("should_skip_disabling_bracketed_paste_when_never_enabled", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{term: renderer.OpenTerminal(nil, &out)}

		err := engine.disableBracketedPaste()
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("disableBracketedPaste() error = %v, want nil", err)
		}
		if out.String() != "" {
			t.Fatalf("output = %q, want no output", out.String())
		}
	})

	t.Run("should_send_disable_sequence_when_bracketed_paste_was_enabled", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{term: renderer.OpenTerminal(nil, &out), bracketedPaste: true}

		err := engine.disableBracketedPaste()
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("disableBracketedPaste() error = %v, want nil", err)
		}
		if out.String() != "\x1b[?2004l" {
			t.Fatalf("output = %q, want %q", out.String(), "\x1b[?2004l")
		}
	})
}
