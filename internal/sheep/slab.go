// Package sheep holds the engine-owned off-heap slab and worker pool used by
// the rendering pipeline. Its hot data is pointer-free and outside the Go
// heap, so the application's garbage collector never scans or counts it.
package sheep

import (
	"errors"
	"sync"
)

// ErrSlabFull reports that an allocation exceeded the slab capacity.
var ErrSlabFull = errors.New("sheep: slab full")

const slabAlignment = 8

// Slab is a bump allocator over one anonymous region. Alloc returns zeroed,
// 8-byte aligned memory and never allocates on the Go heap. Reset reuses the
// region for the next frame and zeroes it on the following Alloc.
type Slab struct {
	mu     sync.Mutex
	mem    []byte
	offset int
	closed bool
}

// NewSlab maps a region of size bytes outside the Go heap.
func NewSlab(size int) (*Slab, error) {
	if size <= 0 {
		size = slabAlignment
	}
	mem, err := mapRegion(size)
	if err != nil {
		return nil, err
	}
	return &Slab{mem: mem}, nil
}

// Alloc returns a zeroed slice of n bytes aligned to 8 bytes. It returns
// ErrSlabFull when the region cannot satisfy the request.
func (s *Slab) Alloc(n int) ([]byte, error) {
	if n < 0 {
		return nil, ErrSlabFull
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrSlabFull
	}
	start := alignUp(s.offset, slabAlignment)
	end := start + n
	if end < start || end > len(s.mem) {
		return nil, ErrSlabFull
	}
	region := s.mem[start:end]
	clear(region)
	s.offset = end
	return region, nil
}

// Reset returns the allocator to the start of the region. Memory is zeroed on
// the next Alloc that covers it.
func (s *Slab) Reset() {
	s.mu.Lock()
	s.offset = 0
	s.mu.Unlock()
}

// Used reports how many bytes are currently allocated.
func (s *Slab) Used() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.offset
}

// Capacity reports the region size in bytes.
func (s *Slab) Capacity() int {
	return len(s.mem)
}

// Close unmaps the region. Alloc after Close returns ErrSlabFull.
func (s *Slab) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	mem := s.mem
	s.mem = nil
	s.offset = 0
	s.mu.Unlock()
	return unmapRegion(mem)
}

func alignUp(v, align int) int {
	return (v + align - 1) &^ (align - 1)
}
