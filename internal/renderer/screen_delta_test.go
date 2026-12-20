package renderer_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/style"
)

func TestWriterWriteDeltaFull(t *testing.T) {
	t.Run("should_paint_every_row_and_return_the_cursor_when_inline", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, true)
		previous := renderer.NewBuffer(3, 2)
		next := renderer.NewBuffer(3, 2)
		next.Set(0, 0, 'a', style.Style{})
		next.Set(0, 1, 'b', style.Style{})

		err := writer.WriteDelta(previous, next, renderer.FrameDelta{Full: true})

		if err != nil {
			t.Fatalf("WriteDelta() error = %v, want nil", err)
		}
		const want = "\ra\x1b[1B\rb\x1b[1A\r"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_paint_a_full_delta_even_when_previous_is_nil", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		next := renderer.NewBuffer(2, 1)
		next.Set(0, 0, 'a', style.Style{})

		err := writer.WriteDelta(nil, next, renderer.FrameDelta{})

		if err != nil {
			t.Fatalf("WriteDelta() error = %v, want nil", err)
		}
		const want = "\x1b[1;1Ha"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_write_nothing_for_an_empty_delta", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(3, 1)
		next := renderer.NewBuffer(3, 1)

		err := writer.WriteDelta(previous, next, renderer.FrameDelta{})

		if err != nil {
			t.Fatalf("WriteDelta() error = %v, want nil", err)
		}
		if out.String() != "" {
			t.Fatalf("output = %q, want nothing", out.String())
		}
	})

	t.Run("should_treat_a_full_region_as_full_frame_damage", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(2, 1)
		next := renderer.NewBuffer(2, 1)
		next.Set(1, 0, 'x', style.Style{})
		delta := renderer.FrameDelta{Region: renderer.FullRegion(2, 1)}

		err := writer.WriteDelta(previous, next, delta)

		if err != nil {
			t.Fatalf("WriteDelta() error = %v, want nil", err)
		}
		const want = "\x1b[1;1H x"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_erase_a_shorter_row_in_a_delta_span", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(5, 1)
		previous.Prepare(nil, 5, 1)
		for i, r := range "hello" {
			previous.Set(i, 0, r, style.Style{})
		}
		previous.FinishFrame(nil)
		next := renderer.NewBuffer(5, 1)
		next.Prepare(previous, 5, 1)
		next.Set(0, 0, 'h', style.Style{})
		next.FinishFrame(previous)
		delta, ok := next.FrameDelta(previous)
		if !ok {
			t.Fatalf("FrameDelta() = false, want a delta")
		}

		err := writer.WriteDelta(previous, next, delta)

		if err != nil {
			t.Fatalf("WriteDelta() error = %v, want nil", err)
		}
		const want = "\x1b[1;2H\x1b[K"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_include_wide_neighbours_in_a_delta_span", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(4, 1)
		next := renderer.NewBuffer(4, 1)
		next.Prepare(previous, 4, 1)
		next.Set(0, 0, '界', style.Style{})
		next.FinishFrame(previous)
		delta, ok := next.FrameDelta(previous)
		if !ok {
			t.Fatalf("FrameDelta() = false, want a delta")
		}

		err := writer.WriteDelta(previous, next, delta)

		if err != nil {
			t.Fatalf("WriteDelta() error = %v, want nil", err)
		}
		const want = "\x1b[1;1H界"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_return_the_stream_error_from_a_delta_span", func(t *testing.T) {
		writer := renderer.NewWriter(refuseWriter{}, false)
		previous := renderer.NewBuffer(2, 1)
		next := renderer.NewBuffer(2, 1)
		next.Set(0, 0, 'a', style.Style{})

		err := writer.WriteDelta(previous, next, renderer.FrameDelta{Full: true})

		if !errors.Is(err, errRefused) {
			t.Fatalf("WriteDelta() error = %v, want %v", err, errRefused)
		}
	})
}

func TestWriterDeltaWidthZero(t *testing.T) {
	t.Run("should_reset_the_cursor_after_a_span_on_a_zero_width_frame", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		next := renderer.NewBuffer(0, 1)

		err := writer.WriteDelta(nil, next, renderer.FrameDelta{})

		if err != nil {
			t.Fatalf("WriteDelta() error = %v, want nil", err)
		}
		if out.String() != "" {
			t.Fatalf("output = %q, want nothing for a zero-width frame", out.String())
		}
	})
}

func TestWriterWriteWindowOtherPaths(t *testing.T) {
	t.Run("should_paint_a_row_when_the_buffer_sizes_differ", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(2, 1)
		next := renderer.NewBuffer(3, 2)
		next.Set(0, 1, 'b', style.Style{})

		err := writer.WriteWindow(previous, next, 0)

		if err != nil {
			t.Fatalf("WriteWindow() error = %v, want nil", err)
		}
		const want = "\x1b[1;1H\x1b[1Bb"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_paint_only_dirty_rows_of_a_tracked_buffer", func(t *testing.T) {
		var out strings.Builder
		writer := renderer.NewWriter(&out, false)
		previous := renderer.NewBuffer(4, 2)
		next := renderer.NewBuffer(4, 2)
		next.Prepare(previous, 4, 2)
		next.Set(1, 1, 'x', style.Style{})
		next.FinishFrame(previous)

		err := writer.WriteWindow(previous, next, 0)

		if err != nil {
			t.Fatalf("WriteWindow() error = %v, want nil", err)
		}
		const want = "\x1b[2;2Hx"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_return_the_stream_error_when_a_tracked_span_fails", func(t *testing.T) {
		writer := renderer.NewWriter(refuseWriter{}, false)
		previous := renderer.NewBuffer(4, 1)
		next := renderer.NewBuffer(4, 1)
		next.Prepare(previous, 4, 1)
		next.Set(0, 0, 'a', style.Style{})
		next.FinishFrame(previous)

		err := writer.WriteWindow(previous, next, 0)

		if !errors.Is(err, errRefused) {
			t.Fatalf("WriteWindow() error = %v, want %v", err, errRefused)
		}
	})

	t.Run("should_return_the_stream_error_when_an_untracked_span_fails", func(t *testing.T) {
		writer := renderer.NewWriter(refuseWriter{}, false)
		previous := renderer.NewBuffer(4, 1)
		next := renderer.NewBuffer(4, 1)
		next.Set(0, 0, 'a', style.Style{})

		err := writer.WriteWindow(previous, next, 0)

		if !errors.Is(err, errRefused) {
			t.Fatalf("WriteWindow() error = %v, want %v", err, errRefused)
		}
	})
}
