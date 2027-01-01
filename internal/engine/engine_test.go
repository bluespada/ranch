package engine

import (
	"errors"
	"testing"
	"time"

	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestFrameRect(t *testing.T) {
	t.Run("should_use_content_height_when_drawing_inline", func(t *testing.T) {
		measured := element.Size{Width: 20, Height: 2}

		got := frameRect(measured, element.Size{Width: 20, Height: 10}, screen.Inline)

		want := element.Rect{X: 0, Y: 0, Width: 20, Height: 2}
		if got != want {
			t.Fatalf("frameRect() = %v, want %v", got, want)
		}
	})

	t.Run("should_use_full_viewport_when_drawing_on_alternate_screen", func(t *testing.T) {
		measured := element.Size{Width: 20, Height: 2}

		got := frameRect(measured, element.Size{Width: 20, Height: 10}, screen.Alt)

		want := element.Rect{X: 0, Y: 0, Width: 20, Height: 10}
		if got != want {
			t.Fatalf("frameRect() = %v, want %v", got, want)
		}
	})

	t.Run("should_clamp_height_when_content_is_taller_than_viewport", func(t *testing.T) {
		measured := element.Size{Width: 20, Height: 3}

		got := frameRect(measured, element.Size{Width: 20, Height: 2}, screen.Inline)

		want := element.Rect{X: 0, Y: 0, Width: 20, Height: 2}
		if got != want {
			t.Fatalf("frameRect() = %v, want %v", got, want)
		}
	})
}

func TestFrameInterval(t *testing.T) {
	t.Run("should_use_default_rate_when_fps_is_not_positive", func(t *testing.T) {
		got := frameInterval(0)

		want := 16666666 * time.Nanosecond
		if got != want {
			t.Fatalf("frameInterval(0) = %v, want %v", got, want)
		}
	})

	t.Run("should_draw_at_requested_rate_when_fps_is_valid", func(t *testing.T) {
		got := frameInterval(60)

		want := 16666666 * time.Nanosecond
		if got != want {
			t.Fatalf("frameInterval(60) = %v, want %v", got, want)
		}
	})

	t.Run("should_clamp_when_fps_exceeds_upper_bound", func(t *testing.T) {
		got := frameInterval(1000)

		want := 4166666 * time.Nanosecond
		if got != want {
			t.Fatalf("frameInterval(1000) = %v, want %v", got, want)
		}
	})
}

func TestFrameContext(t *testing.T) {
	t.Run("should_report_viewport_and_first_frame_when_drawing_inline", func(t *testing.T) {
		engine := &Engine{state: state.New(screen.Inline, 40, 12)}

		got := engine.frameContext()

		want := Frame{
			Viewport: element.Size{Width: 40, Height: 12},
			Rect:     element.Rect{X: 0, Y: 0, Width: 40, Height: 1},
			Number:   1,
			Drag:     got.Drag,
			Keys:     got.Keys,
			Mode:     screen.Inline,
		}
		if got != want {
			t.Fatalf("frameContext() = %+v, want %+v", got, want)
		}
	})

	t.Run("should_fill_viewport_when_drawing_on_alternate_screen", func(t *testing.T) {
		engine := &Engine{state: state.New(screen.Alt, 40, 12)}

		got := engine.frameContext()

		want := Frame{
			Viewport: element.Size{Width: 40, Height: 12},
			Rect:     element.Rect{X: 0, Y: 0, Width: 40, Height: 12},
			Number:   1,
			Drag:     got.Drag,
			Keys:     got.Keys,
			Mode:     screen.Alt,
		}
		if got != want {
			t.Fatalf("frameContext() = %+v, want %+v", got, want)
		}
	})

	t.Run("should_reuse_content_height_when_drawing_inline_after_a_frame", func(t *testing.T) {
		engine := &Engine{state: state.New(screen.Inline, 40, 12), contentHeight: 5}

		got := engine.frameContext()

		want := element.Rect{X: 0, Y: 0, Width: 40, Height: 5}
		if got.Rect != want {
			t.Fatalf("frameContext().Rect = %v, want %v", got.Rect, want)
		}
	})

	t.Run("should_count_frames_when_drawn_twice", func(t *testing.T) {
		engine := &Engine{state: state.New(screen.Alt, 40, 12)}
		engine.frameContext()

		got := engine.frameContext().Number

		if got != 2 {
			t.Fatalf("second frame number = %d, want 2", got)
		}
	})
}

func TestNew(t *testing.T) {
	t.Run("should_reject_mode_when_it_carries_unknown_bits", func(t *testing.T) {
		_, err := New(Config{Mode: screen.Inline | 4})

		if !errors.Is(err, screen.ErrUnknownMode) {
			t.Fatalf("New() error = %v, want ErrUnknownMode", err)
		}
	})

	t.Run("should_default_frame_rate_when_config_leaves_it_zero", func(t *testing.T) {
		engine, err := New(Config{})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}

		got := engine.config.MaxFPS

		if got != DefaultMaxFPS {
			t.Fatalf("MaxFPS = %d, want %d", got, DefaultMaxFPS)
		}
	})
}
