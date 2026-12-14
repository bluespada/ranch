package engine

import (
	"testing"
	"time"
)

// at reports a time ms milliseconds after the epoch, so a test can drive the accelerator
// without a clock.
func at(ms int) time.Time {
	return time.Unix(0, 0).Add(time.Duration(ms) * time.Millisecond)
}

func TestWheelScroll(t *testing.T) {
	t.Run("should_move_one_row_when_the_event_is_the_first_of_a_gesture", func(t *testing.T) {
		wheel := wheelScroll{accelerate: true}

		if got := wheel.next(1, at(0)); got != 1 {
			t.Fatalf("next() = %d, want 1", got)
		}
	})

	t.Run("should_move_one_row_when_the_notches_are_a_reference_gap_apart", func(t *testing.T) {
		wheel := wheelScroll{accelerate: true}
		wheel.next(1, at(0))

		if got := wheel.next(1, at(100)); got != 1 {
			t.Fatalf("next() = %d, want 1", got)
		}
	})

	t.Run("should_move_more_rows_when_the_notches_arrive_faster", func(t *testing.T) {
		wheel := wheelScroll{accelerate: true}
		wheel.next(1, at(0))

		if got := wheel.next(1, at(50)); got != 2 {
			t.Fatalf("next(50ms) = %d, want 2", got)
		}
	})

	t.Run("should_move_five_rows_when_the_notches_are_twenty_ms_apart", func(t *testing.T) {
		wheel := wheelScroll{accelerate: true}
		wheel.next(1, at(0))

		if got := wheel.next(1, at(20)); got != 5 {
			t.Fatalf("next(20ms) = %d, want 5", got)
		}
	})

	t.Run("should_move_one_row_when_the_events_are_a_burst_of_one_notch", func(t *testing.T) {
		wheel := wheelScroll{accelerate: true}
		wheel.next(1, at(0))

		if got := wheel.next(1, at(3)); got != 1 {
			t.Fatalf("next(3ms) = %d, want 1", got)
		}
	})

	t.Run("should_start_a_new_gesture_when_the_direction_changes", func(t *testing.T) {
		wheel := wheelScroll{accelerate: true}
		wheel.next(1, at(0))
		wheel.next(1, at(20))

		if got := wheel.next(-1, at(25)); got != 1 {
			t.Fatalf("next(-1) = %d, want 1", got)
		}
	})

	t.Run("should_start_a_new_gesture_when_the_wheel_rests", func(t *testing.T) {
		wheel := wheelScroll{accelerate: true}
		wheel.next(1, at(0))

		if got := wheel.next(1, at(1000)); got != 1 {
			t.Fatalf("next(1000ms) = %d, want 1", got)
		}
	})

	t.Run("should_move_the_fixed_count_when_one_is_configured", func(t *testing.T) {
		wheel := wheelScroll{lines: 4, accelerate: true}
		wheel.next(1, at(0))

		if got := wheel.next(1, at(1)); got != 4 {
			t.Fatalf("next() = %d, want the fixed 4", got)
		}
	})

	t.Run("should_move_one_row_when_the_terminal_already_accelerates", func(t *testing.T) {
		wheel := wheelScroll{}
		wheel.next(1, at(0))

		if got := wheel.next(1, at(1)); got != 1 {
			t.Fatalf("next() = %d, want 1", got)
		}
	})
}
