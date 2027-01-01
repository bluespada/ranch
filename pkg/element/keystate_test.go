package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
)

func TestKeyState(t *testing.T) {
	t.Run("should_report_held_after_press_until_release", func(t *testing.T) {
		var state element.KeyState

		state.Apply(input.Key{Code: input.KeyA, Kind: input.KeyPress})

		if !state.Held(input.KeyA) {
			t.Fatal("Held(a) = false, want true after press")
		}
		state.Apply(input.Key{Code: input.KeyA, Kind: input.KeyRelease})
		if state.Held(input.KeyA) {
			t.Fatal("Held(a) = true, want false after release")
		}
	})

	t.Run("should_report_pressed_and_released_only_for_the_frame_they_arrived", func(t *testing.T) {
		var state element.KeyState

		state.Apply(input.Key{Code: input.KeyA, Kind: input.KeyPress})
		state.BeginFrame()

		if !state.Pressed(input.KeyA) {
			t.Fatal("Pressed(a) = false, want true in the frame after the press")
		}
		state.BeginFrame()
		if state.Pressed(input.KeyA) {
			t.Fatal("Pressed(a) = true, want false in the next frame")
		}
		if !state.Held(input.KeyA) {
			t.Fatal("Held(a) = false, want true while still held")
		}

		state.Apply(input.Key{Code: input.KeyA, Kind: input.KeyRelease})
		state.BeginFrame()
		if !state.Released(input.KeyA) {
			t.Fatal("Released(a) = false, want true in the frame after the release")
		}
	})

	t.Run("should_treat_a_repeat_as_a_held_press_edge", func(t *testing.T) {
		var state element.KeyState

		state.Apply(input.Key{Code: input.KeyA, Kind: input.KeyPress})
		state.BeginFrame()
		state.Apply(input.Key{Code: input.KeyA, Kind: input.KeyRepeat})
		state.BeginFrame()

		if !state.Held(input.KeyA) || !state.Pressed(input.KeyA) {
			t.Fatal("Held or Pressed false after a repeat, want both true")
		}
	})

	t.Run("should_clear_held_keys_on_release_all", func(t *testing.T) {
		var state element.KeyState
		state.Apply(input.Key{Code: input.KeyA, Kind: input.KeyPress})

		state.ReleaseAll()
		state.BeginFrame()

		if state.Held(input.KeyA) {
			t.Fatal("Held(a) = true, want false after ReleaseAll")
		}
		if !state.Released(input.KeyA) {
			t.Fatal("Released(a) = false, want true after ReleaseAll")
		}
	})
}
