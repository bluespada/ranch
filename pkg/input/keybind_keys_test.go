package input_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/input"
)

func TestKeybindAlternativeKeys(t *testing.T) {
	t.Run("should_match_an_alternative_key_code", func(t *testing.T) {
		bind := input.Keybind{Keys: []input.KeyCode{input.KeyUp, input.KeyK}}

		if !bind.Matches(input.Key{Code: input.KeyK, Kind: input.KeyPress}) {
			t.Fatalf("Matches(k) = false, want true")
		}
		if !bind.Matches(input.Key{Code: input.KeyUp, Kind: input.KeyPress}) {
			t.Fatalf("Matches(up) = false, want true")
		}
	})

	t.Run("should_require_the_modifiers_on_an_alternative_key", func(t *testing.T) {
		bind := input.Keybind{Mods: input.ModCtrl, Keys: []input.KeyCode{input.KeyK}}

		if bind.Matches(input.Key{Code: input.KeyK, Kind: input.KeyPress}) {
			t.Fatalf("Matches(k without ctrl) = true, want false")
		}
		if !bind.Matches(input.Key{Code: input.KeyK, Mods: input.ModCtrl, Kind: input.KeyPress}) {
			t.Fatalf("Matches(ctrl+k) = false, want true")
		}
	})

	t.Run("should_match_neither_when_no_key_is_set", func(t *testing.T) {
		bind := input.Keybind{}

		if bind.Matches(input.Key{Code: input.KeyK, Kind: input.KeyPress}) {
			t.Fatalf("Matches(k) = true, want false")
		}
	})
}
