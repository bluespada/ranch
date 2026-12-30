package sheep

import (
	"sync"
	"testing"
	"unsafe"
)

// Contract for the lock-free Slab: Alloc hands out non-overlapping aligned
// regions, Reset rewinds, Close unmaps and makes later Alloc return
// ErrSlabFull. Several goroutines may Alloc at once: the CAS claim must never
// hand two of them overlapping memory.
func TestSlabConcurrentAlloc(t *testing.T) {
	t.Run("should_not_overlap_when_two_goroutines_allocate_at_once", func(t *testing.T) {
		slab, err := NewSlab(1 << 20)
		if err != nil {
			t.Fatalf("NewSlab() error = %v", err)
		}
		defer func() { _ = slab.Close() }()
		const workers = 2
		const per = 1000
		got := make([][per]uintptr, workers)
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				for i := 0; i < per; i++ {
					buf, allocErr := slab.Alloc(8)
					if allocErr != nil {
						t.Errorf("Alloc() error = %v, want nil", allocErr)
						return
					}
					got[w][i] = uintptr(uintptr(unsafe.Pointer(&buf[0])))
				}
			}(w)
		}
		wg.Wait()
		seen := make(map[uintptr]bool, workers*per)
		for w := 0; w < workers; w++ {
			for i := 0; i < per; i++ {
				if seen[got[w][i]] {
					t.Fatal("Alloc() handed two goroutines the same region")
				}
				seen[got[w][i]] = true
			}
		}
	})

	t.Run("should_return_err_slab_full_after_close", func(t *testing.T) {
		slab, err := NewSlab(16)
		if err != nil {
			t.Fatalf("NewSlab() error = %v", err)
		}

		closeErr := slab.Close()
		_, allocErr := slab.Alloc(1)

		if closeErr != nil {
			t.Fatalf("Close() error = %v, want nil", closeErr)
		}
		if allocErr != ErrSlabFull {
			t.Fatalf("Alloc() after Close error = %v, want ErrSlabFull", allocErr)
		}
	})
}
