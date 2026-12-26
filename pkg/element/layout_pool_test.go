package element

import "testing"

// TestTakeSizesShouldNotAllocateForLargeBoxes pins the scratch pool contract:
// a box with more than 64 children reuses its measure buffer across frames
// instead of allocating on every measure and paint.
func TestTakeSizesShouldNotAllocateForLargeBoxes(t *testing.T) {
	cache := NewLayoutCache()
	buf := takeSizes(cache, 100)
	if len(buf) != 100 {
		t.Fatalf("len(buf) = %d, want 100", len(buf))
	}
	putSizes(cache, buf)
	cache.mu.Lock()
	grown := cap(cache.sizes[len(cache.sizes)-1])
	cache.mu.Unlock()
	if grown != 100 {
		t.Fatalf("pooled buffer cap = %d, want 100", grown)
	}
	allocs := testing.AllocsPerRun(10, func() {
		buf := takeSizes(cache, 100)
		putSizes(cache, buf)
	})
	if allocs != 0 {
		t.Fatalf("takeSizes(100) allocated %v times, want 0", allocs)
	}
}
