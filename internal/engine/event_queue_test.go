package engine

import (
	"sync"
	"testing"

	"github.com/bluespada/ranch/pkg/input"
)

// Contract for eventQueue:
// - push appends one event, drain takes every pending event in FIFO order;
// - consecutive mouse motion events coalesce to the newest position, while
//   keys and clicks never drop;
// - push runs on the reader goroutine and drain on the loop goroutine, so the
//   queue must be race-free without a mutex;
// - a drained node is recycled, so a steady stream pushes without allocating.
func TestEventQueue(t *testing.T) {
	t.Run("should_drain_events_in_fifo_order", func(t *testing.T) {
		queue := newEventQueue()
		queue.push(input.Key{Code: input.KeyA})
		queue.push(input.Key{Code: input.KeyB})
		queue.push(input.Key{Code: input.KeyC})

		got := queue.drain()

		if len(got) != 3 {
			t.Fatalf("drained %d events, want 3", len(got))
		}
		if got[0].(input.Key).Code != input.KeyA {
			t.Fatalf("event 0 = %v, want KeyA", got[0])
		}
		if got[1].(input.Key).Code != input.KeyB {
			t.Fatalf("event 1 = %v, want KeyB", got[1])
		}
		if got[2].(input.Key).Code != input.KeyC {
			t.Fatalf("event 2 = %v, want KeyC", got[2])
		}
	})

	t.Run("should_return_nil_when_nothing_is_pending", func(t *testing.T) {
		queue := newEventQueue()

		if got := queue.drain(); got != nil {
			t.Fatalf("drain() on an empty queue = %v, want nil", got)
		}
	})

	t.Run("should_coalesce_consecutive_mouse_motion_to_the_newest_position", func(t *testing.T) {
		queue := newEventQueue()
		queue.push(input.Key{Code: input.KeyA})
		queue.push(input.Mouse{Kind: input.MouseMotion, X: 1, Y: 1})
		queue.push(input.Mouse{Kind: input.MouseMotion, X: 2, Y: 2})
		queue.push(input.Key{Code: input.KeyB})

		got := queue.drain()

		if len(got) != 3 {
			t.Fatalf("drained %d events, want 3 (key, one motion, key)", len(got))
		}
		mouse, ok := got[1].(input.Mouse)
		if !ok || mouse.X != 2 || mouse.Y != 2 {
			t.Fatalf("event 1 = %v, want the newest mouse motion at (2,2)", got[1])
		}
	})

	t.Run("should_not_drop_a_key_between_mouse_motions", func(t *testing.T) {
		queue := newEventQueue()
		queue.push(input.Mouse{Kind: input.MouseMotion, X: 1, Y: 1})
		queue.push(input.Key{Code: input.KeyA})
		queue.push(input.Mouse{Kind: input.MouseMotion, X: 2, Y: 2})

		got := queue.drain()

		if len(got) != 3 {
			t.Fatalf("drained %d events, want 3", len(got))
		}
		if key, ok := got[1].(input.Key); !ok || key.Code != input.KeyA {
			t.Fatalf("event 1 = %v, want KeyA kept between motions", got[1])
		}
	})

	t.Run("should_not_allocate_when_a_drained_node_is_reused", func(t *testing.T) {
		queue := newEventQueue()
		queue.push(input.Key{Code: input.KeyA})
		queue.drain()

		allocs := testing.AllocsPerRun(100, func() {
			queue.push(input.Key{Code: input.KeyA})
			queue.drain()
		})

		if allocs != 0 {
			t.Fatalf("steady push/drain allocated %v times, want 0 from the free list", allocs)
		}
	})

	t.Run("should_be_race_free_between_concurrent_push_and_drain", func(t *testing.T) {
		queue := newEventQueue()
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 1000; i++ {
				queue.push(input.Key{Code: input.KeyA})
			}
		}()
		for i := 0; i < 1000; i++ {
			queue.drain()
		}
		wg.Wait()
	})
}
