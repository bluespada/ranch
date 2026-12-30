package ranch

import (
	"sync"
	"testing"
)

// Contract for the frame session: only the goroutine that opened the session
// records into it. A hook call from another goroutine returns its value and
// records nothing, so the render goroutine's session fields stay race-free
// without a mutex.
func TestSessionCrossGoroutineUse(t *testing.T) {
	t.Run("should_not_record_a_use_from_another_goroutine", func(t *testing.T) {
		store := NewStore(1)
		session := beginFrame(Env{})
		defer endFrame()
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 1000; i++ {
				_ = Use(store, func(v *int) int { return *v })
			}
		}()
		for i := 0; i < 1000; i++ {
			_ = session.needsFrame()
		}
		wg.Wait()

		if len(session.stores) != 0 {
			t.Fatalf("session stores = %d after stray Use calls, want 0 recorded", len(session.stores))
		}
	})
}
