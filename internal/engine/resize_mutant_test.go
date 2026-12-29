package engine

import (
	"testing"
)

func TestRequestResizeMutants(t *testing.T) {
	t.Run("should_enqueue_a_normal_resize_request", func(t *testing.T) {
		e := &Engine{manualResize: make(chan struct{}, 1)}

		e.ResizeNotifier()

		if len(e.manualResize) != 1 {
			t.Fatalf("queued resize requests = %d, want 1", len(e.manualResize))
		}
		if e.forcedResize.Load() {
			t.Fatal("forcedResize = true, want false for normal resize")
		}
	})

	t.Run("should_mark_and_enqueue_a_forced_resize_request", func(t *testing.T) {
		e := &Engine{manualResize: make(chan struct{}, 1)}

		e.RequestForcedResize()

		if len(e.manualResize) != 1 {
			t.Fatalf("queued resize requests = %d, want 1", len(e.manualResize))
		}
		if !e.forcedResize.Load() {
			t.Fatal("forcedResize = false, want true")
		}
	})

	t.Run("should_coalesce_requests_when_the_resize_queue_is_full", func(t *testing.T) {
		e := &Engine{manualResize: make(chan struct{}, 1)}
		e.manualResize <- struct{}{}

		e.ResizeNotifier()
		e.RequestForcedResize()

		if len(e.manualResize) != 1 {
			t.Fatalf("queued resize requests = %d, want 1", len(e.manualResize))
		}
		if !e.forcedResize.Load() {
			t.Fatal("forcedResize = false, want forced request retained")
		}
	})

	t.Run("should_ignore_requests_without_a_resize_queue", func(t *testing.T) {
		e := &Engine{}

		e.ResizeNotifier()
		e.RequestForcedResize()

		if !e.forcedResize.Load() {
			t.Fatal("forcedResize = false, want force state retained")
		}
	})
}
