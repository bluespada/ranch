package element

import (
	"math"
	"testing"
	"time"

	"github.com/bluespada/ranch/internal/motion"
)

func TestAnimationProgress(t *testing.T) {
	t.Run("should_map_elapsed_time_modulo_the_duration", func(t *testing.T) {
		if got := animationProgress(250*time.Millisecond, time.Second, motion.Linear); math.Abs(got-0.25) > 1e-9 {
			t.Fatalf("progress = %v, want 0.25", got)
		}
		if got := animationProgress(1250*time.Millisecond, time.Second, motion.Linear); math.Abs(got-0.25) > 1e-9 {
			t.Fatalf("wrapped progress = %v, want 0.25", got)
		}
	})

	t.Run("should_report_zero_for_a_nonpositive_duration", func(t *testing.T) {
		if got := animationProgress(time.Second, 0, motion.Linear); got != 0 {
			t.Fatalf("progress = %v, want 0", got)
		}
	})

	t.Run("should_apply_ease_curves", func(t *testing.T) {
		cases := []struct {
			ease motion.Ease
			p    float64
			want float64
		}{
			{motion.Linear, 0.5, 0.5},
			{motion.EaseIn, 0.5, 0.125},
			{motion.EaseOut, 0.5, 0.875},
			{motion.EaseInOut, 0.25, 0.0625},
			{motion.EaseInOut, 0.75, 0.9375},
			{motion.Ease(99), 0.5, 0.5},
		}
		for _, tc := range cases {
			if got := applyEase(tc.ease, tc.p); math.Abs(got-tc.want) > 1e-9 {
				t.Fatalf("applyEase(%v, %v) = %v, want %v", tc.ease, tc.p, got, tc.want)
			}
		}
	})

	t.Run("should_clamp_the_ease_input", func(t *testing.T) {
		if got := applyEase(motion.EaseIn, 2); got != 1 {
			t.Fatalf("applyEase(2) = %v, want 1", got)
		}
		if got := applyEase(motion.EaseOut, -1); got != 0 {
			t.Fatalf("applyEase(-1) = %v, want 0", got)
		}
	})
}

func TestAnimationClockInternals(t *testing.T) {
	var clock *AnimationClock
	clock.Advance(time.Second) // nil-safe
	clock.Reset()
	clock.MarkActive()
	if clock.Elapsed() != 0 || clock.Active() {
		t.Fatalf("nil clock elapsed/active = %v/%v, want 0/false", clock.Elapsed(), clock.Active())
	}

	c := NewAnimationClock()
	c.Advance(-time.Second)
	if c.Elapsed() != 0 {
		t.Fatalf("negative advance moved the clock to %v", c.Elapsed())
	}
	c.Advance(100 * time.Millisecond)
	c.Advance(50 * time.Millisecond)
	if c.Elapsed() != 150*time.Millisecond {
		t.Fatalf("Elapsed() = %v, want 150ms", c.Elapsed())
	}
	if c.Active() {
		t.Fatalf("Active() = true before any mark")
	}
	c.MarkActive()
	if !c.Active() {
		t.Fatalf("Active() = false after MarkActive")
	}
	c.Reset()
	if c.Active() {
		t.Fatalf("Active() = true after Reset, want cleared")
	}
	if c.Elapsed() != 150*time.Millisecond {
		t.Fatalf("Reset cleared elapsed to %v, want it kept", c.Elapsed())
	}
}

func TestAnimateInternals(t *testing.T) {
	t.Run("should_measure_the_largest_frame", func(t *testing.T) {
		a := Animate{Children: []Element{
			Text{Child: "a"},
			Text{Child: "longer"},
			Text{Child: "ab\ncd"},
		}}
		got := a.Measure(Constraints{MaxWidth: 20})
		if got != (Size{Width: 6, Height: 2}) {
			t.Fatalf("Measure() = %v, want 6x2", got)
		}
	})

	t.Run("should_measure_zero_without_children", func(t *testing.T) {
		if got := (Animate{}).Measure(Constraints{MaxWidth: 20}); got != (Size{}) {
			t.Fatalf("Measure() = %v, want zero", got)
		}
	})

	t.Run("should_skip_nil_children_when_measuring", func(t *testing.T) {
		a := Animate{Children: []Element{nil, Text{Child: "hi"}, nil}}
		if got := a.Measure(Constraints{MaxWidth: 20}); got != (Size{Width: 2, Height: 1}) {
			t.Fatalf("Measure() = %v, want 2x1", got)
		}
	})
}
