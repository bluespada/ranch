package sheep

import (
	"sync"
	"sync/atomic"
)

// Pool is a fixed set of worker goroutines owned by one engine. Parallel runs
// a batch over the workers without spawning goroutines or allocating per call.
// A batch is serialized against other batches on the same pool.
type Pool struct {
	workers int

	runMu sync.Mutex

	mu         sync.Mutex
	start      *sync.Cond
	done       *sync.Cond
	generation uint64
	total      int
	next       atomic.Int64
	fn         func(int)
	finished   int
	closed     bool

	wg sync.WaitGroup
}

// NewPool starts workers goroutines. A non-positive worker count becomes 1.
func NewPool(workers int) *Pool {
	if workers < 1 {
		workers = 1
	}
	p := &Pool{workers: workers}
	p.start = sync.NewCond(&p.mu)
	p.done = sync.NewCond(&p.mu)
	p.wg.Add(workers)
	for i := 0; i < workers; i++ {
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
	p.runMu.Lock()
	defer p.runMu.Unlock()

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		for i := 0; i < n; i++ {
			fn(i)
		}
		return
	}
	p.total = n
	p.fn = fn
	p.next.Store(0)
	p.finished = 0
	p.generation++
	p.start.Broadcast()
	for p.finished < p.workers {
		p.done.Wait()
	}
	p.mu.Unlock()
}

// Workers reports the number of worker goroutines in the pool.
func (p *Pool) Workers() int { return p.workers }

// Close stops the workers and waits for them to exit.
func (p *Pool) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	p.start.Broadcast()
	p.mu.Unlock()
	p.wg.Wait()
}

func (p *Pool) work() {
	defer p.wg.Done()
	var seen uint64
	for {
		p.mu.Lock()
		for !p.closed && p.generation == seen {
			p.start.Wait()
		}
		if p.closed {
			p.mu.Unlock()
			return
		}
		seen = p.generation
		fn := p.fn
		total := p.total
		p.mu.Unlock()

		for {
			index := int(p.next.Add(1) - 1)
			if index >= total {
				break
			}
			fn(index)
		}

		p.mu.Lock()
		p.finished++
		if p.finished == p.workers {
			p.done.Signal()
		}
		p.mu.Unlock()
	}
}
