package ranch

import (
	"sort"
	"sync"
	"unsafe"

	"github.com/bluespada/ranch/pkg/element"
	pkginput "github.com/bluespada/ranch/pkg/input"
)

// listViewKeyHeights holds the viewport height for key handling, which has no
// painter. Paint uses its own rect so views sharing a cursor store stay separate.
var listViewKeyHeights = struct {
	mu sync.Mutex
	m  map[*Store[int]]int
}{m: make(map[*Store[int]]int)}

func setListViewHeight(cursor *Store[int], height int) {
	if cursor == nil {
		return
	}
	listViewKeyHeights.mu.Lock()
	listViewKeyHeights.m[cursor] = height
	listViewKeyHeights.mu.Unlock()
}

func listViewKeyHeight(cursor *Store[int]) int {
	listViewKeyHeights.mu.Lock()
	defer listViewKeyHeights.mu.Unlock()
	return listViewKeyHeights.m[cursor]
}

// DefaultListMaxHeight is the number of rows a ListView keeps by default. A
// longer record drops rows the way Order selects: OrderDesc keeps the newest
// rows (FIFO, the oldest row leaves first), OrderAsc keeps the first rows
// (LIFO, the new row is dropped). It matches a 64K-line terminal scrollback.
const DefaultListMaxHeight = 65536

// Order selects which rows a bounded ListView keeps when Count exceeds the
// limit.
type Order uint8

const (
	// OrderAsc keeps the first rows of the list.
	OrderAsc Order = iota
	// OrderDesc keeps the last rows, so a log or a transcript stays at its
	// newest rows without building the ones that fell out of the window.
	OrderDesc
)

// ListView shows a lazily built list of rows in a scrollable viewport.
type ListView struct {
	// Style is the layout and scrolling behavior of the view.
	Style ScrollStyle
	// Count is the number of rows.
	Count int
	// Row builds one row. It runs only for rows near the visible window.
	Row func(i int) Element
	// RowHeight is a fixed row extent in cells. Zero measures rows lazily.
	RowHeight int
	// Limit bounds the rows built, measured, and painted. Zero uses MaxHeight.
	Limit int
	// MaxHeight bounds the number of rows kept when Limit is zero. Zero uses
	// DefaultListMaxHeight.
	MaxHeight int
	// Order selects which rows the bound keeps when Count exceeds it.
	Order Order
	// Offset is the optional scroll store. A nil store leaves it engine-owned.
	Offset *Store[int]
	// Cursor is the optional selected row index.
	Cursor *Store[int]
	// Focus restricts key handling to frames when it is true.
	Focus *Store[bool]
	// CenterCursor keeps the cursor row centered in the viewport.
	CenterCursor bool
	// OnSelect runs when Enter confirms the cursor row.
	OnSelect func(i int)
}

// listWindow reports the rows this list keeps: the first row index and the
// number of rows. A list longer than Limit (or MaxHeight when Limit is zero)
// drops rows from the end Order selects, so measuring and painting never touch
// them.
func (l ListView) listWindow() (base, count int) {
	if l.Count <= 0 {
		return 0, 0
	}
	limit := l.Limit
	if limit <= 0 {
		limit = l.MaxHeight
	}
	if limit <= 0 {
		limit = DefaultListMaxHeight
	}
	if l.Count <= limit {
		return 0, l.Count
	}
	if l.Order == OrderDesc {
		return l.Count - limit, limit
	}
	return 0, limit
}

// viewportHeight reports the viewport of a list, falling back to the painter's
// height. Painted lists carry their own viewport, so views sharing a cursor
// store cannot overwrite each other's height.
func (l ListView) viewportHeight(p *Painter) int {
	if l.Style.Height > 0 {
		return l.Style.Height
	}
	if p == nil {
		return 0
	}
	return p.Size().Height
}

// Measure implements Element.
func (l ListView) Measure(c Constraints) Size {
	return l.scrollView().Measure(c)
}

// Paint implements Element. It clamps stores and centers the cursor before the
// shared view applies its own scroll physics.
func (l ListView) Paint(p *Painter) {
	l.clamp()
	if l.CenterCursor && l.Cursor != nil {
		viewport := l.viewportHeight(p)
		offset := l.centeredOffset(viewport)
		current := element.ScrollOffsetAt(p)
		if l.Offset != nil {
			current = l.Offset.Get()
		}
		if offset != current {
			if l.Offset != nil {
				l.Offset.Set(offset)
			} else {
				element.SetScrollOffset(p, offset)
			}
		}
	}
	l.scrollView().Paint(p)
}

// Items reports the view's rows to the shared virtualization path.
func (l ListView) Items() Element { return listItems{list: l} }

// ScrollViewMarker marks the list as a scrollable element for wheel routing.
func (l ListView) ScrollViewMarker() {}

// ScrollOffsetValue reports the list's application-owned offset.
func (l ListView) ScrollOffsetValue() int { return l.Offset.Get() }

// ScrollOffsetSet writes the list's application-owned offset.
func (l ListView) ScrollOffsetSet(offset int) { l.Offset.Set(offset) }

// HasScrollOffsetStore reports whether the list has an application-owned offset.
func (l ListView) HasScrollOffsetStore() bool { return l.Offset != nil }

// ScrollExtent reports the content extent and viewport for scrollbar mapping.
func (l ListView) ScrollExtent(size Size, env Env) (int, int) {
	return l.scrollView().ScrollExtent(size, env)
}

// ScrollBarDrag implements element.ScrollBarDraggable for the list.
func (l ListView) ScrollBarDrag(local Point, rect Rect, env Env, path []int) (func(Point) ScrollCommand, ScrollCommand, bool) {
	return l.scrollView().ScrollBarDrag(local, rect, env, path)
}

// OnKey implements element.KeyHandler without a painted rect. It falls back to
// the configured viewport height for page keys.
func (l ListView) OnKey(key pkginput.Key) bool { return l.onKey(key, 0) }

// OnKeyRect implements element.KeyRectHandler. Keys act only when Focus is true,
// or when Focus is nil and this list is the topmost handler the engine reaches.
func (l ListView) OnKeyRect(key pkginput.Key, rect element.Rect) bool {
	return l.onKey(key, rect.Height)
}

func (l ListView) onKey(key pkginput.Key, paintedHeight int) bool {
	base, count := l.listWindow()
	if l.Cursor == nil || count <= 0 {
		return false
	}
	if l.Focus != nil && !l.Focus.Get() {
		return false
	}
	l.clamp()
	next := l.cursorValue()
	viewport := paintedHeight
	if l.Style.Height > 0 {
		viewport = l.Style.Height
	}
	if viewport <= 0 {
		viewport = listViewKeyHeight(l.Cursor)
	}
	page := max(viewport/max(l.RowHeight, 1), 1)
	switch key.Code {
	case pkginput.KeyUp:
		next--
	case pkginput.KeyDown:
		next++
	case pkginput.KeyPgUp:
		next -= page
	case pkginput.KeyPgDown:
		next += page
	case pkginput.KeyHome:
		next = 0
	case pkginput.KeyEnd:
		next = count - 1
	case pkginput.KeyEnter:
		if l.OnSelect != nil {
			l.OnSelect(base + next)
		}
		return true
	default:
		return false
	}
	l.Cursor.Set(min(max(next, 0), count-1))
	return true
}

// clamp bounds the cursor and the optional offset to the current row count.
func (l ListView) clamp() {
	if _, count := l.listWindow(); count <= 0 {
		if l.Cursor != nil && l.Cursor.Get() != 0 {
			l.Cursor.Set(0)
		}
		if l.Offset != nil && l.Offset.Get() != 0 {
			l.Offset.Set(0)
		}
		return
	}
	if l.Cursor == nil {
		return
	}
	cursor := l.cursorValue()
	if l.Cursor.Get() != cursor {
		l.Cursor.Set(cursor)
	}
}

// cursorValue reports the clamped cursor index.
func (l ListView) cursorValue() int {
	_, count := l.listWindow()
	return min(max(l.Cursor.Get(), 0), max(count-1, 0))
}

// centeredOffset reports the offset that centers the cursor row in viewport.
func (l ListView) centeredOffset(viewport int) int {
	_, count := l.listWindow()
	extent := count * max(l.RowHeight, 1)
	offset := l.cursorValue()*max(l.RowHeight, 1) - viewport/2
	return min(max(offset, 0), max(extent-viewport, 0))
}

// scrollView wraps the row source in the shared ScrollView/Virtual core. The
// virtual window belongs to a viewport: the alternate screen always has one,
// and an inline list has one only while pointer events are on so the wheel can
// scroll it. An inline list without the mouse has no viewport: the terminal
// keeps the rows above the screen in its scrollback, so the list lays every row
// out in order instead.
func (l ListView) scrollView() ScrollView {
	items := l.Items()
	if l.RowHeight > 0 {
		items = fixedItems{list: l}
	}
	if !virtualScroll() {
		items = inlineItems{list: l}
	}
	return ScrollView{Style: l.Style, Child: items, Offset: l.Offset}
}

// virtualScroll reports whether a list keeps the virtual window. Outside a run
// it reports true, so a view measured on its own keeps the virtual path.
func virtualScroll() bool {
	r := activeRuntime.Load()
	if r == nil || r.ScreenMode() != InlineRenderer {
		return true
	}
	return r.engine.MouseEnabled()
}

// inlineItems lays every row of the list out in order, like a column. It is
// the ListView's child in an inline list without pointer events, where the
// terminal owns the scrollback and a virtual window with cached offsets would
// leave the rows above the screen stale.
type inlineItems struct {
	list ListView
}

// Measure implements Element. Rows above the inline window are already in the
// terminal's scrollback and their cached extents are reused, so only the rows
// near the window and the rows appended since the last frame are measured.
func (v inlineItems) Measure(c Constraints) Size {
	base, count := v.list.listWindow()
	if count <= 0 {
		return Size{Width: c.MaxWidth}
	}
	if v.list.RowHeight > 0 {
		return Size{Width: c.MaxWidth, Height: count * v.list.RowHeight}
	}
	flush := count
	if _, _, ok := inlineWindow(); ok {
		flush = max(c.Env.Terminal.Height, 1)
	}
	return Size{Width: c.MaxWidth, Height: v.rowExtents(c.MaxWidth, c.Env, base, count, flush).total()}
}

// Paint implements Element. A windowed frame paints only the rows that land in
// the visible block; the rows above it already scrolled into scrollback.
func (v inlineItems) Paint(p *Painter) {
	base, count := v.list.listWindow()
	if count <= 0 {
		return
	}
	width := p.Size().Width
	originY := p.Rect().Y
	top, rows, windowed := inlineWindow()
	from, to := 0, -1
	if windowed {
		from = max(top-originY, 0)
		to = top + rows - originY
		if to <= 0 {
			return
		}
	}
	clip := Rect{Width: width, Height: p.Size().Height}
	if v.list.RowHeight > 0 {
		height := v.list.RowHeight
		lo, hi := 0, count
		if windowed {
			lo = min(max(from/height, 0), count)
			hi = min(max((to+height-1)/height, 0), count)
		}
		for i := lo; i < hi; i++ {
			item := v.list.Row(base + i)
			if item == nil {
				continue
			}
			p.ChildClipped(item, Rect{X: 0, Y: i * height, Width: width, Height: height}, clip)
		}
		return
	}
	flush := count
	if windowed {
		flush = max(rows, 1)
	}
	extents := v.rowExtents(width, p.Env(), base, count, flush)
	lo, hi := 0, count
	if windowed {
		lo = sort.Search(count, func(i int) bool { return extents.offset(base+i+1) > from })
		for hi > lo && extents.offset(base+hi-1) >= to {
			hi--
		}
	}
	for i := lo; i < hi; i++ {
		extent := extents.extent(base + i)
		if extent <= 0 {
			continue
		}
		item := v.list.Row(base + i)
		if item == nil {
			continue
		}
		p.ChildClipped(item, Rect{X: 0, Y: extents.offset(base + i), Width: width, Height: extent}, clip)
	}
}

// inlineWindow reports the frame rows the inline screen currently shows. Rows
// above the window already scrolled into the terminal's scrollback and are
// never painted again, so the list skips building them.
func inlineWindow() (top, height int, ok bool) {
	r := activeRuntime.Load()
	if r == nil || r.engine == nil || r.ScreenMode() != InlineRenderer || r.engine.MouseEnabled() {
		return 0, 0, false
	}
	return r.engine.InlineWindow()
}

// fixedItems reports a fixed row extent directly so a ListView with RowHeight
// does not sum every row to find its scroll extent.
type fixedItems struct {
	list ListView
}

func (v fixedItems) Measure(Constraints) Size { return Size{} }
func (v fixedItems) Paint(*Painter)           {}
func (v fixedItems) ItemCount() int {
	_, count := v.list.listWindow()
	return count
}
func (v fixedItems) Item(i int) Element   { return listItems(v).Item(i) }
func (v fixedItems) ItemExtent(i int) int { return v.list.RowHeight }
func (v fixedItems) Extent() int {
	_, count := v.list.listWindow()
	return count * v.list.RowHeight
}

// ItemOffset implements the element seek hook for fixed-height rows, so a deep
// scroll offset paints the visible window without walking earlier rows.
func (v fixedItems) ItemOffset(i int) int {
	if i < 0 {
		return 0
	}
	return i * max(v.list.RowHeight, 1)
}

// listItems adapts Row and RowHeight to the shared Virtual protocol.
type listItems struct {
	list ListView
}

// Measure implements Element. The shared view measures rows on demand.
func (v listItems) Measure(Constraints) Size { return Size{} }

// Paint implements Element. The shared view paints each visible row itself.
func (v listItems) Paint(*Painter) {}

// ItemCount implements element.Virtual.
func (v listItems) ItemCount() int {
	_, count := v.list.listWindow()
	return count
}

// Item implements element.Virtual. It reports the real row index to Row, so a
// bounded list keeps addressing the full slice it was built from.
func (v listItems) Item(i int) Element {
	base, count := v.list.listWindow()
	if i < 0 || i >= count || v.list.Row == nil {
		return nil
	}
	return v.list.Row(base + i)
}

// ItemExtent implements element.Virtual.
func (v listItems) ItemExtent(i int) int {
	_, count := v.list.listWindow()
	if i < 0 || i >= count {
		return 0
	}
	return max(v.list.RowHeight, 0)
}

// VirtualCacheKey identifies this list's row builder for the layout cache. A
// ListView with a dynamic RowHeight has its extents measured for the whole
// list; keying the cache by the row function value keeps those offsets across
// frames while the cached tree holds the same builder, and a rebuilt list gets
// a fresh closure and therefore a fresh key.
func (v listItems) VirtualCacheKey() uintptr {
	if v.list.Row == nil {
		return 0
	}
	base, count := v.list.listWindow()
	key := *(*uintptr)(unsafe.Pointer(&v.list.Row))
	return key ^ uintptr(base)*0x9e3779b97f4a7c15 ^ uintptr(count)
}
