package ranch

import (
	"errors"
	"testing"

	"github.com/bluespada/ranch/internal/engine"
)

func TestNewStore(t *testing.T) {
	t.Run("should_reject_an_empty_key", func(t *testing.T) {
		_, err := NewStore("", 1)

		if !errors.Is(err, ErrEmptyStoreKey) {
			t.Fatalf("NewStore error = %v, want ErrEmptyStoreKey", err)
		}
	})

	t.Run("should_reject_creation_during_render", func(t *testing.T) {
		beginFrame(Env{})
		defer endFrame()

		_, err := NewStore("todos", 1)

		if !errors.Is(err, ErrStoreInRender) {
			t.Fatalf("NewStore error = %v, want ErrStoreInRender", err)
		}
	})

	t.Run("should_return_a_store_with_the_key_and_zero_version", func(t *testing.T) {
		store, err := NewStore("todos", 3)

		if err != nil {
			t.Fatalf("NewStore error = %v, want nil", err)
		}
		if store.Key() != "todos" {
			t.Fatalf("Key() = %q, want %q", store.Key(), "todos")
		}
		if store.Version() != 0 {
			t.Fatalf("Version() = %d, want 0", store.Version())
		}
	})
}

func TestStoreUpdate(t *testing.T) {
	t.Run("should_reject_a_nil_store", func(t *testing.T) {
		var store *Store[int]

		err := store.Update(func(*int) {})

		if !errors.Is(err, ErrNilStore) {
			t.Fatalf("Update error = %v, want ErrNilStore", err)
		}
	})

	t.Run("should_reject_a_nil_mutation", func(t *testing.T) {
		store, _ := NewStore("todos", 1)

		err := store.Update(nil)

		if !errors.Is(err, ErrNilMutation) {
			t.Fatalf("Update error = %v, want ErrNilMutation", err)
		}
	})

	t.Run("should_queue_the_change_and_increment_the_version_on_apply", func(t *testing.T) {
		store, _ := NewStore("todos", 1)
		var wakes int
		store.BindWake(func() { wakes++ })

		err := store.Update(func(value *int) { *value = 7 })

		if err != nil {
			t.Fatalf("Update error = %v, want nil", err)
		}
		if wakes != 1 {
			t.Fatalf("wakes = %d, want 1", wakes)
		}
		if store.value != 1 {
			t.Fatalf("value = %d, want 1 before Apply", store.value)
		}
		if store.Version() != 0 {
			t.Fatalf("Version() = %d, want 0 before Apply", store.Version())
		}

		store.Apply()

		if store.value != 7 {
			t.Fatalf("value = %d, want 7 after Apply", store.value)
		}
		if store.Version() != 1 {
			t.Fatalf("Version() = %d, want 1 after Apply", store.Version())
		}
	})
}

type storeComponent struct {
	StateSet
	got int
}

func (c *storeComponent) Render() Element {
	c.got = UseStore[int]("count")
	return nil
}

func TestRuntimeFrameUsesKeyedStore(t *testing.T) {
	store, err := NewStore("count", 5)
	if err != nil {
		t.Fatalf("NewStore error = %v, want nil", err)
	}
	component := &storeComponent{}
	component.Use(store)
	var runtime Runtime
	builder := runtime.frameOf(component)

	_ = builder(engine.Frame{
		Viewport: Size{Width: 80, Height: 24},
		Rect:     Rect{Width: 80, Height: 24},
	})

	if component.got != 5 {
		t.Fatalf("UseStore() = %d, want 5", component.got)
	}
}

func TestUseStore(t *testing.T) {
	t.Run("should_return_the_value_registered_by_the_component", func(t *testing.T) {
		store, _ := NewStore("todos", 3)
		var set StateSet
		set.Use(store)
		session := beginFrame(Env{}, &set)
		defer endFrame()

		got := UseStore[int]("todos")

		if got != 3 {
			t.Fatalf("UseStore() = %d, want 3", got)
		}
		if len(session.stores) != 1 {
			t.Fatalf("recorded stores = %d, want 1", len(session.stores))
		}
		if session.stores[0].store != store {
			t.Fatalf("recorded store = %v, want the registered store", session.stores[0].store)
		}
		if session.stores[0].version != 0 {
			t.Fatalf("recorded version = %d, want 0", session.stores[0].version)
		}
	})

	t.Run("should_record_the_new_version_after_the_store_changes", func(t *testing.T) {
		store, _ := NewStore("todos", 3)
		var set StateSet
		set.Use(store)
		_ = store.Update(func(value *int) { *value = 8 })
		store.Apply()
		session := beginFrame(Env{}, &set)
		defer endFrame()

		got := UseStore[int]("todos")

		if got != 8 {
			t.Fatalf("UseStore() = %d, want 8", got)
		}
		if session.stores[0].version != 1 {
			t.Fatalf("recorded version = %d, want 1", session.stores[0].version)
		}
	})

	t.Run("should_return_zero_when_the_key_is_not_registered", func(t *testing.T) {
		beginFrame(Env{})
		defer endFrame()

		got := UseStore[int]("missing")

		if got != 0 {
			t.Fatalf("UseStore() = %d, want 0", got)
		}
	})
}
