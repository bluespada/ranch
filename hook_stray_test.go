package ranch

import (
	"sync"
	"testing"
)

// Contract for the frame session: hooks belong to the render goroutine. A hook
// call from another goroutine returns its value and records nothing into the
// frame, matching the documented rule in error-handling.md, without racing the
// render goroutine's session state or needing a lock.
func TestHookStrayGoroutineRecordsNothing(t *testing.T) {
	t.Run("should_return_the_value_without_recording_when_another_goroutine_calls_use", func(t *testing.T) {
		store := NewStore(7)
		session := beginFrame(Env{})
		defer endFrame()
		var wg sync.WaitGroup
		wg.Add(1)
		var got int
		go func() {
			defer wg.Done()
			got = Use(store, func(v *int) int { return *v })
		}()
		wg.Wait()

		if got != 7 {
			t.Fatalf("Use() from another goroutine = %d, want 7", got)
		}
		if len(session.stores) != 0 {
			t.Fatalf("session stores = %d after a stray Use, want 0 recorded", len(session.stores))
		}
		if len(session.readers) != 0 {
			t.Fatalf("session readers = %d after a stray Use, want 0 recorded", len(session.readers))
		}
	})

	t.Run("should_still_record_on_the_goroutine_that_opened_the_frame", func(t *testing.T) {
		store := NewStore(7)
		session := beginFrame(Env{})
		defer endFrame()

		got := Use(store, func(v *int) int { return *v })

		if got != 7 {
			t.Fatalf("Use() = %d, want 7", got)
		}
		if len(session.stores) != 1 {
			t.Fatalf("session stores = %d, want 1 recorded on the owning goroutine", len(session.stores))
		}
	})
}
