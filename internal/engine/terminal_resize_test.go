package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

// sizedBuffer is a virtual terminal of a fixed size that records the bytes
// written to it, so a test can drive the OS resize path at a known size.
type sizedBuffer struct {
	strings.Builder
	width, height int
}

func (b *sizedBuffer) TerminalSize() (int, int) { return b.width, b.height }

func TestTerminalResizeMatchesRevalidate(t *testing.T) {
	t.Run("should_run_the_resize_lifecycle_when_the_reported_size_is_unchanged", func(t *testing.T) {
		out := &sizedBuffer{width: 10, height: 3}
		engine := sizeEngine(&strings.Builder{}, screen.Alt, 10, 3)
		engine.term = renderer.OpenTerminal(nil, out)

		engine.handleResize()

		if !engine.resized {
			t.Fatal("resized = false, want true after a terminal resize with the same size")
		}
	})

	t.Run("should_report_resized_after_a_terminal_resize", func(t *testing.T) {
		out := &sizedBuffer{width: 10, height: 3}
		engine := sizeEngine(&strings.Builder{}, screen.Alt, 10, 3)
		engine.term = renderer.OpenTerminal(nil, out)

		engine.handleResize()
		got := engine.pendingFrame(0).Resized

		if !got {
			t.Fatal("pendingFrame().Resized = false, want true after a terminal resize")
		}
	})

	t.Run("should_resize_the_buffers_to_the_reported_terminal_size", func(t *testing.T) {
		out := &sizedBuffer{width: 7, height: 2}
		engine := sizeEngine(&strings.Builder{}, screen.Alt, 10, 3)
		engine.term = renderer.OpenTerminal(nil, out)

		engine.handleResize()

		if got := engine.back.Size(); got != (element.Size{Width: 7, Height: 2}) {
			t.Fatalf("back size = %v, want the terminal geometry {7 2}", got)
		}
	})
}
