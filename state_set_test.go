package ranch

import "testing"

type fakeBinder struct {
	calls int
}

func (f *fakeBinder) BindWake(func()) {
	f.calls++
}

type stateUserComponent struct {
	StateSet
}

func (c *stateUserComponent) Render() Element {
	return nil
}

func TestStateSet(t *testing.T) {
	t.Run("should_look_up_a_keyed_store", func(t *testing.T) {
		store, err := NewStore("todos", 1)
		if err != nil {
			t.Fatalf("NewStore error = %v, want nil", err)
		}
		var set StateSet

		set.Use(store)

		got, ok := set.LookupState("todos")
		if !ok {
			t.Fatalf("LookupState(todos) = not found, want the store")
		}
		if got != store {
			t.Fatalf("LookupState(todos) = %v, want the registered store", got)
		}
	})

	t.Run("should_report_registered_states", func(t *testing.T) {
		var set StateSet
		binder := &fakeBinder{}

		set.Use(binder)

		states := set.UsedStates()
		if len(states) != 1 {
			t.Fatalf("UsedStates() length = %d, want 1", len(states))
		}
		if states[0] != binder {
			t.Fatalf("UsedStates()[0] = %v, want the registered binder", states[0])
		}
	})

	t.Run("should_ignore_a_nil_state", func(t *testing.T) {
		var set StateSet

		set.Use(nil)

		if got := len(set.UsedStates()); got != 0 {
			t.Fatalf("UsedStates() length = %d, want 0", got)
		}
	})

	t.Run("should_bind_every_registered_state_when_render_starts", func(t *testing.T) {
		runtime, err := New(Options{})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		component := &stateUserComponent{}
		first := &fakeBinder{}
		second := &fakeBinder{}
		component.Use(first)
		component.Use(second)

		runtime.bindUsedStates(component)

		if first.calls != 1 {
			t.Fatalf("first BindWake calls = %d, want 1", first.calls)
		}
		if second.calls != 1 {
			t.Fatalf("second BindWake calls = %d, want 1", second.calls)
		}
	})

	t.Run("should_apply_a_registered_state_without_an_apply_method_on_the_component", func(t *testing.T) {
		runtime, err := New(Options{})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		component := &stateUserComponent{}
		var state State
		component.Use(&state)
		applied := false
		state.Update(func() { applied = true })

		appliers := runtime.bindUsedStates(component)
		if len(appliers) != 1 {
			t.Fatalf("appliers = %d, want 1", len(appliers))
		}
		for _, applier := range appliers {
			applier()
		}

		if !applied {
			t.Fatalf("queued mutation was not applied, want it queued by the registered state")
		}
	})
}
