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

	t.Run("should_report_the_target_it_heads_to", func(t *testing.T) {
		value := New(0)
		value.Start(80, Transition{Type: Tween, Duration: time.Second})

		if got := value.Target(); got != 80 {
			t.Fatalf("Target() = %v, want 80", got)
		}
	})

	t.Run("should_jump_when_target_already_equals_current", func(t *testing.T) {
		value := New(40)
		value.Start(40, Transition{Type: Tween, Duration: time.Second})

		if value.Active() {
			t.Fatalf("Active() = true, want a jump when the value is already at its target")
		}
	})

	t.Run("should_keep_animating_when_step_is_zero", func(t *testing.T) {
		value := New(0)
		value.Start(100, Transition{Type: Tween, Duration: time.Second})

		if active := value.Step(0); !active {
			t.Fatalf("Step(0) = false, want the tween still active")
		}
		if got := value.Current(); got != 0 {
			t.Fatalf("Current() = %v, want 0 after a zero step", got)
		}
	})
}

func TestTransitionSpringParams(t *testing.T) {
	t.Run("should_use_explicit_stiffness_and_damping_when_both_are_set", func(t *testing.T) {
		transition := Transition{Type: Spring, Stiffness: 200, Damping: 30, Mass: 2}

		stiffness, damping, mass := transition.springParams()

		if stiffness != 200 || damping != 30 || mass != 2 {
			t.Fatalf("springParams() = %v %v %v, want 200 30 2", stiffness, damping, mass)
		}
	})

	t.Run("should_derive_stiffness_from_the_default_visual_duration", func(t *testing.T) {
		transition := Transition{Type: Spring}

		stiffness, damping, mass := transition.springParams()

		const omega = 2 * math.Pi / 0.3
		wantStiffness := omega * omega
		wantDamping := 2 * omega
		if math.Abs(stiffness-wantStiffness) > 1e-9 || math.Abs(damping-wantDamping) > 1e-9 || mass != 1 {
			t.Fatalf("springParams() = %v %v %v, want %v %v 1", stiffness, damping, mass, wantStiffness, wantDamping)
		}
	})
}

func TestEaseCurves(t *testing.T) {
	t.Run("should_ease_out_cubically", func(t *testing.T) {
		if got := ease(EaseOut, 0.5); math.Abs(got-0.875) > 1e-9 {
			t.Fatalf("ease(EaseOut, 0.5) = %v, want 0.875", got)
		}
	})

	t.Run("should_ease_in_out_symmetrically", func(t *testing.T) {
		if got := ease(EaseInOut, 0.25); math.Abs(got-0.0625) > 1e-9 {
			t.Fatalf("ease(EaseInOut, 0.25) = %v, want 0.0625", got)
		}
		if got := ease(EaseInOut, 0.75); math.Abs(got-0.9375) > 1e-9 {
			t.Fatalf("ease(EaseInOut, 0.75) = %v, want 0.9375", got)
		}
	})

	t.Run("should_clamp_progress_to_unit_interval", func(t *testing.T) {
		if got := ease(Linear, -1); got != 0 {
			t.Fatalf("ease(Linear, -1) = %v, want 0", got)
		}
		if got := ease(Linear, 2); got != 1 {
			t.Fatalf("ease(Linear, 2) = %v, want 1", got)
		}
	})
}
