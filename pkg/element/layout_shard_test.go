package element

import (
	"sync"
	"testing"
)

// Contract for the sharded layout cache: independent pure subtrees are measured
// and painted on the engine's worker pool, so several goroutines call
// wrapLayout on one cache at once. Each goroutine owns its shard, so concurrent
// calls must be race-free without a lock, and every goroutine must see its own
// wrapped result.
func TestLayoutCacheConcurrentUse(t *testing.T) {
	t.Run("should_be_race_free_when_two_goroutines_wrap_at_once", func(t *testing.T) {
		cache := NewLayoutCache()
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := 0; j < 200; j++ {
					wrapped := wrapLayout(cache, "hello world", 7)
					if len(wrapped.lines) != 2 || wrapped.lines[0] != "hello" || wrapped.lines[1] != "world" {
						t.Errorf("wrapLayout() = %q, want [hello world]", wrapped.lines)
						return
					}
				}
			}()
		}
		wg.Wait()
	})

	t.Run("should_keep_each_goroutine_on_its_own_shard", func(t *testing.T) {
		cache := NewLayoutCache()
		mine := cache.shard()
		other := make(chan *layoutShard)
		go func() { other <- cache.shard() }()
		theirs := <-other

		if mine == theirs {
			t.Fatal("shard() returned the same shard for two goroutines, want one per goroutine")
		}
	})

	t.Run("should_give_the_same_shard_on_repeat_calls_from_one_goroutine", func(t *testing.T) {
		cache := NewLayoutCache()

		first := cache.shard()
		second := cache.shard()

		if first != second {
			t.Fatal("shard() returned a different shard for the same goroutine")
		}
	})
}
