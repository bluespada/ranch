package motion

import (
	"math"
	"testing"
	"time"
)

func TestValueTween(t *testing.T) {
	t.Run("should_reach_the_target_at_the_end_of_the_duration", func(t *testing.T) {
		value := New(0)
		value.Start(100, Transition{Type: Tween, Duration: 100 * time.Millisecond})
		value.Step(50 * time.Millisecond)
		if got := value.Current(); math.Abs(got-50) > 0.001 {
			t.Fatalf("Current() = %v, want 50 halfway", got)
		}
		if active := value.Step(50 * time.Millisecond); active {
			t.Fatalf("Step() = true, want the tween to settle at its duration")
		}
		if got := value.Current(); got != 100 {
			t.Fatalf("Current() = %v, want 100", got)
		}
	})

	t.Run("should_jump_when_the_duration_is_zero", func(t *testing.T) {
		value := New(0)
		value.Start(10, Transition{Type: Tween})
		if value.Active() {
			t.Fatalf("Active() = true, want an instant jump")
		}
		if got := value.Current(); got != 10 {
			t.Fatalf("Current() = %v, want 10", got)
		}
	})

	t.Run("should_apply_the_easing_curve", func(t *testing.T) {
		value := New(0)
		value.Start(100, Transition{Type: Tween, Duration: 100 * time.Millisecond, Ease: EaseIn})
		value.Step(50 * time.Millisecond)
		if got := value.Current(); math.Abs(got-12.5) > 0.001 {
			t.Fatalf("Current() = %v, want 12.5 for cubic ease in", got)
		}
	})
}

func TestValueSpring(t *testing.T) {
	t.Run("should_settle_on_the_target", func(t *testing.T) {
		value := New(0)
		value.Start(100, Transition{Type: Spring, VisualDuration: 100 * time.Millisecond})
		for range 600 {
			if !value.Step(16 * time.Millisecond) {
				break
			}
		}
		if value.Active() {
			t.Fatalf("Active() = true, want the spring to settle")
		}
		if got := value.Current(); got != 100 {
			t.Fatalf("Current() = %v, want 100", got)
		}
	})

	t.Run("should_overshoot_when_bounce_is_high", func(t *testing.T) {
		value := New(0)
		value.Start(100, Transition{Type: Spring, VisualDuration: 100 * time.Millisecond, Bounce: 0.8})
		highest := 0.0
		for range 200 {
			if !value.Step(8 * time.Millisecond) {
				break
			}
			highest = math.Max(highest, value.Current())
		}
		if highest <= 100 {
			t.Fatalf("highest = %v, want overshoot past 100", highest)
		}
	})

	t.Run("should_not_overshoot_without_bounce", func(t *testing.T) {
		value := New(0)
		value.Start(100, Transition{Type: Spring, VisualDuration: 100 * time.Millisecond})
		for range 200 {
			if !value.Step(8 * time.Millisecond) {
				break
			}
			if value.Current() > 100.001 {
				t.Fatalf("Current() = %v, want no overshoot at bounce 0", value.Current())
			}
		}
	})

	t.Run("should_stay_finite_for_a_large_step", func(t *testing.T) {
		value := New(0)
		value.Start(100, Transition{Type: Spring, VisualDuration: 50 * time.Millisecond, Bounce: 0.6})
		value.Step(5 * time.Second)
		got := value.Current()
		if math.IsNaN(got) || math.IsInf(got, 0) {
			t.Fatalf("Current() = %v, want a finite value", got)
		}
	})
}

func TestValueControl(t *testing.T) {
	t.Run("should_keep_running_when_the_same_target_is_set_again", func(t *testing.T) {
		value := New(0)
		transition := Transition{Type: Tween, Duration: 100 * time.Millisecond}
		value.Start(100, transition)
		value.Step(40 * time.Millisecond)
		before := value.Current()
		value.Start(100, transition)
		if got := value.Current(); got != before {
			t.Fatalf("Current() = %v, want %v after restarting the same target", got, before)
		}
	})

	t.Run("should_jump_immediately_when_instant", func(t *testing.T) {
		value := New(0)
		value.Start(50, Transition{Type: Instant})
		if value.Active() || value.Current() != 50 {
			t.Fatalf("value = %v active = %v, want 50 and settled", value.Current(), value.Active())
		}
	})

	t.Run("should_stop_stepping_after_jump", func(t *testing.T) {
		value := New(0)
		value.Start(100, Transition{Type: Tween, Duration: time.Second})
		value.Jump(25)
		if value.Step(time.Second) {
			t.Fatalf("Step() = true, want false after Jump")
		}
		if got := value.Current(); got != 25 {
			t.Fatalf("Current() = %v, want 25", got)
		}
	})
}
