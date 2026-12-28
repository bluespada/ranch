package sheep

import (
	"runtime"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// cpuTime reports the process CPU time (user + sys) consumed so far.
func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		t.Fatalf("Getrusage() error = %v", err)
	}
	return time.Duration(ru.Utime.Sec+ru.Stime.Sec)*time.Second +
		time.Duration(ru.Utime.Usec+ru.Stime.Usec)*time.Microsecond
}

// busy spins doing arithmetic until d has elapsed.
func busy(d time.Duration) {
	deadline := time.Now().Add(d)
	var x uint64 = 1
	for time.Now().Before(deadline) {
		x = x*6364136223846793005 + 1442695040888963407
	}
	sink.Add(int64(x))
}

var sink atomic.Int64

// TestPoolSpinProof measures CPU consumed while Parallel waits on its workers.
// A spin barrier burns a full core during every wait; a fence waits on a
// channel and burns none.
func TestPoolSpinProof(t *testing.T) {
	workers := runtime.GOMAXPROCS(0)
	t.Logf("GOMAXPROCS = %d", workers)

	t.Run("straggler_tail", func(t *testing.T) {
		pool := NewPool(workers)
		defer pool.Close()
		const tail = 100 * time.Millisecond
		fn := func(i int) {
			if i == workers-1 {
				time.Sleep(tail)
				return
			}
			sink.Add(1)
		}
		cpu0 := cpuTime(t)
		start := time.Now()
		pool.Parallel(workers, fn)
		wall := time.Since(start)
		cpu := cpuTime(t) - cpu0
		t.Logf("straggler tail: wall=%v cpu=%v cpu/wall=%.2f", wall, cpu, float64(cpu)/float64(wall))
		if float64(cpu) > float64(wall)*2 {
			t.Errorf("cpu/wall = %.2f, want the caller to wait without burning a core", float64(cpu)/float64(wall))
		}
	})

	t.Run("even_cpu_work", func(t *testing.T) {
		pool := NewPool(workers)
		defer pool.Close()
		n := workers * 4
		work := 10 * time.Millisecond
		fn := func(int) { busy(work) }
		cpu0 := cpuTime(t)
		start := time.Now()
		pool.Parallel(n, fn)
		wall := time.Since(start)
		cpu := cpuTime(t) - cpu0
		t.Logf("even work: wall=%v cpu=%v cpu/wall=%.2f", wall, cpu, float64(cpu)/float64(wall))
		if float64(cpu) > float64(wall)*float64(workers)*1.25 {
			t.Errorf("cpu/wall = %.2f, want at most the worker count %.0f plus slack", float64(cpu)/float64(wall), float64(workers))
		}
	})

	t.Run("small_batches_latency", func(t *testing.T) {
		pool := NewPool(workers)
		defer pool.Close()
		const batches = 200
		const n = 16
		nop := func(int) {}
		cpu0 := cpuTime(t)
		start := time.Now()
		for i := 0; i < batches; i++ {
			pool.Parallel(n, nop)
		}
		wall := time.Since(start)
		cpu := cpuTime(t) - cpu0
		t.Logf("small batches: %d batches wall=%v (%.1f us/batch) cpu=%v cpu/wall=%.2f",
			batches, wall, float64(wall.Microseconds())/batches, cpu, float64(cpu)/float64(wall))
	})
}
