package element

import (
	"strings"
	"testing"
	"unsafe"
)

// Tier: critical. A reused Builder must never resurrect a previous tree's
// text or custom element after Reset, and a rebuilt tree must measure and
// paint its own content exactly.

func TestBuilderArenaReset(t *testing.T) {
	t.Run("should_not_resurrect_text_after_reset_and_rebuild", func(t *testing.T) {
		b := NewBuilder(4)
		b.AddText(BuilderTextConfig{Text: "old-token"})
		b.Reset()
		b.AddText(BuilderTextConfig{Text: "new"})

		if got := b.Root().Measure(Constraints{MaxWidth: 120}); got.Width != 3 || got.Height != 1 {
			t.Fatalf("size = %+v, want {3 1}", got)
		}
	})

	t.Run("should_not_resurrect_custom_after_reset", func(t *testing.T) {
		b := NewBuilder(4)
		b.AddCustom(Text{Child: "custom-old-token"})
		b.Reset()
		root := b.Root()
		if root != nil {
			t.Fatalf("Root() after Reset = %v, want nil", root)
		}
	})

	t.Run("should_keep_node_under_256_bytes", func(t *testing.T) {
		if got := unsafe.Sizeof(BuilderNode{}); got >= 256 {
			t.Fatalf("sizeof(BuilderNode) = %d, want < 256", got)
		}
	})

	t.Run("should_reuse_capacity_without_growth_on_rebuild", func(t *testing.T) {
		b := NewBuilder(64)
		for cycle := 0; cycle < 3; cycle++ {
			b.Reset()
			b.OpenBox(BoxStyle{Flex: StyleFlexCol})
			for i := 0; i < 40; i++ {
				b.AddText(BuilderTextConfig{Text: "row"})
			}
			b.Close()
			if got := b.Root().Measure(Constraints{MaxWidth: 120}); got.Height != 40 {
				t.Fatalf("cycle %d height = %d, want 40", cycle, got.Height)
			}
		}
		if cap(b.nodes) > 64 {
			t.Fatalf("cap(nodes) = %d, want <= 64 after steady rebuilds", cap(b.nodes))
		}
	})

	t.Run("should_clear_text_cache_on_reset", func(t *testing.T) {
		b := NewBuilder(4)
		id := b.AddText(BuilderTextConfig{Text: strings.Repeat("x", 500)})
		_ = id
		b.Reset()
		b.AddText(BuilderTextConfig{Text: "ab"})
		if got := b.Root().Measure(Constraints{MaxWidth: 120}); got.Width != 2 {
			t.Fatalf("width = %d, want 2 for rebuilt text", got.Width)
		}
	})
}
