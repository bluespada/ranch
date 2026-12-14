package ranch_test

import (
	"testing"

	"github.com/bluespada/ranch"
)

type counter struct {
	ranch.State
	count int
}

func TestStateUpdate(t *testing.T) {
	t.Run("should_leave_value_unchanged_when_update_is_only_queued", func(t *testing.T) {
		var state counter

		state.Update(func() { state.count++ })

		if state.count != 0 {
			t.Fatalf("count = %d, want 0 before Apply", state.count)
		}
		if !state.Pending() {
			t.Fatalf("Pending() = false, want true")
		}
	})

	t.Run("should_run_mutation_when_apply_is_called", func(t *testing.T) {
		var state counter
		state.Update(func() { state.count++ })

		state.Apply()

		if state.count != 1 {
			t.Fatalf("count = %d, want 1", state.count)
		}
		if state.Pending() {
			t.Fatalf("Pending() = true, want false after Apply")
		}
	})

	t.Run("should_run_mutations_in_submission_order_when_several_are_queued", func(t *testing.T) {
		var state counter
		state.Update(func() { state.count = 1 })
		state.Update(func() { state.count *= 10 })

		state.Apply()

		if state.count != 10 {
			t.Fatalf("count = %d, want 10", state.count)
		}
	})

	t.Run("should_apply_each_mutation_once_when_apply_runs_twice", func(t *testing.T) {
		var state counter
		state.Update(func() { state.count++ })

		state.Apply()
		state.Apply()

		if state.count != 1 {
			t.Fatalf("count = %d, want 1", state.count)
		}
	})

	t.Run("should_keep_queued_mutation_when_apply_runs_first", func(t *testing.T) {
		var state counter
		state.Apply()
		state.Update(func() { state.count = 7 })

		state.Apply()

		if state.count != 7 {
			t.Fatalf("count = %d, want 7", state.count)
		}
	})

	t.Run("should_ignore_nil_when_update_receives_nothing", func(t *testing.T) {
		var state counter

		state.Update(nil)

		if state.Pending() {
			t.Fatalf("Pending() = true, want false")
		}
	})

	t.Run("should_queue_mutation_when_update_comes_from_another_goroutine", func(t *testing.T) {
		var state counter
		queued := make(chan struct{})
		go func() {
			state.Update(func() { state.count++ })
			close(queued)
		}()
		<-queued

		state.Apply()

		if state.count != 1 {
			t.Fatalf("count = %d, want 1", state.count)
		}
	})
}
