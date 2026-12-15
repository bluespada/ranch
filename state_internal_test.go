package ranch

import "testing"

type embeddedState struct {
	State
}

func TestRuntimeBindStateTypedNil(t *testing.T) {
	runtime, err := New(Options{})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}

	runtime.BindState((*State)(nil))
	runtime.BindState((*embeddedState)(nil))
}

func TestStateBind(t *testing.T) {
	t.Run("should_wake_after_update_queues_a_mutation", func(t *testing.T) {
		var state State
		var wakes int
		state.BindWake(func() { wakes++ })

		state.Update(func() {})

		if wakes != 1 {
			t.Fatalf("wakes = %d, want 1", wakes)
		}
		if !state.Pending() {
			t.Fatalf("Pending() = false, want true")
		}
	})

	t.Run("should_not_wake_when_update_receives_nothing", func(t *testing.T) {
		var state State
		var wakes int
		state.BindWake(func() { wakes++ })

		state.Update(nil)

		if wakes != 0 {
			t.Fatalf("wakes = %d, want 0", wakes)
		}
	})

	t.Run("should_stop_waking_after_the_binding_is_cleared", func(t *testing.T) {
		var state State
		var wakes int
		state.BindWake(func() { wakes++ })
		state.BindWake(nil)

		state.Update(func() {})

		if wakes != 0 {
			t.Fatalf("wakes = %d, want 0", wakes)
		}
	})
}
