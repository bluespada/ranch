package engine

import (
	"testing"
)

func TestRequestResize(t *testing.T) {
	t.Run("should_enqueue_a_resize_request", func(t *testing.T) {
		e := &Engine{resize: make(chan struct{}, 1)}

		e.RequestResize()

		if len(e.resize) != 1 {
			t.Fatalf("queued resize requests = %d, want 1", len(e.resize))
		}
	})

	t.Run("should_enqueue_a_resize_notifier_request", func(t *testing.T) {
		e := &Engine{resize: make(chan struct{}, 1)}

		e.ResizeNotifier()

		if len(e.resize) != 1 {
			t.Fatalf("queued resize requests = %d, want 1", len(e.resize))
		}
	})

	t.Run("should_coalesce_requests_when_the_queue_is_full", func(t *testing.T) {
		e := &Engine{resize: make(chan struct{}, 1)}
		e.resize <- struct{}{}

		e.RequestResize()
		e.ResizeNotifier()

		if len(e.resize) != 1 {
			t.Fatalf("queued resize requests = %d, want 1", len(e.resize))
		}
	})

	t.Run("should_ignore_requests_without_a_queue", func(t *testing.T) {
		e := &Engine{}

		e.RequestResize()
		e.ResizeNotifier()
	})

	t.Run("should_run_the_same_handler_for_both_entry_points", func(t *testing.T) {
		e := &Engine{resize: make(chan struct{}, 1)}

		e.RequestResize()
		<-e.resize
		e.ResizeNotifier()
		<-e.resize

		if len(e.resize) != 0 {
			t.Fatalf("queued resize requests = %d, want none after draining", len(e.resize))
		}
	})
}
