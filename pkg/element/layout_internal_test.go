package element

import "testing"

func TestLayoutCache(t *testing.T) {
	t.Run("should_return_the_same_wrapped_text_for_the_same_width", func(t *testing.T) {
		cache := NewLayoutCache()
		first := wrapLayout(cache, "hello world", 7)
		second := wrapLayout(cache, "hello world", 7)

		if len(second.lines) != 2 || second.lines[0] != "hello" || second.lines[1] != "world" {
			t.Fatalf("wrapLayout() = %q, want [hello world]", second.lines)
		}
		if len(cache.shard().wraps) != 1 {
			t.Fatalf("cache entries = %d, want 1", len(cache.shard().wraps))
		}
		if first.width != second.width {
			t.Fatalf("widths = (%d,%d), want equal", first.width, second.width)
		}
	})

	t.Run("should_keep_separate_entries_for_different_widths", func(t *testing.T) {
		cache := NewLayoutCache()
		wrapLayout(cache, "hello world", 7)
		wrapLayout(cache, "hello world", 20)

		if len(cache.shard().wraps) != 2 {
			t.Fatalf("cache entries = %d, want 2", len(cache.shard().wraps))
		}
	})

	t.Run("should_attach_the_cache_to_an_env", func(t *testing.T) {
		cache := NewLayoutCache()
		env := WithLayoutCache(Env{}, cache)

		if env.layout != cache {
			t.Fatal("WithLayoutCache() did not install the cache")
		}
	})
}
