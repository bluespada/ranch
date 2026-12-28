package ranch

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestStoreBasics(t *testing.T) {
	t.Run("get returns the initial value with a zero version", func(t *testing.T) {
		store := NewStore(3)
		if got := store.Get(); got != 3 {
			t.Fatalf("Get() = %d, want 3", got)
		}
		if got := store.Version(); got != 0 {
			t.Fatalf("Version() = %d, want 0", got)
		}
	})

	t.Run("set replaces the value and bumps the version", func(t *testing.T) {
		store := NewStore(1)
		store.Set(7)
		if got := store.Get(); got != 7 {
			t.Fatalf("Get() = %d, want 7", got)
		}
		if got := store.Version(); got != 1 {
			t.Fatalf("Version() = %d, want 1", got)
		}
		store.Set(8)
		if got := store.Version(); got != 2 {
			t.Fatalf("Version() after second Set = %d, want 2", got)
		}
	})

	t.Run("update mutates in place and bumps the version", func(t *testing.T) {
		store := NewStore(1)
		store.Update(func(v *int) { *v++ })
		if got := store.Get(); got != 2 {
			t.Fatalf("Get() = %d, want 2", got)
		}
		if got := store.Version(); got != 1 {
			t.Fatalf("Version() = %d, want 1", got)
		}
	})

	t.Run("update with a nil closure is a no-op", func(t *testing.T) {
		store := NewStore(5)
		store.Update(nil)
		if store.Get() != 5 || store.Version() != 0 {
			t.Fatalf("Get()=%d Version()=%d, want 5 and 0", store.Get(), store.Version())
		}
	})
}

func TestStoreNilReceiverSafety(t *testing.T) {
	var store *Store[int]

	if got := store.Get(); got != 0 {
		t.Fatalf("nil Get() = %d, want 0", got)
	}
	if got := store.Version(); got != 0 {
		t.Fatalf("nil Version() = %d, want 0", got)
	}
	if got := store.Use(); got != 0 {
		t.Fatalf("nil Use() = %d, want 0", got)
	}
	// None of these may panic.
	store.Set(1)
	store.Update(func(v *int) { *v++ })
	cancel := store.Subscribe(func() {})
	done := make(chan struct{})
	go func() { cancel(); close(done) }()
	<-done

	if got := Use(store, func(v *int) int { return *v }); got != 0 {
		t.Fatalf("nil Use(selector) = %d, want 0", got)
	}
	if got := UseEqual(store, func(v *int) int { return *v }, nil); got != 0 {
		t.Fatalf("nil UseEqual = %d, want 0", got)
	}
}

func TestStoreSubscribe(t *testing.T) {
	t.Run("subscribers run after set and update", func(t *testing.T) {
		store := NewStore(0)
		var calls atomic.Int32
		cancel := store.Subscribe(func() { calls.Add(1) })
		defer cancel()

		store.Set(1)
		store.Update(func(v *int) { *v++ })
		if got := calls.Load(); got != 2 {
			t.Fatalf("subscriber calls = %d, want 2", got)
		}
	})

	t.Run("cancel stops notifications and is idempotent", func(t *testing.T) {
		store := NewStore(0)
		var calls atomic.Int32
		cancel := store.Subscribe(func() { calls.Add(1) })
		cancel()
		cancel() // second call must not panic or double-remove
		store.Set(1)
		if got := calls.Load(); got != 0 {
			t.Fatalf("subscriber calls after cancel = %d, want 0", got)
		}
	})

	t.Run("nil subscriber still returns a usable cancel", func(t *testing.T) {
		store := NewStore(0)
		cancel := store.Subscribe(nil)
		cancel()
		store.Set(1) // no panic
	})

	t.Run("each subscriber runs once per change", func(t *testing.T) {
		store := NewStore(0)
		var a, b atomic.Int32
		store.Subscribe(func() { a.Add(1) })
		cancelB := store.Subscribe(func() { b.Add(1) })
		store.Set(1)
		cancelB()
		store.Set(2)
		if a.Load() != 2 {
			t.Fatalf("a calls = %d, want 2", a.Load())
		}
		if b.Load() != 1 {
			t.Fatalf("b calls = %d, want 1", b.Load())
		}
	})
}

func TestStoreConcurrentAccess(t *testing.T) {
	store := NewStore(0)
	const writers = 100
	var wg sync.WaitGroup
	wg.Add(writers)
	for range writers {
		go func() {
			defer wg.Done()
			store.Update(func(v *int) { *v++ })
		}()
	}
	wg.Wait()
	if got := store.Get(); got != writers {
		t.Fatalf("value = %d, want %d", got, writers)
	}
	if got := store.Version(); got != writers {
		t.Fatalf("Version() = %d, want %d", got, writers)
	}

	// Concurrent readers and writers.
	stop := make(chan struct{})
	var readers sync.WaitGroup
	for range 4 {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = store.Get()
					_ = store.Version()
				}
			}
		}()
	}
	for range 50 {
		store.Update(func(v *int) { *v++ })
	}
	close(stop)
	readers.Wait()
	if got := store.Get(); got != writers+50 {
		t.Fatalf("final value = %d, want %d", got, writers+50)
	}
}

func TestStoreIndependence(t *testing.T) {
	a := NewStore(1)
	b := NewStore(2)
	a.Set(10)
	if a.Get() != 10 || b.Get() != 2 {
		t.Fatalf("a=%d b=%d, want 10 and 2", a.Get(), b.Get())
	}
	if b.Version() != 0 {
		t.Fatalf("b Version() = %d, want 0", b.Version())
	}
}

func TestStoreSelectorReads(t *testing.T) {
	type state struct {
		Count int
		Name  string
	}
	store := NewStore(state{Count: 3, Name: "hi"})

	t.Run("Use inside a frame records a dependency", func(t *testing.T) {
		session := beginFrame(Env{})
		defer endFrame()
		got := Use(store, func(s *state) int { return s.Count })
		if got != 3 {
			t.Fatalf("Use selector = %d, want 3", got)
		}
		if len(session.stores) != 1 {
			t.Fatalf("recorded stores = %d, want 1", len(session.stores))
		}
		if session.needsFrame() {
			t.Fatal("needsFrame() = true before any change, want false")
		}
		store.Update(func(s *state) { s.Name = "changed but unselected" })
		if session.needsFrame() {
			t.Fatal("needsFrame() = true when only an unselected field changed, want false")
		}
		store.Update(func(s *state) { s.Count = 4 })
		if !session.needsFrame() {
			t.Fatal("needsFrame() = false after the selected field changed, want true")
		}
	})

	t.Run("whole-state Use rebuilds on any version bump", func(t *testing.T) {
		session := beginFrame(Env{})
		defer endFrame()
		got := store.Use()
		if got.Count != 4 {
			t.Fatalf("Use() = %+v, want Count 4", got)
		}
		store.Update(func(s *state) { s.Name = "again" })
		if !session.needsFrame() {
			t.Fatal("whole-state Use must rebuild on any change")
		}
	})

	t.Run("reads outside a frame return values without recording", func(t *testing.T) {
		// No frame is open here.
		if got := Use(store, func(s *state) string { return s.Name }); got != "again" {
			t.Fatalf("Use outside frame = %q, want again", got)
		}
		if got := store.Use().Count; got != 4 {
			t.Fatalf("Use() outside frame Count = %d, want 4", got)
		}
	})
}

func TestStoreUseEqual(t *testing.T) {
	type state struct{ Items []int }
	store := NewStore(state{Items: []int{1, 2, 3}})

	t.Run("custom equality suppresses rebuilds", func(t *testing.T) {
		session := beginFrame(Env{})
		defer endFrame()
		got := UseEqual(store,
			func(s *state) int { return len(s.Items) },
			func(a, b int) bool { return a == b })
		if got != 3 {
			t.Fatalf("UseEqual = %d, want 3", got)
		}
		store.Update(func(s *state) { s.Items = []int{9, 9, 9} })
		if session.needsFrame() {
			t.Fatal("needsFrame() = true when the selected length is equal, want false")
		}
		store.Update(func(s *state) { s.Items = append(s.Items, 4) })
		if !session.needsFrame() {
			t.Fatal("needsFrame() = false after the selected length changed, want true")
		}
	})

	t.Run("set to an equal value still bumps the version", func(t *testing.T) {
		before := store.Version()
		store.Set(state{Items: []int{1}})
		if store.Version() != before+1 {
			t.Fatalf("Version() = %d, want %d", store.Version(), before+1)
		}
	})
}

func TestStoreWakeBinding(t *testing.T) {
	t.Run("Use binds the wake so Set wakes the loop", func(t *testing.T) {
		store := NewStore(0)
		var wakes atomic.Int32
		session := beginFrame(Env{})
		session.wake = &wakeBox{fn: func() { wakes.Add(1) }}
		_ = store.Use()
		endFrame()

		store.Set(1)
		if got := wakes.Load(); got != 1 {
			t.Fatalf("wakes after Set = %d, want 1", got)
		}
		store.Update(func(v *int) { *v++ })
		if got := wakes.Load(); got != 2 {
			t.Fatalf("wakes after Update = %d, want 2", got)
		}
	})

	t.Run("selector Use also binds the wake", func(t *testing.T) {
		store := NewStore(0)
		var wakes atomic.Int32
		session := beginFrame(Env{})
		session.wake = &wakeBox{fn: func() { wakes.Add(1) }}
		_ = Use(store, func(v *int) int { return *v })
		endFrame()

		store.Set(1)
		if got := wakes.Load(); got != 1 {
			t.Fatalf("wakes = %d, want 1", got)
		}
	})

	t.Run("Get does not bind a wake", func(t *testing.T) {
		store := NewStore(0)
		var wakes atomic.Int32
		session := beginFrame(Env{})
		session.wake = &wakeBox{fn: func() { wakes.Add(1) }}
		_ = store.Get()
		endFrame()

		store.Set(1)
		if got := wakes.Load(); got != 0 {
			t.Fatalf("wakes = %d, want 0; Get must not bind", got)
		}
	})
}
