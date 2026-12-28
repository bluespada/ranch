package sheep

import (
	"sync/atomic"
)

// Pool is a fixed set of worker goroutines owned by one engine. Parallel runs
// a batch over the workers without spawning goroutines or allocating per call.
// A batch is serialized against other batches on the same pool.
//
// The caller takes part in the batch and waits on a channel fence, so a waiting
// Parallel burns no CPU. No mutex is used: the run token serializes batches,
// the wake and done channels hand off work, and the batch fields are protected
// by that channel handoff.
type Pool struct {
	workers int
	// helpers is the number of worker goroutines: the caller is the last
	// worker of every batch.
	helpers int

	run    chan struct{} // capacity 1, serializes batches
	wake   chan struct{} // one token per helper per batch
	done   chan struct{} // one ack per helper per batch
	stop   chan struct{} // closed by Close
	closed atomic.Bool

	fn    func(int)
	total int
	next  atomic.Int64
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
		done:    make(chan struct{}, helpers),
		stop:    make(chan struct{}),
	}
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
	for i := 0; i < p.helpers; i++ {
		p.wake <- struct{}{}
	}
	p.claim(fn, n)
	for i := 0; i < p.helpers; i++ {
		<-p.done
	}
}

// claim runs fn for every index the caller claims from the shared counter, so
// the caller is one of the batch's workers.
func (p *Pool) claim(fn func(int), total int) {
	for {
		index := int(p.next.Add(1) - 1)
		if index >= total {
			return
		}
		fn(index)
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
	for i := 0; i < p.helpers; i++ {
		<-p.done
	}
}

func (p *Pool) work() {
	for {
		select {
		case <-p.stop:
			p.done <- struct{}{}
			return
		case <-p.wake:
			if p.closed.Load() {
				p.done <- struct{}{}
				return
			}
			p.claim(p.fn, p.total)
			p.done <- struct{}{}
		}
	}
}
