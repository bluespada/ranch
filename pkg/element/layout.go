package element

import (
	"math"
	"sync/atomic"

	"github.com/bluespada/ranch/internal/goid"
)

// currentGoroutine identifies the calling goroutine so each worker claims its
// own layout shard.
func currentGoroutine() uintptr { return goid.Current() }

// layoutShard is the per-goroutine part of the layout cache: its own maps and
// scratch pools. Only the goroutine named by owner touches them, so the shard
// needs no lock.
type layoutShard struct {
	owner        atomic.Uintptr
	wraps        map[wrapKey]wrapRange
	wrapLines    []string
	spans        map[spanLayoutKey]spanLayout
	spanSources  [][]Span
	spanSourceIx []Span
	spanValues   []Span
	spanLines    [][]Span
	spanWidths   []int
	sizes        [][]Size
	placements   [][]boxPlacement
	offsets      [][]int
	virtual      map[virtualCacheKey]virtualCacheEntry
	virtualBytes int
}

const layoutShardCount = 16

// LayoutCache reuses wrapped text across Measure and Paint. One cache belongs
// to one runtime. Independent pure subtrees are measured and painted on the
// engine's worker pool, so each goroutine claims its own shard and mutates only
// that one: no lock is used.
type LayoutCache struct {
	shards [layoutShardCount]layoutShard
	pool   atomic.Pointer[workerPoolBox]
}

type workerPoolBox struct {
	pool WorkerPool
}

func NewLayoutCache() *LayoutCache {
	cache := &LayoutCache{}
	for i := range cache.shards {
		s := &cache.shards[i]
		s.wraps = make(map[wrapKey]wrapRange)
		s.spans = make(map[spanLayoutKey]spanLayout)
		s.virtual = make(map[virtualCacheKey]virtualCacheEntry)
	}
	return cache
}

// shard returns the layout shard owned by the calling goroutine. A goroutine
// claims a free shard on its first use by storing itself into the atomic owner
// slot; a shard owned by another goroutine is skipped. When every shard is
// taken (more than layoutShardCount goroutines using one cache at once), the
// caller gets a fresh unshared shard so it never touches another's maps.
func (c *LayoutCache) shard() *layoutShard {
	if c == nil {
		return nil
	}
	id := currentGoroutine()
	for i := range c.shards {
		s := &c.shards[i]
		if s.owner.Load() == id {
			return s
		}
	}
	for i := range c.shards {
		s := &c.shards[i]
		if s.owner.Load() == 0 && s.owner.CompareAndSwap(0, id) {
			return s
		}
	}
	return newLayoutShard()
}

func newLayoutShard() *layoutShard {
	s := &layoutShard{}
	s.wraps = make(map[wrapKey]wrapRange)
	s.spans = make(map[spanLayoutKey]spanLayout)
	s.virtual = make(map[virtualCacheKey]virtualCacheEntry)
	return s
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
	s := cache.shard()
	if len(s.sizes) > 0 {
		last := len(s.sizes) - 1
		buf := s.sizes[last]
		s.sizes = s.sizes[:last]
		if cap(buf) >= n {
			return buf[:n]
		}
		s.sizes = append(s.sizes, buf[:0])
		return make([]Size, max(n, maxPooledSizesDefaultCap))[:n]
	}
	return make([]Size, max(n, maxPooledSizesDefaultCap))[:n]
}

func putSizes(cache *LayoutCache, buf []Size) {
	if cache == nil || cap(buf) == 0 || cap(buf) > maxPooledSizes {
		return
	}
	s := cache.shard()
	s.sizes = append(s.sizes, buf[:0])
}

func takePlacements(cache *LayoutCache, n int) []boxPlacement {
	if cache == nil || n > maxPooledPlacements {
		return make([]boxPlacement, 0, n)
	}
	s := cache.shard()
	if len(s.placements) > 0 {
		last := len(s.placements) - 1
		buf := s.placements[last]
		s.placements = s.placements[:last]
		if cap(buf) >= n {
			return buf[:0]
		}
		s.placements = append(s.placements, buf[:0])
		return make([]boxPlacement, 0, max(n, maxPooledPlacementsDefCap))
	}
	return make([]boxPlacement, 0, max(n, maxPooledPlacementsDefCap))
}

func putPlacements(cache *LayoutCache, buf []boxPlacement) {
	if cache == nil || cap(buf) == 0 || cap(buf) > maxPooledPlacements {
		return
	}
	s := cache.shard()
	s.placements = append(s.placements, buf[:0])
}

const maxPooledOffsets = maxPooledSizeBytes / 8

// takeVirtualOffsets borrows a prefix-offset buffer for n+1 entries.
func takeVirtualOffsets(cache *LayoutCache, n int) []int {
	if cache == nil || n > maxPooledOffsets {
		return nil
	}
	s := cache.shard()
	if len(s.offsets) > 0 {
		last := len(s.offsets) - 1
		buf := s.offsets[last]
		s.offsets = s.offsets[:last]
		if cap(buf) >= n {
			return buf[:n]
		}
		s.offsets = append(s.offsets, buf[:0])
		return make([]int, max(n, maxPooledSizesDefaultCap))[:n]
	}
	return make([]int, max(n, maxPooledSizesDefaultCap))[:n]
}

func putVirtualOffsets(cache *LayoutCache, buf []int) {
	if cache == nil || cap(buf) == 0 || cap(buf) > maxPooledOffsets {
		return
	}
	s := cache.shard()
	s.offsets = append(s.offsets, buf[:0])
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
	s := c.shard()
	ckey := virtualCacheKey{id: key, count: count}
	entry, ok := s.virtual[ckey]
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
	if ok {
		s.virtualBytes -= cap(entry.offsets) * 8
	}
	if len(s.virtual) >= maxVirtualCacheEntries || s.virtualBytes+cap(offsets)*8 > maxVirtualCacheBytes {
		s.virtual = make(map[virtualCacheKey]virtualCacheEntry)
		s.virtualBytes = 0
	}
	s.virtual[ckey] = virtualCacheEntry{hold: hold, width: width, axis: axis, offsets: offsets}
	s.virtualBytes += cap(offsets) * 8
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
	if pool == nil {
		c.pool.Store(nil)
		return
	}
	c.pool.Store(&workerPoolBox{pool: pool})
}

func (c *LayoutCache) workerPool() WorkerPool {
	if c == nil {
		return nil
	}
	if box := c.pool.Load(); box != nil {
		return box.pool
	}
	return nil
}

// Bump arenas, one per shard. A full arena clears its index and rewinds
// length to zero, keeping capacity. The engine drives the reset, so layout
// data does not wait for GC.
const (
	wrapArenaStrings = 16384
	spanArenaSpans   = 8192
	spanArenaLines   = 4096
	spanArenaWidths  = 4096
	spanArenaSources = 4096
)

const wrapArenaBytes = wrapArenaStrings * 16
const spanArenaBytes = spanArenaSpans * 64

type wrapKey struct {
	text  string
	width int
}

type wrappedText struct {
	lines []string
	width int
}

type wrapRange struct {
	start int
	count int
	width int
}

func (s *layoutShard) resetWraps() {
	clear(s.wraps)
	s.wrapLines = s.wrapLines[:0]
}

func (s *layoutShard) resetSpans() {
	clear(s.spans)
	s.spanSources = s.spanSources[:0]
	s.spanSourceIx = s.spanSourceIx[:0]
	s.spanValues = s.spanValues[:0]
	s.spanLines = s.spanLines[:0]
	s.spanWidths = s.spanWidths[:0]
}

// spanLayoutKey identifies one span layout. The hash is verified against the
// cached source before reuse, so a collision only costs a recompute.
type spanLayoutKey struct {
	hash  uint64
	width int
	wrap  bool
}

type spanLayout struct {
	sourceStart int
	sourceCount int
	lineStart   int
	lineCount   int
	widthStart  int
}

func (s *layoutShard) spanSource(e spanLayout) [][]Span {
	return s.spanSources[e.sourceStart : e.sourceStart+e.sourceCount]
}

func (s *layoutShard) spanResult(e spanLayout) [][]Span {
	return s.spanLines[e.lineStart : e.lineStart+e.lineCount]
}

// growArenaTo grows buf to exactly want capacity on first use. Carving checks
// len against the arena constant before appending, so a buffer pre-grown to
// the constant never exceeds it on append.
func growArenaTo[T any](buf []T, want int) []T {
	if cap(buf) >= want {
		return buf
	}
	grown := make([]T, len(buf), want)
	copy(grown, buf)
	return grown
}

func (s *layoutShard) carveSpanEntry(source, out [][]Span, widths []int) spanLayout {
	s.spanSourceIx = growArenaTo(s.spanSourceIx, spanArenaSpans)
	s.spanSources = growArenaTo(s.spanSources, spanArenaSources)
	s.spanValues = growArenaTo(s.spanValues, spanArenaSpans)
	s.spanLines = growArenaTo(s.spanLines, spanArenaLines)
	s.spanWidths = growArenaTo(s.spanWidths, spanArenaWidths)
	sourceStart := len(s.spanSources)
	for _, line := range source {
		ixStart := len(s.spanSourceIx)
		s.spanSourceIx = append(s.spanSourceIx, line...)
		s.spanSources = append(s.spanSources, s.spanSourceIx[ixStart:ixStart+len(line)])
	}
	lineStart := len(s.spanLines)
	for _, line := range out {
		vStart := len(s.spanValues)
		s.spanValues = append(s.spanValues, line...)
		s.spanLines = append(s.spanLines, s.spanValues[vStart:vStart+len(line)])
	}
	widthStart := len(s.spanWidths)
	s.spanWidths = append(s.spanWidths, widths...)
	return spanLayout{sourceStart: sourceStart, sourceCount: len(source), lineStart: lineStart, lineCount: len(out), widthStart: widthStart}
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
	s := cache.shard()
	key := wrapKey{text: text, width: width}
	if rng, ok := s.wraps[key]; ok {
		return wrappedText{lines: s.wrapLines[rng.start : rng.start+rng.count], width: rng.width}
	}
	entry := computeWrap(text, width)
	if len(entry.lines) > wrapArenaStrings {
		return entry
	}
	if len(s.wrapLines)+len(entry.lines) > wrapArenaStrings {
		s.resetWraps()
	}
	if cap(s.wrapLines) < wrapArenaStrings {
		grown := make([]string, len(s.wrapLines), wrapArenaStrings)
		copy(grown, s.wrapLines)
		s.wrapLines = grown
	}
	start := len(s.wrapLines)
	s.wrapLines = append(s.wrapLines, entry.lines...)
	s.wraps[key] = wrapRange{start: start, count: len(entry.lines), width: entry.width}
	return wrappedText{lines: s.wrapLines[start : start+len(entry.lines)], width: entry.width}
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
	s := cache.shard()
	key := spanLayoutKey{hash: spansHash(lines), width: width, wrap: wrap}
	if entry, ok := s.spans[key]; ok && sameSpanLines(s.spanSource(entry), lines) {
		return s.spanResult(entry), s.spanWidths[entry.widthStart : entry.widthStart+entry.lineCount]
	}
	out := computeSpanLines(lines, width, wrap)
	widths := make([]int, len(out))
	totalSpans := 0
	for i, line := range out {
		widths[i] = spansLineWidth(line)
		totalSpans += len(line)
	}
	sourceSpans := 0
	for _, line := range lines {
		sourceSpans += len(line)
	}
	if len(out) > spanArenaLines || totalSpans > spanArenaSpans || len(lines) > spanArenaSources || sourceSpans > spanArenaSpans {
		return out, widths
	}
	if len(s.spanValues)+totalSpans > spanArenaSpans || len(s.spanLines)+len(out) > spanArenaLines || len(s.spanWidths)+len(widths) > spanArenaWidths || len(s.spanSources)+len(lines) > spanArenaSources || len(s.spanSourceIx)+sourceSpans > spanArenaSpans {
		s.resetSpans()
	}
	entry := s.carveSpanEntry(lines, out, widths)
	s.spans[key] = entry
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
