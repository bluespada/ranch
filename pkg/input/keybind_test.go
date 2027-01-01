package input_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/input"
)

func TestKeybindMatches(t *testing.T) {
	t.Run("should_match_when_mods_and_key_are_equal", func(t *testing.T) {
		bind := input.Keybind{Mods: input.ModCtrl, Key: input.KeyQ}
		key := input.Key{Code: input.KeyQ, Mods: input.ModCtrl, Kind: input.KeyPress}

		got := bind.Matches(key)

		if !got {
			t.Fatalf("Matches(ctrl+q) = false, want true")
		}
	})

	t.Run("should_not_match_when_the_event_is_a_release", func(t *testing.T) {
		bind := input.Keybind{Mods: input.ModCtrl, Key: input.KeyQ}
		key := input.Key{Code: input.KeyQ, Mods: input.ModCtrl, Kind: input.KeyRelease}

		got := bind.Matches(key)

		if got {
			t.Fatalf("Matches(ctrl+q release) = true, want false")
		}
	})

	t.Run("should_match_when_the_event_is_a_repeat", func(t *testing.T) {
		bind := input.Keybind{Key: input.KeyQ}
		key := input.Key{Code: input.KeyQ, Kind: input.KeyRepeat}

		got := bind.Matches(key)

		if !got {
			t.Fatalf("Matches(q repeat) = false, want true")
		}
	})

	t.Run("should_not_match_when_mods_differ", func(t *testing.T) {
		bind := input.Keybind{Mods: input.ModCtrl, Key: input.KeyQ}
		key := input.Key{Code: input.KeyQ, Mods: input.ModAlt, Kind: input.KeyPress}

		got := bind.Matches(key)

		if got {
			t.Fatalf("Matches(alt+q) = true, want false")
		}
	})

	t.Run("should_not_match_when_key_differs", func(t *testing.T) {
		bind := input.Keybind{Mods: input.ModCtrl, Key: input.KeyQ}
		key := input.Key{Code: input.KeyW, Mods: input.ModCtrl, Kind: input.KeyPress}

		got := bind.Matches(key)

		if got {
			t.Fatalf("Matches(ctrl+w) = true, want false")
		}
	})

	t.Run("should_not_match_when_bind_has_no_modifier_and_event_has_one", func(t *testing.T) {
		bind := input.Keybind{Key: input.KeyQ}
		key := input.Key{Code: input.KeyQ, Mods: input.ModCtrl, Kind: input.KeyPress}

		got := bind.Matches(key)

		if got {
			t.Fatalf("Matches(ctrl+q against q) = true, want false")
		}
	})
}

func TestModsContains(t *testing.T) {
	t.Run("should_report_contained_when_every_bits_is_set", func(t *testing.T) {
		mods := input.ModCtrl | input.ModAlt

		got := mods.Contains(input.ModCtrl)

		if !got {
			t.Fatalf("Contains(ModCtrl) = false, want true")
		}
	})

	t.Run("should_report_not_contained_when_a_bit_is_missing", func(t *testing.T) {
		mods := input.ModCtrl

		got := mods.Contains(input.ModShift)

		if got {
			t.Fatalf("Contains(ModShift) = true, want false")
		}
	})
}
