package engine

import (
	"os"
	"testing"
)

func TestDrainResize(t *testing.T) {
	t.Run("should_drop_every_queued_size_signal", func(t *testing.T) {
		signals := make(chan os.Signal, 4)
		signals <- os.Interrupt
		signals <- os.Interrupt
		signals <- os.Interrupt

		drainResize(signals)

		if len(signals) != 0 {
			t.Fatalf("queued signals = %d, want all drained", len(signals))
		}
	})

	t.Run("should_return_when_no_signal_is_queued", func(t *testing.T) {
		signals := make(chan os.Signal, 1)

		drainResize(signals)

		if len(signals) != 0 {
			t.Fatalf("queued signals = %d, want 0", len(signals))
		}
	})
}
