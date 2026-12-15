package element_test

import (
	"testing"
	"time"

	"github.com/bluespada/ranch/internal/motion"
	"github.com/bluespada/ranch/pkg/element"
)

func animateFrame(t *testing.T, clock *element.AnimationClock, animate element.Animate) string {
	t.Helper()
	frame := newFrameRecorder(4, 1)
	env := element.WithAnimationClock(element.Env{Terminal: element.Size{Width: 4, Height: 1}, Element: element.Size{Width: 4, Height: 1}}, clock)
	painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 1}, env)
	animate.Paint(painter)
	for x := 0; x < 4; x++ {
		if cell, ok := frame.cells[point{x, 0}]; ok && cell.rune != ' ' {
			return string(cell.rune)
		}
	}
	return ""
}

func spinner() element.Animate {
	return element.Animate{
		Children: []element.Element{
			element.Text{Child: "a"},
			element.Text{Child: "b"},
			element.Text{Child: "c"},
		},
		DurationMs: 300,
	}
}

func TestAnimate(t *testing.T) {
	t.Run("should_measure_the_largest_frame", func(t *testing.T) {
		animate := element.Animate{Children: []element.Element{
			element.Text{Child: "a"},
			element.Text{Child: "long"},
		}}
		size := animate.Measure(element.Constraints{MaxWidth: 10, Env: element.Env{}})
		if size.Width != 4 || size.Height != 1 {
			t.Fatalf("Measure() = %+v, want 4x1", size)
		}
	})

	t.Run("should_show_the_frame_for_the_elapsed_time", func(t *testing.T) {
		clock := element.NewAnimationClock()
		clock.Advance(50 * time.Millisecond)
		if got := animateFrame(t, clock, spinner()); got != "a" {
			t.Fatalf("frame = %q, want a", got)
		}
		clock.Advance(100 * time.Millisecond)
		if got := animateFrame(t, clock, spinner()); got != "b" {
			t.Fatalf("frame = %q, want b", got)
		}
		clock.Advance(140 * time.Millisecond)
		if got := animateFrame(t, clock, spinner()); got != "c" {
			t.Fatalf("frame = %q, want c", got)
		}
	})

	t.Run("should_loop_after_one_pass", func(t *testing.T) {
		clock := element.NewAnimationClock()
		clock.Advance(350 * time.Millisecond)
		if got := animateFrame(t, clock, spinner()); got != "a" {
			t.Fatalf("frame = %q, want a after wrapping", got)
		}
	})

	t.Run("should_mark_the_clock_active_while_animating", func(t *testing.T) {
		clock := element.NewAnimationClock()
		animateFrame(t, clock, spinner())
		if !clock.Active() {
			t.Fatal("Active() = false, want true while an Animate is painted")
		}
	})

	t.Run("should_stay_static_without_a_duration", func(t *testing.T) {
		clock := element.NewAnimationClock()
		animate := spinner()
		animate.DurationMs = 0
		clock.Advance(200 * time.Millisecond)
		if got := animateFrame(t, clock, animate); got != "a" {
			t.Fatalf("frame = %q, want a", got)
		}
		if clock.Active() {
			t.Fatal("Active() = true, want false without a duration")
		}
	})

	t.Run("should_show_the_first_frame_when_instant", func(t *testing.T) {
		clock := element.NewAnimationClock()
		animate := spinner()
		animate.Transition = motion.Instant
		clock.Advance(200 * time.Millisecond)
		if got := animateFrame(t, clock, animate); got != "a" {
			t.Fatalf("frame = %q, want a", got)
		}
		if clock.Active() {
			t.Fatal("Active() = true, want false for an instant transition")
		}
	})

	t.Run("should_apply_the_ease_to_the_frame_order", func(t *testing.T) {
		clock := element.NewAnimationClock()
		animate := spinner()
		animate.Ease = motion.EaseIn
		clock.Advance(150 * time.Millisecond)
		if got := animateFrame(t, clock, animate); got != "a" {
			t.Fatalf("frame = %q, want a with ease-in at half duration", got)
		}
	})
}
