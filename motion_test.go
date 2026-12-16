package ranch

import (
	"testing"
	"time"
)

func TestMotionValue(t *testing.T) {
	t.Run("should_start_settled_at_the_initial_value", func(t *testing.T) {
		value := NewMotionValue(4)
		if got := value.Current(); got != 4 {
			t.Fatalf("Current() = %v, want 4", got)
		}
		if value.Active() {
			t.Fatalf("Active() = true, want false")
		}
	})

	t.Run("should_step_to_the_target_when_set_and_the_loop_steps", func(t *testing.T) {
		value := NewMotionValue(0)
		value.Set(10, Transition{Type: TransitionTween, Duration: 100 * time.Millisecond})
		if !value.Active() {
			t.Fatalf("Active() = false, want true after Set")
		}
		value.step(50 * time.Millisecond)
		if got := value.Current(); got != 5 {
			t.Fatalf("Current() = %v, want 5", got)
		}
		if value.step(50 * time.Millisecond) {
			t.Fatalf("step() = true, want the tween to settle")
		}
		if got := value.Current(); got != 10 {
			t.Fatalf("Current() = %v, want 10", got)
		}
	})

	t.Run("should_wake_the_loop_when_set", func(t *testing.T) {
		value := NewMotionValue(0)
		var wakes int
		value.bindWake(func() { wakes++ })
		value.Set(1, Transition{Type: TransitionSpring})
		if wakes != 1 {
			t.Fatalf("wakes = %d, want 1", wakes)
		}
	})

	t.Run("should_jump_without_animating", func(t *testing.T) {
		value := NewMotionValue(0)
		value.Set(10, Transition{Type: TransitionTween, Duration: time.Second})
		value.Jump(7)
		if value.Active() || value.Current() != 7 {
			t.Fatalf("Current() = %v Active() = %v, want 7 and settled", value.Current(), value.Active())
		}
	})
}

func TestMotionSetOrder(t *testing.T) {
	set := newMotionSet(nil)
	first := NewMotionValue(0)
	second := NewMotionValue(0)
	third := NewMotionValue(0)

	set.register(first)
	set.register(second)
	set.register(first)
	set.register(third)

	want := []*MotionValue{first, second, third}
	if len(set.order) != len(want) {
		t.Fatalf("order length = %d, want %d", len(set.order), len(want))
	}
	for i := range want {
		if set.order[i] != want[i] {
			t.Fatalf("order[%d] = %p, want %p", i, set.order[i], want[i])
		}
	}
}

func TestUseMotion(t *testing.T) {
	t.Run("should_animate_the_field_toward_the_target_across_frames", func(t *testing.T) {
		set := newMotionSet(nil)
		session := beginFrame(Env{})
		session.motions = set
		defer endFrame()
		field := 0.0

		got := UseMotion(&field, 10, Transition{Type: TransitionTween, Duration: 100 * time.Millisecond})

		if got != 0 || field != 0 {
			t.Fatalf("UseMotion() = %v field = %v, want the initial value", got, field)
		}
		if !set.active() {
			t.Fatalf("active() = false, want the new animation to be running")
		}
		set.step(100 * time.Millisecond)
		got = UseMotion(&field, 10, Transition{Type: TransitionTween, Duration: 100 * time.Millisecond})
		if got != 10 || field != 10 {
			t.Fatalf("UseMotion() = %v field = %v, want 10", got, field)
		}
		if set.active() {
			t.Fatalf("active() = true, want settled")
		}
	})

	t.Run("should_return_the_field_value_outside_a_render", func(t *testing.T) {
		field := 3.0
		if got := UseMotion(&field, 100, Transition{}); got != 3 {
			t.Fatalf("UseMotion() = %v, want 3", got)
		}
	})
}
