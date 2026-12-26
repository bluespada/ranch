package element

import (
	"math"
	"sync"
)

// LayoutCache reuses wrapped text across Measure and Paint. One cache belongs
// to one runtime. Its maps are locked so independent pure subtrees can be
// measured on the engine's worker pool.
type LayoutCache struct {
	mu           sync.Mutex
	wraps        map[wrapKey]wrappedText
	spans        map[spanLayoutKey]spanLayout
	pool         WorkerPool
	sizes        [][]Size
	placements   [][]boxPlacement
	offsets      [][]int
	virtual      map[virtualCacheKey]virtualCacheEntry
	virtualBytes int
}

type virtualCacheKey struct {
	id    uintptr
	count int
}

type virtualCacheEntry struct {
	hold    any
	width   int
	axis    ScrollAxis
	offsets []int
}

// Pooled scratch is bounded by bytes rather than child count, so a large box
// reuses its measure and placement buffers while total retained scratch stays
// within a frame-sized budget.
const (
	maxPooledSizeBytes        = 2 << 20
	maxPooledSizes            = maxPooledSizeBytes / 16
	maxPooledPlacementBytes   = 2 << 20
	maxPooledPlacements       = maxPooledPlacementBytes / 48
	maxPooledSizesDefaultCap  = 64
	maxPooledPlacementsDefCap = 64
)

// takeSizes borrows a reusable measure buffer from the cache so a box measure
// does not allocate on every frame, growing the buffer to the child count.
func takeSizes(cache *LayoutCache, n int) []Size {
	if cache == nil || n > maxPooledSizes {
		return make([]Size, n)
	}
	cache.mu.Lock()
	if len(cache.sizes) > 0 {
		last := len(cache.sizes) - 1
		buf := cache.sizes[last]
		cache.sizes = cache.sizes[:last]
		cache.mu.Unlock()
		if cap(buf) >= n {
			return buf[:n]
		}
		cache.mu.Lock()
		cache.sizes = append(cache.sizes, buf[:0])
		cache.mu.Unlock()
		return make([]Size, max(n, maxPooledSizesDefaultCap))[:n]
	}
	cache.mu.Unlock()
	return make([]Size, max(n, maxPooledSizesDefaultCap))[:n]
}

func putSizes(cache *LayoutCache, buf []Size) {
	if cache == nil || cap(buf) == 0 || cap(buf) > maxPooledSizes {
		return
	}
	cache.mu.Lock()
	cache.sizes = append(cache.sizes, buf[:0])
	cache.mu.Unlock()
}

func takePlacements(cache *LayoutCache, n int) []boxPlacement {
	if cache == nil || n > maxPooledPlacements {
		return make([]boxPlacement, 0, n)
	}
	cache.mu.Lock()
	if len(cache.placements) > 0 {
		last := len(cache.placements) - 1
		buf := cache.placements[last]
		cache.placements = cache.placements[:last]
		cache.mu.Unlock()
		if cap(buf) >= n {
			return buf[:0]
		}
		cache.mu.Lock()
		cache.placements = append(cache.placements, buf[:0])
		cache.mu.Unlock()
		return make([]boxPlacement, 0, max(n, maxPooledPlacementsDefCap))
	}
	cache.mu.Unlock()
	return make([]boxPlacement, 0, max(n, maxPooledPlacementsDefCap))
}

func putPlacements(cache *LayoutCache, buf []boxPlacement) {
	if cache == nil || cap(buf) == 0 || cap(buf) > maxPooledPlacements {
		return
	}
	cache.mu.Lock()
	cache.placements = append(cache.placements, buf[:0])
	cache.mu.Unlock()
}

const maxPooledOffsets = maxPooledSizeBytes / 8

// takeVirtualOffsets borrows a prefix-offset buffer for n+1 entries.
func takeVirtualOffsets(cache *LayoutCache, n int) []int {
	if cache == nil || n > maxPooledOffsets {
		return nil
	}
	cache.mu.Lock()
	if len(cache.offsets) > 0 {
		last := len(cache.offsets) - 1
		buf := cache.offsets[last]
		cache.offsets = cache.offsets[:last]
		cache.mu.Unlock()
		if cap(buf) >= n {
			return buf[:n]
		}
		cache.mu.Lock()
		cache.offsets = append(cache.offsets, buf[:0])
		cache.mu.Unlock()
		return make([]int, max(n, maxPooledSizesDefaultCap))[:n]
	}
	cache.mu.Unlock()
	return make([]int, max(n, maxPooledSizesDefaultCap))[:n]
}

func putVirtualOffsets(cache *LayoutCache, buf []int) {
	if cache == nil || cap(buf) == 0 || cap(buf) > maxPooledOffsets {
		return
	}
	cache.mu.Lock()
	cache.offsets = append(cache.offsets, buf[:0])
	cache.mu.Unlock()
}

// virtualOffsets returns cached prefix offsets for a keyed Virtual, rebuilding
// them with build when the width, axis, count, or cache generation changed.
const (
	maxVirtualCacheEntries = 32
	maxVirtualCacheBytes   = 4 << 20
)

func (c *LayoutCache) virtualOffsets(key uintptr, hold any, count, width int, axis ScrollAxis, build func([]int) []int) []int {
	if c == nil || key == 0 || count < 0 {
		return nil
	}
	ckey := virtualCacheKey{id: key, count: count}
	c.mu.Lock()
	entry, ok := c.virtual[ckey]
	c.mu.Unlock()
	if ok && entry.width == width && entry.axis == axis && len(entry.offsets) == count+1 {
		return entry.offsets
	}
	offsets := entry.offsets
	if !ok || cap(offsets) < count+1 {
		offsets = make([]int, count+1)
	} else {
		offsets = offsets[:count+1]
	}
	offsets = build(offsets)
	c.mu.Lock()
	if ok {
		c.virtualBytes -= cap(entry.offsets) * 8
	}
	if len(c.virtual) >= maxVirtualCacheEntries || c.virtualBytes+cap(offsets)*8 > maxVirtualCacheBytes {
		c.virtual = make(map[virtualCacheKey]virtualCacheEntry)
		c.virtualBytes = 0
	}
	c.virtual[ckey] = virtualCacheEntry{hold: hold, width: width, axis: axis, offsets: offsets}
	c.virtualBytes += cap(offsets) * 8
	c.mu.Unlock()
	return offsets
}

// WorkerPool runs independent layout tasks on the engine's fixed workers.
type WorkerPool interface {
	Workers() int
	Parallel(n int, fn func(int))
}

// SetWorkerPool attaches the pool used by independent pure measures. A nil
// pool keeps measure serial.
func (c *LayoutCache) SetWorkerPool(pool WorkerPool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.pool = pool
	c.mu.Unlock()
}

func (c *LayoutCache) workerPool() WorkerPool {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	pool := c.pool
	c.mu.Unlock()
	return pool
}

const maxLayoutEntries = 4096

type wrapKey struct {
	text  string
	width int
}

type wrappedText struct {
	lines []string
	width int
}

// spanLayoutKey identifies one span layout. The hash is verified against the
// cached source before reuse, so a collision only costs a recompute.
type spanLayoutKey struct {
	hash  uint64
	width int
	wrap  bool
}

type spanLayout struct {
	source [][]Span
	lines  [][]Span
	widths []int
}

// NewLayoutCache returns an empty layout cache.
func NewLayoutCache() *LayoutCache {
	return &LayoutCache{
		wraps:   make(map[wrapKey]wrappedText),
		spans:   make(map[spanLayoutKey]spanLayout),
		virtual: make(map[virtualCacheKey]virtualCacheEntry),
	}
}

// WithLayoutCache returns env with cache attached. A nil cache gets a fresh one,
// so callers that build an Env by hand keep working.
func WithLayoutCache(env Env, cache *LayoutCache) Env {
	if cache == nil {
		cache = NewLayoutCache()
	}
	env.layout = cache
	return env
}

// wrapLayout reports the wrapped lines of text at width. A nil cache falls back
// to WrapText, which keeps direct calls to Text.Measure working outside the
// engine.
func wrapLayout(cache *LayoutCache, text string, width int) wrappedText {
	if cache == nil {
		return computeWrap(text, width)
	}
	key := wrapKey{text: text, width: width}
	cache.mu.Lock()
	entry, ok := cache.wraps[key]
	if !ok && len(cache.wraps) >= maxLayoutEntries {
		clear(cache.wraps)
	}
	cache.mu.Unlock()
	if ok {
		return entry
	}
	entry = computeWrap(text, width)
	cache.mu.Lock()
	cache.wraps[key] = entry
	cache.mu.Unlock()
	return entry
}

func computeWrap(text string, width int) wrappedText {
	lines := WrapText(text, width)
	entry := wrappedText{lines: lines}
	for _, line := range lines {
		if lineWidth := StringWidth(line); lineWidth > entry.width {
			entry.width = lineWidth
		}
	}
	return entry
}

// spanLayoutFor returns the lines and widths of spans at width, using cache when
// it is present. A nil cache computes the layout directly and leaves widths nil
// for the caller to measure.
func spanLayoutFor(cache *LayoutCache, lines [][]Span, width int, wrap bool) ([][]Span, []int) {
	if cache == nil {
		return computeSpanLines(lines, width, wrap), nil
	}
	key := spanLayoutKey{hash: spansHash(lines), width: width, wrap: wrap}
	cache.mu.Lock()
	entry, ok := cache.spans[key]
	hit := ok && sameSpanLines(entry.source, lines)
	if !hit && len(cache.spans) >= maxLayoutEntries {
		clear(cache.spans)
	}
	cache.mu.Unlock()
	if hit {
		return entry.lines, entry.widths
	}
	out := computeSpanLines(lines, width, wrap)
	widths := make([]int, len(out))
	for i, line := range out {
		widths[i] = spansLineWidth(line)
	}
	cache.mu.Lock()
	cache.spans[key] = spanLayout{
		source: copySpanLines(lines),
		lines:  out,
		widths: widths,
	}
	cache.mu.Unlock()
	return out, widths
}

func computeSpanLines(lines [][]Span, width int, wrap bool) [][]Span {
	if wrap {
		if width <= 0 {
			width = math.MaxInt
		}
		return WrapSpans(flattenSpans(lines), width)
	}
	if width <= 0 {
		return lines
	}
	for _, line := range lines {
		if spansLineWidth(line) > width {
			out := make([][]Span, len(lines))
			for i, line := range lines {
				out[i] = clipSpansLine(line, width)
			}
			return out
		}
	}
	return lines
}

func copySpanLines(lines [][]Span) [][]Span {
	out := make([][]Span, len(lines))
	for i, line := range lines {
		out[i] = append([]Span(nil), line...)
	}
	return out
}

func sameSpanLines(a, b [][]Span) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j].Text != b[i][j].Text || a[i][j].Style != b[i][j].Style {
				return false
			}
		}
	}
	return true
}

func spansHash(lines [][]Span) uint64 {
	const offset = 14695981039346656037
	const prime = 1099511628211
	h := uint64(offset)
	mix := func(v uint64) {
		h ^= v
		h *= prime
	}
	for _, line := range lines {
		mix(0xff)
		for _, span := range line {
			mix(uint64(len(span.Text)))
			for i := 0; i < len(span.Text); i++ {
				mix(uint64(span.Text[i]))
			}
			st := span.Style
			mix(uint64(st.Color)<<32 | uint64(st.Background))
			mix(uint64(st.Alignment) | uint64(st.Wrap.Overflow)<<8 | uint64(st.Wrap.MaxLine)<<16)
			var flags uint64
			if st.Wrap.SoftWrap {
				flags |= 1
			}
			if st.Bold {
				flags |= 2
			}
			if st.Dim {
				flags |= 4
			}
			if st.Italic {
				flags |= 8
			}
			if st.Underline {
				flags |= 16
			}
			if st.Blink {
				flags |= 32
			}
			if st.Reverse {
				flags |= 64
			}
			if st.Strike {
				flags |= 128
			}
			if st.Hidden {
				flags |= 256
			}
			if st.Overline {
				flags |= 512
			}
			mix(flags)
			mix(uint64(len(st.Link)))
			for i := 0; i < len(st.Link); i++ {
				mix(uint64(st.Link[i]))
			}
		}
	}
	return h
}
