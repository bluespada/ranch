package state_test

import (
	"testing"

	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestRuntimeViewport(t *testing.T) {
	t.Run("should_report_size_when_runtime_is_created", func(t *testing.T) {
		runtime := state.New(screen.Inline, 80, 24)

		got := runtime.Size()

		want := element.Size{Width: 80, Height: 24}
		if got != want {
			t.Fatalf("Size() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_change_when_viewport_size_changes", func(t *testing.T) {
		runtime := state.New(screen.Inline, 80, 24)

		changed := runtime.Resize(80, 25)
		again := runtime.Resize(80, 25)

		if !changed {
			t.Fatalf("Resize(80,25) = false, want true")
		}
		if again {
			t.Fatalf("second Resize(80,25) = true, want false")
		}
		if got := runtime.Size(); got != (element.Size{Width: 80, Height: 25}) {
			t.Fatalf("Size() = %v, want %v", got, element.Size{Width: 80, Height: 25})
		}
	})
}

func TestRuntimeFrames(t *testing.T) {
	t.Run("should_count_frames_from_one", func(t *testing.T) {
		runtime := state.New(screen.Inline, 80, 24)

		first := runtime.NextFrame()
		second := runtime.NextFrame()

		if first != 1 {
			t.Fatalf("first NextFrame() = %d, want 1", first)
		}
		if second != 2 {
			t.Fatalf("second NextFrame() = %d, want 2", second)
		}
		if got := runtime.Frames(); got != 2 {
			t.Fatalf("Frames() = %d, want 2", got)
		}
	})
}

func TestRuntimeQuit(t *testing.T) {
	t.Run("should_report_quit_only_after_request", func(t *testing.T) {
		runtime := state.New(screen.Alt, 80, 24)

		before := runtime.Quitting()
		runtime.RequestQuit()
		after := runtime.Quitting()

		if before {
			t.Fatalf("Quitting() before request = true, want false")
		}
		if !after {
			t.Fatalf("Quitting() after request = false, want true")
		}
	})
}
