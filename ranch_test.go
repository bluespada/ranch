package ranch_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/bluespada/ranch"
)

func TestNew(t *testing.T) {
	t.Run("should_reject_screen_mode_when_it_carries_unknown_bits", func(t *testing.T) {
		_, err := ranch.New(ranch.Options{ScreenMode: ranch.InlineRenderer | ranch.AltRenderer | 8})

		if !errors.Is(err, ranch.ErrScreenMode) {
			t.Fatalf("New() error = %v, want ErrScreenMode", err)
		}
	})

	t.Run("should_return_runtime_when_options_are_valid", func(t *testing.T) {
		runtime, err := ranch.New(ranch.Options{ScreenMode: ranch.InlineRenderer})

		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		if runtime == nil {
			t.Fatalf("New() runtime = nil, want a runtime")
		}
	})
}

func TestRender(t *testing.T) {
	t.Run("should_reject_argument_when_it_is_neither_component_nor_element", func(t *testing.T) {
		runtime, err := ranch.New(ranch.Options{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}

		err = runtime.Render(42)

		const want = "ranch: Render does not accept int"
		if err == nil || err.Error() != want {
			t.Fatalf("Render(42) error = %v, want %q", err, want)
		}
	})
}
