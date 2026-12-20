package renderer_test

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestRegion(t *testing.T) {
	t.Run("should_clip_rects_to_the_frame_and_report_them_merged", func(t *testing.T) {
		region := renderer.NewRegion(10, 10)

		region.Add(element.Rect{X: 1, Y: 2, Width: 3, Height: 1})
		region.Add(element.Rect{X: 4, Y: 2, Width: 3, Height: 1})

		got := region.Rects()
		want := []element.Rect{{X: 1, Y: 2, Width: 6, Height: 1}}
		if len(got) != 1 || got[0] != want[0] {
			t.Fatalf("Rects() = %v, want %v", got, want)
		}
	})

	t.Run("should_drop_a_rect_that_never_overlaps_the_frame", func(t *testing.T) {
		region := renderer.NewRegion(10, 10)

		region.Add(element.Rect{X: 20, Y: 20, Width: 2, Height: 2})

		if !region.Empty() {
			t.Fatalf("Empty() = false, want a clipped-out rect to leave the region empty, got %v", region.Rects())
		}
	})

	t.Run("should_keep_rects_unchanged_when_the_size_is_unbounded", func(t *testing.T) {
		region := renderer.NewRegion(0, 0)
		rect := element.Rect{X: 50, Y: 60, Width: 2, Height: 2}

		region.Add(rect)

		got := region.Rects()
		if len(got) != 1 || got[0] != rect {
			t.Fatalf("Rects() = %v, want %v", got, rect)
		}
	})

	t.Run("should_report_full_after_mark_full_and_drop_rects", func(t *testing.T) {
		region := renderer.NewRegion(10, 10)
		region.Add(element.Rect{X: 0, Y: 0, Width: 2, Height: 2})

		region.Full()

		if !region.IsFull() {
			t.Fatalf("IsFull() = false, want true")
		}
		if region.Rects() != nil {
			t.Fatalf("Rects() = %v, want nil for a full region", region.Rects())
		}
	})

	t.Run("should_ignore_add_after_mark_full", func(t *testing.T) {
		region := renderer.NewRegion(10, 10)
		region.Full()

		region.Add(element.Rect{X: 0, Y: 0, Width: 2, Height: 2})
		region.Clear()

		if !region.Empty() || region.IsFull() {
			t.Fatalf("after Clear: Empty() = %v IsFull() = %v, want empty and not full, rects %v", region.Empty(), region.IsFull(), region.Rects())
		}
	})

	t.Run("should_cover_the_frame_when_created_full", func(t *testing.T) {
		region := renderer.FullRegion(4, 3)

		if !region.IsFull() || region.Empty() {
			t.Fatalf("IsFull() = %v Empty() = %v, want full and not empty", region.IsFull(), region.Empty())
		}
	})
}

func TestBufferDamageHintAndFrameDelta(t *testing.T) {
	t.Run("should_report_the_lowest_dirty_row_for_the_hint", func(t *testing.T) {
		previous := renderer.NewBuffer(8, 4)
		previous.Prepare(nil, 8, 4)
		previous.Set(1, 1, 'x', style.Style{})
		previous.FinishFrame(nil)
		buffer := renderer.NewBuffer(8, 4)
		buffer.Prepare(previous, 8, 4)
		buffer.Set(1, 1, 'y', style.Style{})
		buffer.FinishFrame(previous)

		got := buffer.DamageHint()

		want := element.Rect{X: 1, Y: 1, Width: 7, Height: 3}
		if got != want {
			t.Fatalf("DamageHint() = %v, want %v", got, want)
		}
	})

	t.Run("should_hint_the_last_cell_when_nothing_is_dirty", func(t *testing.T) {
		previous := renderer.NewBuffer(8, 4)
		buffer := renderer.NewBuffer(8, 4)
		buffer.Prepare(previous, 8, 4)
		buffer.FinishFrame(previous)

		got := buffer.DamageHint()

		want := element.Rect{X: 7, Y: 3, Width: 1, Height: 1}
		if got != want {
			t.Fatalf("DamageHint() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_full_delta_when_the_size_changed", func(t *testing.T) {
		buffer := renderer.NewBuffer(4, 2)
		previous := renderer.NewBuffer(4, 3)

		delta, ok := buffer.FrameDelta(previous)

		if !ok || !delta.Full {
			t.Fatalf("FrameDelta() = %+v, %v, want a full delta", delta, ok)
		}
	})

	t.Run("should_report_no_damage_when_nothing_changed", func(t *testing.T) {
		previous := renderer.NewBuffer(6, 2)
		previous.Prepare(nil, 6, 2)
		previous.FinishFrame(nil)
		buffer := renderer.NewBuffer(6, 2)
		buffer.Prepare(previous, 6, 2)
		buffer.FinishFrame(previous)

		delta, ok := buffer.FrameDelta(previous)

		if !ok || delta.Full || delta.Region.IsFull() || len(delta.Region.Rects()) != 0 {
			t.Fatalf("FrameDelta() = %+v, %v, want no damage", delta, ok)
		}
	})

	t.Run("should_report_a_partial_region_for_a_small_change", func(t *testing.T) {
		previous := renderer.NewBuffer(10, 10)
		previous.Prepare(nil, 10, 10)
		previous.FinishFrame(nil)
		buffer := renderer.NewBuffer(10, 10)
		buffer.Prepare(previous, 10, 10)
		buffer.Set(2, 3, 'z', style.Style{})
		buffer.FinishFrame(previous)

		delta, ok := buffer.FrameDelta(previous)

		if !ok || delta.Full {
			t.Fatalf("FrameDelta() = %+v, %v, want a partial delta", delta, ok)
		}
		got := delta.Region.Rects()
		want := element.Rect{X: 2, Y: 3, Width: 1, Height: 1}
		if len(got) != 1 || got[0] != want {
			t.Fatalf("delta rects = %v, want [%v]", got, want)
		}
	})
}

func TestWriterWriteRows(t *testing.T) {
	t.Run("should_paint_full_rows_and_leave_the_cursor_on_the_first_row_when_inline", func(t *testing.T) {
		frame := renderer.NewBuffer(4, 3)
		frame.Set(0, 1, 'b', style.Style{})
		frame.Set(0, 2, 'c', style.Style{})
		var out strings.Builder
		writer := renderer.NewWriter(&out, true)

		err := writer.WriteRows(frame, 1, 2)

		if err != nil {
			t.Fatalf("WriteRows() error = %v, want nil", err)
		}
		const want = "\x1b[1;1Hb\x1b[K\x1b[2;1Hc\x1b[K\x1b[1A\r"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_fail_when_the_stream_refuses_the_write", func(t *testing.T) {
		frame := renderer.NewBuffer(2, 1)
		frame.Set(0, 0, 'a', style.Style{})
		writer := renderer.NewWriter(refuseWriter{}, false)

		err := writer.WriteRows(frame, 0, 1)

		if err == nil {
			t.Fatalf("WriteRows() error = nil, want the stream error")
		}
	})
}

func TestWriterIsInline(t *testing.T) {
	if !renderer.NewWriter(&strings.Builder{}, true).IsInline() {
		t.Fatalf("IsInline() = false, want true for an inline writer")
	}
	if renderer.NewWriter(&strings.Builder{}, false).IsInline() {
		t.Fatalf("IsInline() = true, want false for an absolute writer")
	}
}

type refuseWriter struct{}

func (refuseWriter) Write([]byte) (int, error) { return 0, errRefused }

var errRefused = errorString("stream refused")

type errorString string

func (e errorString) Error() string { return string(e) }
