package engine

import (
	"testing"
)

// Contract for SelectedText: it reports the text of the current selection and
// the empty string when nothing is selected. It can be called from another
// goroutine while the loop owns the engine, so reads and the loop's cache
// update must be race-free without a mutex.
func TestSelectedTextIsRaceFree(t *testing.T) {
	t.Run("should_report_empty_text_when_nothing_is_selected", func(t *testing.T) {
		engine := &Engine{}

		if got := engine.SelectedText(); got != "" {
			t.Fatalf("SelectedText() = %q, want the empty string", got)
		}
	})

	t.Run("should_publish_the_cached_text_across_goroutines_without_a_race", func(t *testing.T) {
		engine := &Engine{}
		done := make(chan struct{})
		go func() {
			for i := 0; i < 1000; i++ {
				_ = engine.SelectedText()
			}
			close(done)
		}()
		for i := 0; i < 1000; i++ {
			engine.cacheSelectedText()
		}
		<-done
	})
}
