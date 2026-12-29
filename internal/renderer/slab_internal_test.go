package renderer

import (
	"testing"

	"github.com/bluespada/ranch/internal/sheep"
	"github.com/bluespada/ranch/pkg/style"
)

func TestBufferShouldAllocateTrackingFromOffHeapSlabWhenPrepared(t *testing.T) {
	previous := NewBuffer(120, 40)
	next := NewBuffer(120, 40)
	next.Prepare(previous, 120, 40)

	if next.slab == nil {
		t.Fatal("slab = nil, want off-heap tracking storage")
	}
	// 4800 cells -> 75 words of 64 bits, 40 rows -> 1 row-dirty word, and two
	// int arrays of 40 entries (8 bytes each on the test platform).
	const wantUsed = 75*8*2 + 8 + 40*8*2
	if got := next.slab.Used(); got != wantUsed {
		t.Fatalf("slab.Used() = %d, want %d", got, wantUsed)
	}
}

func TestBufferShouldReleaseTrackingSlabWhenResized(t *testing.T) {
	previous := NewBuffer(120, 40)
	next := NewBuffer(120, 40)
	next.Prepare(previous, 120, 40)
	slab := next.slab

	next.Resize(80, 20)

	if next.slab != nil {
		t.Fatal("slab after Resize() = non-nil, want nil")
	}
	if _, err := slab.Alloc(8); err != sheep.ErrSlabFull {
		t.Fatalf("old slab Alloc() error = %v, want ErrSlabFull after unmap", err)
	}
}

func TestBufferShouldResolveEveryRowExtentWhenCacheExtentsRunsParallel(t *testing.T) {
	buffer := NewBuffer(10, 70)
	pool := sheep.NewPool(4)
	defer pool.Close()
	buffer.SetPool(pool)
	buffer.Set(0, 0, 'a', style.Style{})
	buffer.Set(1, 0, 'b', style.Style{})
	buffer.Set(2, 0, 'c', style.Style{})
	buffer.Set(4, 69, 'z', style.Style{})

	extents := buffer.cacheExtents()

	if extents[0] != 3 {
		t.Fatalf("extents[0] = %d, want 3", extents[0])
	}
	if extents[1] != 0 {
		t.Fatalf("extents[1] = %d, want 0", extents[1])
	}
	if extents[69] != 5 {
		t.Fatalf("extents[69] = %d, want 5", extents[69])
	}
}

func TestBufferShouldKeepTrackingDataValidAfterGrowing(t *testing.T) {
	buffer := NewBuffer(4, 2)
	previous := NewBuffer(4, 2)
	buffer.Prepare(previous, 4, 2)
	buffer.Set(3, 1, 'z', style.Style{})
	buffer.FinishFrame(previous)
	before := buffer.Cell(3, 1).Rune

	buffer.Grow(4)

	if got := buffer.Cell(3, 1).Rune; got != before {
		t.Fatalf("cell after Grow() = %q, want %q", got, before)
	}
	if buffer.slab == nil {
		t.Fatal("slab after Grow() = nil, want off-heap tracking storage")
	}
	if !buffer.rowDirty(1) {
		t.Fatal("rowDirty(1) = false, want true after Grow()")
	}
}

func TestBufferCloseShouldReleaseItsOffHeapGrids(t *testing.T) {
	buffer := NewBuffer(8, 4)
	buffer.Prepare(NewBuffer(8, 4), 8, 4)
	cellMem := buffer.cellMem
	tracking := buffer.slab
	if cellMem == nil || tracking == nil {
		t.Fatal("cellMem or slab = nil before Close, want both allocated")
	}

	buffer.Close()

	if buffer.cellMem != nil || buffer.slab != nil {
		t.Fatalf("after Close cellMem = %v slab = %v, want both nil", buffer.cellMem, buffer.slab)
	}
	if _, err := cellMem.Alloc(8); err != sheep.ErrSlabFull {
		t.Fatalf("cellMem Alloc() after Close error = %v, want ErrSlabFull", err)
	}
	if _, err := tracking.Alloc(8); err != sheep.ErrSlabFull {
		t.Fatalf("tracking Alloc() after Close error = %v, want ErrSlabFull", err)
	}
	if got := buffer.Size(); got.Width != 0 || got.Height != 0 {
		t.Fatalf("Size() after Close = %v, want zero", got)
	}
}

func TestBufferTruncateShouldShrinkTheSlabWhenHeightDropsBelowHalf(t *testing.T) {
	buffer := NewBuffer(4, 2)
	buffer.Grow(32)
	if got := buffer.rowCap; got < 32 {
		t.Fatalf("rowCap before Truncate = %d, want at least 32", got)
	}
	old := buffer.cellMem
	buffer.Set(0, 0, 'a', style.Style{})
	buffer.Prepare(nil, 4, 32)
	buffer.Set(0, 0, 'a', style.Style{})

	buffer.Truncate(4)

	if buffer.cellMem == old {
		t.Fatal("cellMem reused after Truncate dropped below half the row capacity, want a smaller slab")
	}
	if got := buffer.rowCap; got != 4 {
		t.Fatalf("rowCap after Truncate = %d, want 4", got)
	}
	if got := buffer.Size(); got.Width != 4 || got.Height != 4 {
		t.Fatalf("Size() after Truncate = %v, want {4 4}", got)
	}
	if got := buffer.Cell(0, 0).Rune; got != 'a' {
		t.Fatalf("Cell(0,0) after Truncate = %q, want 'a'", got)
	}
}

func TestBufferTruncateShouldKeepTheSlabWhenHeightStaysAboveHalf(t *testing.T) {
	buffer := NewBuffer(4, 32)
	buffer.Prepare(nil, 4, 32)
	old := buffer.cellMem

	buffer.Truncate(20)

	if buffer.cellMem != old {
		t.Fatal("cellMem changed on a small Truncate, want the existing slab reused")
	}
}
