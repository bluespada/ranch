package ranch

import (
	"sync"
	"unsafe"

	"github.com/bluespada/ranch/pkg/element"
)

// inlineExtentCache keeps the measured row extents of an inline list across
// frames. Inline rows above the screen are write-once: the terminal already
// holds them in its scrollback, so a frame only re-measures the rows in the
// visible window and the rows appended since the last frame. The key uses the
// row builder's code pointer, because a rebuilt list carries a fresh Row
// closure on every frame.
type inlineExtentCache struct {
	mu      sync.Mutex
	entries map[inlineExtentKey]*inlineExtents
}

const maxInlineExtentEntries = 8

type inlineExtentKey struct {
	row       uintptr
	width     int
	rowHeight int
	order     Order
	limit     int
	maxHeight int
}

// inlineExtents holds the row extents and prefix offsets of one inline list.
type inlineExtents struct {
	// first is the absolute row index extents[0] belongs to.
	first int
	// extents holds one measured cell extent per cached row.
	extents []int
	// offsets[i] is the offset of extents[i] from the top of the list.
	offsets []int
}

var inlineExtentsOf = inlineExtentCache{entries: make(map[inlineExtentKey]*inlineExtents)}

// resetInlineExtents drops every cached row extent. A revalidate can change the
// height of rows above the visible window, and the cache only re-measures the
// trailing rows of a frame, so the stale extents would paint the reflowed frame
// at the old offsets.
func resetInlineExtents() {
	inlineExtentsOf.mu.Lock()
	clear(inlineExtentsOf.entries)
	inlineExtentsOf.mu.Unlock()
}

// rowCode reports the code pointer of a row builder. It identifies the builder
// across frames, where the closure value itself is newly allocated.
func rowCode(row func(int) Element) uintptr {
	if row == nil {
		return 0
	}
	value := *(*unsafe.Pointer)(unsafe.Pointer(&row))
	if value == nil {
		return 0
	}
	return *(*uintptr)(value)
}

// rowExtents returns the cached extents of an inline list covering rows
// [base, base+count) and re-measures the last flush rows, which are the rows a
// change can still reach.
func (v inlineItems) rowExtents(width int, env element.Env, base, count, flush int) *inlineExtents {
	key := inlineExtentKey{
		row:       rowCode(v.list.Row),
		width:     width,
		rowHeight: v.list.RowHeight,
		order:     v.list.Order,
		limit:     v.list.Limit,
		maxHeight: v.list.MaxHeight,
	}
	cache := &inlineExtentsOf
	cache.mu.Lock()
	defer cache.mu.Unlock()
	entry := cache.entries[key]
	if entry == nil || entry.first > base {
		if entry == nil && len(cache.entries) >= maxInlineExtentEntries {
			clear(cache.entries)
		}
		entry = &inlineExtents{first: base, offsets: []int{0}}
		cache.entries[key] = entry
	}
	entry.dropBefore(base)
	entry.extendTo(v.list, env, width, base+count)
	end := base + count
	start := max(end-flush, 0)
	for i := start; i < end; i++ {
		entry.refresh(v.list, env, width, i)
	}
	return entry
}

// total reports the list extent of every cached row.
func (e *inlineExtents) total() int { return e.offsets[len(e.extents)] }

// offset reports the offset of absolute row i from the top of the list.
func (e *inlineExtents) offset(i int) int { return e.offsets[i-e.first] }

// extent reports the extent of absolute row i.
func (e *inlineExtents) extent(i int) int { return e.extents[i-e.first] }

// measure reports one row's extent, building only that row.
func measureRow(list ListView, env element.Env, width, index int) int {
	if list.Row == nil {
		return 0
	}
	item := list.Row(index)
	if item == nil {
		return 0
	}
	return max(item.Measure(element.Constraints{MaxWidth: width, Env: env}).Height, 0)
}

// dropBefore forgets rows before base, which the list has dropped from its
// window.
func (e *inlineExtents) dropBefore(base int) {
	if base <= e.first {
		return
	}
	drop := base - e.first
	if drop >= len(e.extents) {
		e.first = base
		e.extents = e.extents[:0]
		e.offsets = append(e.offsets[:0], 0)
		return
	}
	copy(e.extents, e.extents[drop:])
	e.extents = e.extents[:len(e.extents)-drop]
	e.first = base
	e.offsets = e.offsets[:len(e.extents)+1]
	e.rebuildOffsets(0)
}

// extendTo measures the rows beyond the cached range up to end and drops the
// cached rows past it.
func (e *inlineExtents) extendTo(list ListView, env element.Env, width, end int) {
	if end < e.first {
		e.first = end
		e.extents = e.extents[:0]
		e.offsets = append(e.offsets[:0], 0)
		return
	}
	if keep := end - e.first; keep < len(e.extents) {
		e.extents = e.extents[:keep]
		e.offsets = e.offsets[:keep+1]
	}
	for i := e.first + len(e.extents); i < end; i++ {
		extent := measureRow(list, env, width, i)
		e.extents = append(e.extents, extent)
		e.offsets = append(e.offsets, e.offsets[len(e.offsets)-1]+extent)
	}
}

// refresh re-measures one cached row, keeping the prefix offsets in step when
// its extent changed.
func (e *inlineExtents) refresh(list ListView, env element.Env, width, index int) {
	if index < e.first || index >= e.first+len(e.extents) {
		return
	}
	at := index - e.first
	extent := measureRow(list, env, width, index)
	if e.extents[at] == extent {
		return
	}
	e.extents[at] = extent
	e.rebuildOffsets(at)
}

// rebuildOffsets recomputes the prefix offsets from row at on.
func (e *inlineExtents) rebuildOffsets(at int) {
	for i := at; i < len(e.extents); i++ {
		e.offsets[i+1] = e.offsets[i] + e.extents[i]
	}
}
