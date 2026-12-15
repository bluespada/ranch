package ranch

import (
	"sync"
	"testing"
)

type isolatedState struct {
	Tasks []int
}

type localCounterState struct {
	State
	count int
}

func TestStoreIsolation(t *testing.T) {
	t.Run("should_mutate_only_the_updated_store", func(t *testing.T) {
		todos, _ := NewStore("todos", isolatedState{Tasks: []int{1}})
		other, _ := NewStore("other", isolatedState{Tasks: []int{9}})
		var local localCounterState
		local.count = 3

		_ = todos.Update(func(state *isolatedState) {
			state.Tasks = append(state.Tasks, 2)
		})
		todos.Apply()

		if got := len(todos.value.Tasks); got != 2 {
			t.Fatalf("todos tasks = %d, want 2", got)
		}
		if got := other.value.Tasks; len(got) != 1 || got[0] != 9 {
			t.Fatalf("other store = %v, want its own value", got)
		}
		if other.Version() != 0 {
			t.Fatalf("other version = %d, want 0", other.Version())
		}
		if local.count != 3 {
			t.Fatalf("local count = %d, want 3", local.count)
		}
	})

	t.Run("should_keep_each_store_in_its_own_queue", func(t *testing.T) {
		todos, _ := NewStore("todos", 1)
		other, _ := NewStore("other", 2)

		_ = todos.Update(func(value *int) { *value = 10 })
		_ = other.Update(func(value *int) { *value = 20 })

		todos.Apply()

		if todos.value != 10 || todos.Version() != 1 {
			t.Fatalf("todos = %d version %d, want 10 and 1", todos.value, todos.Version())
		}
		if other.value != 2 || other.Version() != 0 {
			t.Fatalf("other = %d version %d, want 2 and 0 before its own Apply", other.value, other.Version())
		}

		other.Apply()

		if other.value != 20 || other.Version() != 1 {
			t.Fatalf("other = %d version %d, want 20 and 1", other.value, other.Version())
		}
		if todos.value != 10 || todos.Version() != 1 {
			t.Fatalf("todos = %d version %d after other Apply, want 10 and 1", todos.value, todos.Version())
		}
	})

	t.Run("should_apply_concurrent_updates_once_without_loss", func(t *testing.T) {
		store, _ := NewStore("count", 0)
		const writers = 100
		var start sync.WaitGroup
		start.Add(1)
		var done sync.WaitGroup
		done.Add(writers)
		for range writers {
			go func() {
				defer done.Done()
				start.Wait()
				_ = store.Update(func(value *int) { *value++ })
			}()
		}
		start.Done()
		done.Wait()

		if store.value != 0 {
			t.Fatalf("value = %d before Apply, want 0", store.value)
		}

		store.Apply()

		if got := store.value; got != writers {
			t.Fatalf("value = %d, want %d", got, writers)
		}
		if got := store.Version(); got != writers {
			t.Fatalf("Version() = %d, want %d", got, writers)
		}
	})
}

func TestStoreVersionFrameSkip(t *testing.T) {
	t.Run("should_draw_when_a_mutation_leaves_the_value_equal", func(t *testing.T) {
		store, _ := NewStore("count", 5)
		var set StateSet
		set.Use(store)
		session := beginFrame(Env{}, &set)
		if got := UseStore[int]("count"); got != 5 {
			t.Fatalf("UseStore() = %d, want 5", got)
		}
		endFrame()

		_ = store.Update(func(value *int) { *value = 5 })
		store.Apply()

		if !session.needsFrame() {
			t.Fatalf("needsFrame() = false, want true because the store version changed")
		}
	})

	t.Run("should_skip_when_the_store_version_is_unchanged", func(t *testing.T) {
		store, _ := NewStore("count", 5)
		var set StateSet
		set.Use(store)
		session := beginFrame(Env{}, &set)
		_ = UseStore[int]("count")
		endFrame()

		if session.needsFrame() {
			t.Fatalf("needsFrame() = true, want false for an unchanged store")
		}
	})
}
