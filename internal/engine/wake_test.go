package engine

import "testing"

func TestEngineWake(t *testing.T) {
	t.Run("should_coalesce_repeated_wakes", func(t *testing.T) {
		engine := &Engine{wake: make(chan struct{}, 1)}

		engine.Wake()
		engine.Wake()

		select {
		case <-engine.wake:
		default:
			t.Fatalf("wake channel is empty, want one signal")
		}
		select {
		case <-engine.wake:
			t.Fatalf("wake channel holds a second signal, want one")
		default:
		}
	})

	t.Run("should_mark_the_loop_as_wake_driven", func(t *testing.T) {
		engine := &Engine{wake: make(chan struct{}, 1)}

		engine.EnableWake()

		if !engine.wakeBound.Load() {
			t.Fatalf("wakeBound = false, want true")
		}
	})
}
