package sheep

import (
	"errors"
	"sync/atomic"
)

// ErrSlabFull reports that an allocation exceeded the slab capacity.
var ErrSlabFull = errors.New("sheep: slab full")

const slabAlignment = 8

// Slab is a bump allocator over one anonymous region. Alloc returns zeroed,
// 8-byte aligned memory and never allocates on the Go heap. Reset reuses the
// region for the next frame and zeroes it on the following Alloc.
//
// The slab is lock-free: the region and its capacity live behind one atomic
// pointer that Close swaps to nil, and the bump offset is an atomic counter
// claimed with a CAS. Callers claim and store through the returned slice, so
// Alloc is single-producer in practice; the CAS keeps concurrent Alloc calls
// from ever handing out overlapping regions.
type slabRegion struct {
	mem  []byte
	size int64
}

type Slab struct {
	region atomic.Pointer[slabRegion]
	offset atomic.Int64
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
	s := &Slab{}
	s.region.Store(&slabRegion{mem: mem, size: int64(len(mem))})
	return s, nil
}

// Alloc returns a zeroed slice of n bytes aligned to 8 bytes. It returns
// ErrSlabFull when the region cannot satisfy the request.
func (s *Slab) Alloc(n int) ([]byte, error) {
	if n < 0 {
		return nil, ErrSlabFull
	}
	region := s.region.Load()
	if region == nil {
		return nil, ErrSlabFull
	}
	for {
		offset := s.offset.Load()
		start := alignUp(int(offset), slabAlignment)
		end := start + n
		if end < start || int64(end) > region.size {
			return nil, ErrSlabFull
		}
		if s.offset.CompareAndSwap(offset, int64(end)) {
			out := region.mem[start:end]
			clear(out)
			return out, nil
		}
	}
}

// Reset returns the allocator to the start of the region. Memory is zeroed on
// the next Alloc that covers it.
func (s *Slab) Reset() {
	s.offset.Store(0)
}

// Used reports how many bytes are currently allocated.
func (s *Slab) Used() int {
	return int(s.offset.Load())
}

// Close unmaps the region. Alloc after Close returns ErrSlabFull.
func (s *Slab) Close() error {
	region := s.region.Swap(nil)
	if region == nil {
		return nil
	}
	s.offset.Store(0)
	return unmapRegion(region.mem)
}

func alignUp(v, align int) int {
	return (v + align - 1) &^ (align - 1)
}
