package screen_test

import (
	"errors"
	"testing"

	"github.com/bluespada/ranch/pkg/screen"
)

func TestResolve(t *testing.T) {
	t.Run("should_prefer_alternate_screen_when_both_modes_are_requested", func(t *testing.T) {
		got := screen.Resolve(screen.Inline|screen.Alt, true)

		if got != screen.Alt {
			t.Fatalf("Resolve() = %v, want %v", got, screen.Alt)
		}
	})

	t.Run("should_keep_inline_when_only_inline_is_requested", func(t *testing.T) {
		got := screen.Resolve(screen.Inline, true)

		if got != screen.Inline {
			t.Fatalf("Resolve() = %v, want %v", got, screen.Inline)
		}
	})

	t.Run("should_fall_back_to_inline_when_output_is_not_a_terminal", func(t *testing.T) {
		got := screen.Resolve(screen.Alt, false)

		if got != screen.Inline {
			t.Fatalf("Resolve() = %v, want %v", got, screen.Inline)
		}
	})

	t.Run("should_use_default_mode_when_nothing_is_requested", func(t *testing.T) {
		got := screen.Resolve(0, true)

		if got != screen.Alt {
			t.Fatalf("Resolve(0, true) = %v, want %v", got, screen.Alt)
		}
	})

	t.Run("should_draw_inline_when_nothing_is_requested_and_output_is_not_a_terminal", func(t *testing.T) {
		got := screen.Resolve(0, false)

		if got != screen.Inline {
			t.Fatalf("Resolve(0, false) = %v, want %v", got, screen.Inline)
		}
	})
}

func TestModeValidate(t *testing.T) {
	t.Run("should_accept_zero_when_no_mode_is_requested", func(t *testing.T) {
		var mode screen.Mode

		err := mode.Validate()

		if err != nil {
			t.Fatalf("Validate() error = %v, want nil", err)
		}
	})

	t.Run("should_accept_both_bits_when_both_modes_are_requested", func(t *testing.T) {
		err := (screen.Inline | screen.Alt).Validate()

		if err != nil {
			t.Fatalf("Validate() error = %v, want nil", err)
		}
	})

	t.Run("should_reject_unknown_bits_when_mode_carries_one", func(t *testing.T) {
		err := (screen.Inline | screen.Alt | 4).Validate()

		if !errors.Is(err, screen.ErrUnknownMode) {
			t.Fatalf("Validate() error = %v, want ErrUnknownMode", err)
		}
	})
}
