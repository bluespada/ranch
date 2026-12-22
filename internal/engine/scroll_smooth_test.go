package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestSmoothScroll(t *testing.T) {
	t.Run("should_ease_the_viewport_toward_the_wheel_target", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		engine.smooth = true
		if err := engine.draw(tenRowFrame); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		engine.smoothViewportBy(6, at(0))
		if engine.scrollOffset != 0 {
			t.Fatalf("scrollOffset = %d before a step, want 0", engine.scrollOffset)
		}
		if !engine.smoothScrollActive() {
			t.Fatal("smoothScrollActive() = false, want an active ease")
		}

		previous := engine.scrollOffset
		changes := 0
		for i := 0; i < 400 && engine.smoothScrollActive(); i++ {
			engine.stepSmoothScroll(16 * time.Millisecond)
			if engine.scrollOffset < previous {
				t.Fatalf("scrollOffset went backwards: %d after %d", engine.scrollOffset, previous)
			}
			if engine.scrollOffset > previous {
				changes++
				previous = engine.scrollOffset
			}
		}
		if engine.scrollOffset != 6 {
			t.Fatalf("scrollOffset = %d at the end, want 6", engine.scrollOffset)
		}
		if changes < 2 {
			t.Fatalf("scrollOffset changed in %d steps, want a gradual ease", changes)
		}
		if engine.smoothScrollActive() {
			t.Fatal("smoothScrollActive() = true after the ease finished")
		}
	})

	t.Run("should_keep_a_large_idle_gap_from_finishing_the_ease_in_one_step", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		engine.smooth = true
		if err := engine.draw(tenRowFrame); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		engine.smoothViewportBy(6, at(0))
		engine.stepSmoothScroll(10 * time.Second)

		if engine.scrollOffset >= 6 {
			t.Fatalf("scrollOffset = %d after one long step, want a partial move", engine.scrollOffset)
		}
	})

	t.Run("should_ease_a_scroll_view_offset_to_its_target", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		engine.smooth = true
		store := &scrollStore{}
		root := func(Frame) element.Element {
			return element.ScrollView{
				Style: element.ScrollStyle{Width: 10, Height: 3},
				Child: column("a", "b", "c", "d", "e"),
				Store: store,
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		path, ok := engine.root.ScrollAt(element.Point{X: 1, Y: 1})
		if !ok {
			t.Fatal("ScrollAt() = false, want the scroll view")
		}
		path = engine.scrollPath(path)

		engine.smoothPathBy(path, 2, at(0))
		if store.offset != 0 {
			t.Fatalf("offset = %d before a step, want 0", store.offset)
		}

		previous := store.offset
		changes := 0
		for i := 0; i < 400 && engine.smoothScrollActive(); i++ {
			engine.stepSmoothScroll(16 * time.Millisecond)
			if store.offset < previous {
				t.Fatalf("offset went backwards: %d after %d", store.offset, previous)
			}
			if store.offset > previous {
				changes++
				previous = store.offset
			}
		}
		if store.offset != 2 {
			t.Fatalf("offset = %d at the end, want 2", store.offset)
		}
		if changes < 2 {
			t.Fatalf("offset changed in %d steps, want a gradual ease", changes)
		}
	})

	t.Run("should_clamp_the_wheel_target_to_the_content_edge", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		engine.smooth = true
		store := &scrollStore{}
		root := func(Frame) element.Element {
			return element.ScrollView{
				Style: element.ScrollStyle{Width: 10, Height: 3},
				Child: column("a", "b", "c", "d", "e"),
				Store: store,
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		path, _ := engine.root.ScrollAt(element.Point{X: 1, Y: 1})
		path = engine.scrollPath(path)

		engine.smoothPathBy(path, -4, at(0))
		if engine.smoothScrollActive() {
			t.Fatal("smoothScrollActive() = true for a target clamped to the current offset")
		}

		engine.smoothPathBy(path, 20, at(0))
		for i := 0; i < 400 && engine.smoothScrollActive(); i++ {
			engine.stepSmoothScroll(16 * time.Millisecond)
		}
		if store.offset != 2 {
			t.Fatalf("offset = %d at the bottom, want 2", store.offset)
		}
	})

	t.Run("should_ease_a_wheel_event_after_the_loop_enables_smoothing", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		engine.smooth = true
		engine.now = func() time.Time { return at(0) }
		if err := engine.draw(tenRowFrame); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		engine.dispatch(wheelUp(), Hooks{})

		if engine.scrollOffset != 0 {
			t.Fatalf("scrollOffset = %d right after the wheel, want 0 before easing", engine.scrollOffset)
		}
		if !engine.smoothScrollActive() {
			t.Fatal("smoothScrollActive() = false, want the wheel to start an ease")
		}
	})

	t.Run("should_cancel_an_ease_when_a_direct_scroll_starts", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		engine.smooth = true
		if err := engine.draw(tenRowFrame); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		engine.smoothViewportBy(4, at(0))
		engine.scrollOnLoop(1)

		if engine.smoothScrollActive() {
			t.Fatal("smoothScrollActive() = true after a direct scroll, want the ease cancelled")
		}
		if engine.scrollOffset != 1 {
			t.Fatalf("scrollOffset = %d, want the direct 1", engine.scrollOffset)
		}
	})
}
