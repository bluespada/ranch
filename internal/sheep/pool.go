package sheep

import (
	"sync"
	"sync/atomic"
)

// Pool is a fixed set of worker goroutines owned by one engine. Parallel runs
// a batch over the workers without spawning goroutines or allocating per call.
// The caller takes part; helpers and caller park on channels when idle.
type Pool struct {
	workers int
	// helpers is the number of worker goroutines: the caller is the last
	// worker of every batch.
	helpers int

	run    chan struct{} // capacity 1, serializes batches
	wake   chan struct{} // one token per helper per batch
	done   chan struct{} // one fence signal per batch
	stop   chan struct{} // closed by Close
	closed atomic.Bool

	fn        func(int)
	total     int
	next      atomic.Int64
	remaining atomic.Int64
	exited    sync.WaitGroup
}

// NewPool starts helper goroutines. A non-positive worker count becomes 1.
func NewPool(workers int) *Pool {
	if workers < 1 {
		workers = 1
	}
	helpers := workers - 1
	p := &Pool{
		workers: workers,
		helpers: helpers,
		run:     make(chan struct{}, 1),
		wake:    make(chan struct{}, helpers),
		done:    make(chan struct{}, 1),
		stop:    make(chan struct{}),
	}
	p.exited.Add(helpers)
	for i := 0; i < helpers; i++ {
		go p.work()
	}
	return p
}

// Parallel calls fn(i) for every i in [0, n). Tasks may run concurrently and
// in any order; each index runs exactly once. Calling Parallel after Close
// runs the batch serially.
func (p *Pool) Parallel(n int, fn func(int)) {
	if n <= 0 || fn == nil {
		return
	}
	if p.workers == 1 {
		for i := 0; i < n; i++ {
			fn(i)
		}
		return
	}
	p.run <- struct{}{}
	defer func() { <-p.run }()

	if p.closed.Load() {
		for i := 0; i < n; i++ {
			fn(i)
		}
		return
	}
	p.fn = fn
	p.total = n
	p.next.Store(0)
	p.remaining.Store(int64(p.helpers))
	// One token wakes the parked helpers. A helper that has not parked yet
	// sees the stored tokens, so no wake is lost.
	for i := 0; i < p.helpers; i++ {
		p.wake <- struct{}{}
	}
	p.claim(fn, n)
	if p.helpers > 0 {
		<-p.done
	}
}

// claim runs fn for every index the caller claims from the shared counter, so
// the caller is one of the batch's workers. Work is claimed in chunks to cut
// atomic contention on large batches.
func (p *Pool) claim(fn func(int), total int) {
	chunk := max(total/p.workers, 1)
	for {
		base := int(p.next.Add(int64(chunk)) - int64(chunk))
		if base >= total {
			return
		}
		end := min(base+chunk, total)
		for i := base; i < end; i++ {
			fn(i)
		}
	}
}

// Workers reports the number of worker slots, including the caller.
func (p *Pool) Workers() int { return p.workers }

// Close stops the helper goroutines and waits for them to exit.
func (p *Pool) Close() {
	p.run <- struct{}{}
	defer func() { <-p.run }()
	if p.closed.Swap(true) {
		return
	}
	close(p.stop)
	p.exited.Wait()
}

func (p *Pool) work() {
	defer p.exited.Done()
	for {
		select {
		case <-p.stop:
			return
		case <-p.wake:
			if p.closed.Load() {
				return
			}
			p.claim(p.fn, p.total)
			if p.remaining.Add(-1) == 0 {
				p.done <- struct{}{}
			}
		}
	}
}
