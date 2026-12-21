package sheep

import (
	"sync/atomic"
	"testing"
)

func TestPoolShouldRunEveryIndexExactlyOnce(t *testing.T) {
	pool := NewPool(4)
	defer pool.Close()

	var sum atomic.Int64
	pool.Parallel(100, func(index int) {
		sum.Add(int64(index + 1))
	})

	if got := sum.Load(); got != 5050 {
		t.Fatalf("sum = %d, want 5050", got)
	}
}

func TestPoolShouldDoNothingWhenTaskCountIsZero(t *testing.T) {
	pool := NewPool(4)
	defer pool.Close()

	var runs atomic.Int64
	pool.Parallel(0, func(int) {
		runs.Add(1)
	})

	if got := runs.Load(); got != 0 {
		t.Fatalf("runs = %d, want 0", got)
	}
}

func TestPoolShouldRunSeriallyWhenBuiltWithOneWorker(t *testing.T) {
	pool := NewPool(1)
	defer pool.Close()

	var sum atomic.Int64
	pool.Parallel(10, func(index int) {
		sum.Add(int64(index + 1))
	})

	if got := sum.Load(); got != 55 {
		t.Fatalf("sum = %d, want 55", got)
	}
}

func TestPoolShouldRunSeriallyAfterClose(t *testing.T) {
	pool := NewPool(4)
	pool.Close()

	var sum atomic.Int64
	pool.Parallel(10, func(index int) {
		sum.Add(int64(index + 1))
	})

	if got := sum.Load(); got != 55 {
		t.Fatalf("sum = %d, want 55", got)
	}
}

func TestPoolShouldNotAllocatePerBatch(t *testing.T) {
	pool := NewPool(4)
	defer pool.Close()
	nop := func(int) {}

	allocs := testing.AllocsPerRun(100, func() {
		pool.Parallel(16, nop)
	})

	if allocs != 0 {
		t.Fatalf("Parallel() allocated %v times, want 0", allocs)
	}
}
