package element

import (
	"strings"
	"testing"
)

// Tier: critical. Arena cache must never return another text's layout after
// a reset, and a hit must return the exact carved lines for its key.

func TestWrapArena(t *testing.T) {
	t.Run("should_not_cache_entry_larger_than_arena", func(t *testing.T) {
		cache := NewLayoutCache()
		text := strings.Repeat("x\n", wrapArenaStrings) + "x"

		got := wrapLayout(cache, text, 40)

		shard := cache.shard()
		if len(shard.wrapLines) != 0 {
			t.Fatalf("wrapLines len = %d, want 0 for oversized entry", len(shard.wrapLines))
		}
		if _, ok := shard.wraps[wrapKey{text: text, width: 40}]; ok {
			t.Fatal("oversized entry was cached")
		}
		if len(got.lines) == 0 {
			t.Fatal("wrapLayout returned no lines for oversized text")
		}
	})

	t.Run("should_reset_arena_and_reuse_capacity_when_full", func(t *testing.T) {
		cache := NewLayoutCache()
		const word = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		for i := 0; i < 9000; i++ {
			_ = wrapLayout(cache, word+"-"+itoaCalc(i), 40)
		}
		shard := cache.shard()
		if cap(shard.wrapLines) > wrapArenaStrings+64 {
			t.Fatalf("cap(wrapLines) = %d, want within arena bound", cap(shard.wrapLines))
		}
		if len(shard.wraps) == 0 {
			t.Fatal("wrap index empty after fill loop")
		}
	})

	t.Run("should_return_identical_lines_on_hit", func(t *testing.T) {
		cache := NewLayoutCache()

		first := wrapLayout(cache, "hello world from ranch", 10)
		second := wrapLayout(cache, "hello world from ranch", 10)

		if len(first.lines) != len(second.lines) || first.width != second.width {
			t.Fatalf("hit mismatch: first=%+v second=%+v", first, second)
		}
		for i := range first.lines {
			if first.lines[i] != second.lines[i] {
				t.Fatalf("line %d: hit %q, want %q", i, second.lines[i], first.lines[i])
			}
		}
	})

	t.Run("should_not_return_stale_lines_after_arena_reset", func(t *testing.T) {
		cache := NewLayoutCache()
		before := wrapLayout(cache, "marker text one", 40)
		wantFirst := before.lines[0]

		const word = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		for i := 0; i < 9000; i++ {
			_ = wrapLayout(cache, word+"-"+itoaCalc(i), 40)
		}
		after := wrapLayout(cache, "marker text one", 40)

		if len(after.lines) == 0 || after.lines[0] != wantFirst {
			t.Fatalf("after reset lines = %v, want first %q", after.lines, wantFirst)
		}
	})
}

func TestSpanArena(t *testing.T) {
	t.Run("should_not_cache_entry_larger_than_arena", func(t *testing.T) {
		cache := NewLayoutCache()
		lines := [][]Span{{{Text: strings.Repeat("x", spanArenaBytes+1)}}}

		got, _ := spanLayoutFor(cache, lines, 40, true)

		shard := cache.shard()
		if len(shard.spanValues) != 0 {
			t.Fatalf("spanValues len = %d, want 0 for oversized entry", len(shard.spanValues))
		}
		if len(shard.spans) != 0 {
			t.Fatalf("spans entries = %d, want 0 for oversized entry", len(shard.spans))
		}
		if len(got) == 0 {
			t.Fatal("spanLayoutFor returned no lines for oversized spans")
		}
	})

	t.Run("should_return_identical_span_lines_on_hit", func(t *testing.T) {
		cache := NewLayoutCache()
		lines := [][]Span{{{Text: "hello"}, {Text: "world"}}}

		first, firstWidths := spanLayoutFor(cache, lines, 40, true)
		second, secondWidths := spanLayoutFor(cache, lines, 40, true)

		if len(first) != len(second) || len(firstWidths) != len(secondWidths) {
			t.Fatalf("hit mismatch: first=%v/%v second=%v/%v", first, firstWidths, second, secondWidths)
		}
		for i := range first {
			if len(first[i]) != len(second[i]) {
				t.Fatalf("line %d span count %d, want %d", i, len(second[i]), len(first[i]))
			}
			for j := range first[i] {
				if first[i][j].Text != second[i][j].Text {
					t.Fatalf("line %d span %d text %q, want %q", i, j, second[i][j].Text, first[i][j].Text)
				}
			}
		}
	})

	t.Run("should_keep_arena_bounded_after_many_entries", func(t *testing.T) {
		cache := NewLayoutCache()
		for i := 0; i < 4000; i++ {
			lines := [][]Span{{{Text: "span text number " + itoaCalc(i)}}}
			_, _ = spanLayoutFor(cache, lines, 40, true)
		}
		shard := cache.shard()
		if cap(shard.spanValues) > spanArenaBytes/40+128 {
			t.Fatalf("cap(spanValues) = %d, want within arena bound", cap(shard.spanValues))
		}
		if len(shard.spanValues) == 0 {
			t.Fatal("span arena empty after fill loop")
		}
	})
}

func itoaCalc(i int) string {
	if i == 0 {
		return "0"
	}
	var b [12]byte
	pos := len(b)
	for i > 0 {
		pos--
		b[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(b[pos:])
}
