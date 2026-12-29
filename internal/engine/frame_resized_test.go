package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestFrameResized(t *testing.T) {
	t.Run("should_report_resized_after_a_size_change", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)

		engine.resizeToMode(element.Size{Width: 7, Height: 2})
		got := engine.pendingFrame(0).Resized

		if !got {
			t.Fatal("pendingFrame().Resized = false, want true after resizeTo")
		}
	})

	t.Run("should_report_resized_when_the_size_is_unchanged", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)

		engine.resizeToMode(element.Size{Width: 10, Height: 3})
		got := engine.pendingFrame(0).Resized

		if !got {
			t.Fatal("pendingFrame().Resized = false, want true for an unchanged size")
		}
	})

	t.Run("should_report_resized_from_frame_context", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)

		engine.resizeToMode(element.Size{Width: 7, Height: 2})
		got := engine.frameContext().Resized

		if !got {
			t.Fatal("frameContext().Resized = false, want true after resizeTo")
		}
	})

	t.Run("should_report_not_resized_before_any_resize", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)

		got := engine.frameContext().Resized

		if got {
			t.Fatal("frameContext().Resized = true, want false before any resize")
		}
	})

	t.Run("should_report_not_resized_on_the_frame_after_a_resize_frame", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 20, 10)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		tree := func(Frame) element.Element { return column("a") }

		_ = engine.draw(tree)
		engine.resizeToMode(element.Size{Width: 16, Height: 10})
		_ = engine.draw(tree)
		got := engine.pendingFrame(0).Resized

		if got {
			t.Fatal("pendingFrame().Resized = true, want the resize consumed by the frame")
		}
	})
}
