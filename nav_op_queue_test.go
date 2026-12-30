package ranch

import (
	"sync"
	"testing"
)

// Contract for the deferred route queue on navigator:
// - Push, Pop, and ShowModal may be called from any goroutine; the call queues
//   an operation and the render goroutine applies it;
// - queued operations apply in call order: a push followed by a pop leaves the
//   stack empty, not the route popped before it was pushed;
// - the queue holds no lock, so concurrent producers and the render goroutine
//   draining are race-free;
// - a drained node is recycled, so a steady push and pop does not allocate.
func TestNavOpQueue(t *testing.T) {
	t.Run("should_apply_a_push_then_a_pop_in_call_order", func(t *testing.T) {
		runtime := newNavRuntime(t, &navRoot{})
		page := &navTestPage{label: "page"}
		runtime.nav.pushRoute(page, nil, navPage, nil)
		runtime.nav.closeTop("done")

		entries := runtime.nav.snapshot()

		if len(entries) != 0 {
			t.Fatalf("entries = %+v, want empty: the pop must apply after the push", entries)
		}
	})

	t.Run("should_apply_two_pushes_in_call_order", func(t *testing.T) {
		runtime := newNavRuntime(t, &navRoot{})
		first := &navTestPage{label: "first"}
		second := &navTestPage{label: "second"}
		runtime.nav.pushRoute(first, nil, navPage, nil)
		runtime.nav.pushRoute(second, nil, navPage, nil)

		entries := runtime.nav.snapshot()

		if len(entries) != 2 || entries[1].component != second {
			t.Fatalf("entries = %+v, want first then second on top", entries)
		}
	})

	t.Run("should_apply_a_pop_then_a_push_in_call_order", func(t *testing.T) {
		runtime := newNavRuntime(t, &navRoot{})
		first := &navTestPage{label: "first"}
		second := &navTestPage{label: "second"}
		runtime.nav.pushRoute(first, nil, navPage, nil)
		runtime.nav.closeTop(nil)
		runtime.nav.pushRoute(second, nil, navPage, nil)

		entries := runtime.nav.snapshot()

		if len(entries) != 1 || entries[0].component != second {
			t.Fatalf("entries = %+v, want only second after pop then push", entries)
		}
	})

	t.Run("should_be_race_free_when_another_goroutine_pushes_and_pops", func(t *testing.T) {
		runtime := newNavRuntime(t, &navRoot{})
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				runtime.nav.pushRoute(&navTestPage{label: "p"}, nil, navPage, nil)
				runtime.nav.closeTop(nil)
			}
		}()
		for i := 0; i < 200; i++ {
			_ = runtime.nav.snapshot()
		}
		wg.Wait()
	})

	t.Run("should_not_allocate_when_a_queued_op_is_reused", func(t *testing.T) {
		runtime := newNavRuntime(t, &navRoot{})
		runtime.nav.pushRoute(&navTestPage{label: "p"}, nil, navPage, nil)
		runtime.nav.closeTop(nil)
		runtime.nav.snapshot()

		page := &navTestPage{label: "p"}
		allocs := testing.AllocsPerRun(100, func() {
			runtime.nav.pushRoute(page, nil, navPage, nil)
			runtime.nav.closeTop(nil)
			runtime.nav.snapshot()
		})

		if allocs != 0 {
			t.Fatalf("steady push/pop allocated %v times, want 0 from the free list", allocs)
		}
	})
}
