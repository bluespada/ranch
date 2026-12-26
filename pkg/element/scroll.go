package element

import (
	"math"
	"sort"
	"time"

	"github.com/bluespada/ranch/pkg/style"
)

// ScrollPhysics selects how a ScrollView treats an offset outside its content.
type ScrollPhysics uint8

// Scroll physics values. ScrollClamping is the zero value.
const (
	// ScrollClamping clamps the offset to the content, so the view stops at the
	// first and last row.
	ScrollClamping ScrollPhysics = iota
	// ScrollBounce lets the offset pass the ends by up to one viewport, which is
	// what a spring animation overshoots into.
	ScrollBounce
	// ScrollNever pins the offset to zero and draws the content from the top.
	ScrollNever
)

// ScrollBarStyle selects the scrollbar a ScrollView draws in its last column.
type ScrollBarStyle uint8

// Scrollbar styles. ScrollBarNone is the zero value and draws no bar.
const (
	// ScrollBarNone draws no scrollbar.
	ScrollBarNone ScrollBarStyle = iota
	// ScrollBarThin draws a one-column bar with a proportional thumb.
	ScrollBarThin
	// ScrollBarBox draws a proportional thumb on a shaded track.
	ScrollBarBox
	// ScrollBarRail draws a two-column tick rail: an up and a down chevron
	// around one tick per page, with the active page highlighted. It suits a
	// timeline over history where ticks read as sequence, not proportion.
	ScrollBarRail
)

// ScrollBarMetrics is the state a custom scrollbar draws from.
type ScrollBarMetrics struct {
	// ViewportHeight is the rows of the viewport, the height of the bar.
	ViewportHeight int
	// ContentHeight is the full height of the child.
	ContentHeight int
	// Offset is the content row hidden above the viewport.
	Offset int
	// MaxOffset is the largest offset the content allows.
	MaxOffset int
}

// ScrollBarCustom draws a scrollbar with an application callback. Set Paint and
// place the value in ScrollStyle.ScrollBarCustom; it takes over from
// ScrollStyle.ScrollBar when Paint is not nil.
type ScrollBarCustom struct {
	// Width is the columns the bar reserves on the right edge. Zero or negative
	// reserves one column.
	Width int
	// Paint draws the bar. p is the ScrollView painter, so coordinates are the
	// view's own: rect is where the bar sits inside the view and metrics describe
	// the scroll state. The content is clipped to the columns left of rect.
	Paint func(p *Painter, rect Rect, metrics ScrollBarMetrics)
}

// width reports the columns the custom bar reserves.
func (c ScrollBarCustom) width() int { return max(c.Width, 1) }

// ScrollStyle is the layout and scrolling behavior of a ScrollView.
type ScrollStyle struct {
	// Width fixes the viewport width. Zero takes the parent width, or the child
	// width when the parent does not limit it.
	Width int
	// Height fixes the viewport height. Zero fills the height the parent allows,
	// or the child height when the parent does not limit it.
	Height int
	// ShrinkWrap makes the viewport take the child height instead of filling the
	// parent height, up to the height the parent allows.
	ShrinkWrap bool
	// Physics clamps or lets the offset overshoot. Zero clamps.
	Physics ScrollPhysics
	// ScrollBar draws a scrollbar in the last column when the content is taller
	// than the viewport. Zero draws nothing.
	ScrollBar ScrollBarStyle
	// ScrollBarColor colors the thumb. The default draws it reversed.
	ScrollBarColor style.Color
	// ScrollBarTrackColor colors the track. The default draws it dim.
	ScrollBarTrackColor style.Color
	// ScrollBarCustom draws the bar with an application callback instead of the
	// built-in style. When Paint is set it wins over ScrollBar.
	ScrollBarCustom ScrollBarCustom
	// Axis selects the axis the view scrolls along. Zero scrolls vertically;
	// horizontal scrolling follows the same protocol on the width extent.
	Axis ScrollAxis
	// HideAfter hides the bar after this much time without wheel, click, or drag
	// activity. Zero keeps the bar visible. The engine owns the timer.
	HideAfter time.Duration
}

// hidden reports whether the bar is hidden at now after the last activity.
func (s ScrollStyle) hidden(now, activity time.Time) bool {
	return s.HideAfter > 0 && !activity.IsZero() && !now.Before(activity.Add(s.HideAfter))
}

// ScrollView shows one window of a child. Wheel, scrollbar clicks, and drags
// are handled by the engine. A child implementing Virtual is virtualized
// automatically; other children are measured at full extent.
type ScrollView struct {
	// Style is the layout and scrolling behavior of the view.
	Style ScrollStyle
	// Child is the content, clipped to the viewport.
	Child Element
	// Store supplies an application-owned offset when set.
	Store ScrollOffsetStore
}

// ScrollOffsetValue reports the application-owned offset, or zero when the
// view has no store. It lets the engine write wheel and bar offsets back to
// the store the application supplied.
func (s ScrollView) ScrollOffsetValue() int {
	if s.Store == nil {
		return 0
	}
	return s.Store.ScrollOffsetValue()
}

// ScrollOffsetSet writes the offset to the application-owned store when the
// view has one. With no store the engine keeps the offset by painted path.
func (s ScrollView) ScrollOffsetSet(offset int) {
	if s.Store != nil {
		s.Store.ScrollOffsetSet(offset)
	}
}

// HasScrollOffsetStore reports whether the offset is application-owned.
func (s ScrollView) HasScrollOffsetStore() bool { return s.Store != nil }

// now reports the current time for the hide timer.
func (s ScrollView) now(p *Painter) time.Time { return nowFor(p) }

// offset reports the current engine-owned offset for p, clamped to physics.
func (s ScrollView) offset(p *Painter, viewport, maxOffset int) int {
	offset := ScrollOffsetAt(p)
	switch s.Style.Physics {
	case ScrollNever:
		return 0
	case ScrollBounce:
		return min(max(offset, -viewport), maxOffset+viewport)
	default:
		return min(max(offset, 0), maxOffset)
	}
}

// ScrollExtent reports the content extent and viewport for scrollbar mapping.
func (s ScrollView) ScrollExtent(size Size, env Env) (int, int) {
	return s.contentExtent(size.Width, env), s.ViewportSize(size)
}

// ContentExtent reports the full extent of the child along the scroll axis.
func (s ScrollView) ContentExtent(width int, env Env) int { return s.contentExtent(width, env) }

// ViewportSize reports the viewport extent of the view for one node rect.
func (s ScrollView) ViewportSize(size Size) int {
	if s.Style.Axis == AxisHorizontal {
		return size.Width
	}
	return size.Height
}

// contentExtent reports the full extent of the child along the scroll axis.
func (s ScrollView) contentExtent(width int, env Env) int {
	if s.Child == nil {
		return 0
	}
	if virtual, ok := s.Child.(Virtual); ok {
		if cached, ok := s.Child.(interface{ Extent() int }); ok && s.Style.Axis != AxisHorizontal {
			return cached.Extent()
		}
		if offsets := s.cachedVirtualOffsets(virtual, width, env); offsets != nil {
			return offsets[virtual.ItemCount()]
		}
		return virtualExtent(virtual, width, env, s.Style.Axis)
	}
	if s.Style.Axis == AxisHorizontal {
		return s.Child.Measure(Constraints{MaxWidth: 0, Env: env}).Width
	}
	return s.Child.Measure(Constraints{MaxWidth: width, Env: env}).Height
}

// virtualExtent sums known item extents and measures items with unknown extent.
func virtualExtent(virtual Virtual, width int, env Env, axis ScrollAxis) int {
	count := virtual.ItemCount()
	extent := 0
	for i := 0; i < count; i++ {
		if known := virtual.ItemExtent(i); known > 0 {
			extent += known
			continue
		}
		if item := virtual.Item(i); item != nil {
			size := item.Measure(Constraints{MaxWidth: width, Env: env})
			if axis == AxisHorizontal {
				extent += size.Width
			} else {
				extent += size.Height
			}
		}
	}
	return extent
}

// Measure implements Element. A virtual child supplies its extent without a
// full measure of every item.
func (s ScrollView) Measure(c Constraints) Size {
	availableWidth := c.MaxWidth
	if s.Style.Width > 0 && (availableWidth <= 0 || s.Style.Width < availableWidth) {
		availableWidth = s.Style.Width
	}
	extent := s.contentExtent(availableWidth, c.Env)
	width := availableWidth
	if s.Style.Width > 0 {
		width = s.Style.Width
	} else if width <= 0 {
		width = 0
	}
	if c.MaxWidth > 0 {
		width = min(width, c.MaxWidth)
	}
	height := extent
	if s.Style.Axis == AxisHorizontal {
		height = 0
		if s.Style.Height > 0 {
			height = s.Style.Height
		} else if c.MaxHeight > 0 && !s.Style.ShrinkWrap {
			height = c.MaxHeight
		}
	} else if !s.Style.ShrinkWrap && c.MaxHeight > 0 {
		height = c.MaxHeight
	}
	if c.MaxHeight > 0 {
		height = min(height, c.MaxHeight)
	}
	if s.Style.Height > 0 {
		height = s.Style.Height
	}
	return Size{Width: max(width, 0), Height: max(height, 0)}
}

// Paint implements Element. It clips the child to the viewport and paints the
// bar. Pointer input is mapped to offsets by the engine.
func (s ScrollView) Paint(p *Painter) {
	SetScrollOffsetStore(p, s.Store)
	size := p.Size()
	if s.Style.Width > 0 {
		size.Width = min(size.Width, s.Style.Width)
	}
	if s.Style.Axis == AxisHorizontal {
		if s.Style.Height > 0 {
			size.Height = min(size.Height, s.Style.Height)
		}
	} else if s.Style.Height > 0 {
		size.Height = min(size.Height, s.Style.Height)
	}
	if s.Child == nil || size.Width <= 0 || size.Height <= 0 {
		return
	}
	viewport := size.Height
	if s.Style.Axis == AxisHorizontal {
		viewport = size.Width
	}
	bar := s.barWidth()
	constraintWidth := size.Width
	if s.Style.Width > 0 && s.Style.Width < constraintWidth {
		constraintWidth = s.Style.Width
	}
	virtual, isVirtual := s.Child.(Virtual)
	var offsets []int
	cache := p.Env().layout
	var count int
	pooledOffsets := false
	if isVirtual && !virtualHasFastPath(virtual, s.Style.Axis) {
		offsets = s.cachedVirtualOffsets(virtual, constraintWidth, p.Env())
		if offsets != nil {
			count = virtual.ItemCount()
		} else if cache != nil {
			count = virtual.ItemCount()
			offsets = takeVirtualOffsets(cache, count+1)
			if offsets != nil {
				offsets = buildVirtualOffsets(virtual, constraintWidth, p.Env(), s.Style.Axis, offsets)
				pooledOffsets = true
			}
		}
	}
	contentExtent := 0
	if offsets != nil {
		contentExtent = max(offsets[count], 1)
	} else {
		contentExtent = max(s.contentExtent(constraintWidth, p.Env()), 1)
	}
	width := size.Width - bar
	if bar > 0 && contentExtent > viewport && width > 0 {
		if offsets != nil {
			if pooledOffsets {
				offsets = buildVirtualOffsets(virtual, width, p.Env(), s.Style.Axis, offsets)
			} else {
				offsets = s.cachedVirtualOffsets(virtual, width, p.Env())
				count = virtual.ItemCount()
			}
			contentExtent = max(offsets[count], 1)
		} else {
			contentExtent = max(s.contentExtent(width, p.Env()), 1)
		}
	} else {
		bar = 0
		width = constraintWidth
	}
	maxOffset := max(contentExtent-viewport, 0)
	if progress, pending := ScrollProgressPending(p); pending {
		SetScrollOffset(p, int(math.Round(progress*float64(maxOffset))))
		ClearScrollProgress(p)
	}
	offset := s.offset(p, viewport, maxOffset)
	if offset != ScrollOffsetAt(p) {
		SetScrollOffset(p, offset)
	}
	if isVirtual {
		if offsets != nil {
			s.paintVirtualOffsets(p, virtual, offsets, width, offset, viewport)
		} else {
			s.paintVirtual(p, virtual, width, offset, viewport)
		}
	} else {
		s.paintChild(p, width, contentExtent, offset, viewport)
	}
	if pooledOffsets {
		putVirtualOffsets(cache, offsets)
	}
	if bar > 0 {
		now := s.now(p)
		activity := ScrollActivityAt(p)
		if !s.Style.hidden(now, activity) {
			rect := Rect{X: size.Width - bar, Y: 0, Width: bar, Height: size.Height}
			s.paintScrollBar(p, rect, ScrollBarMetrics{
				ViewportHeight: viewport, ContentHeight: contentExtent,
				Offset: offset, MaxOffset: maxOffset,
			})
			if s.Style.HideAfter > 0 && !activity.IsZero() {
				RequestFrameAt(p, activity.Add(s.Style.HideAfter))
			}
		}
	}
}

// paintChild lays the full child out and clips it to the viewport window.
func (s ScrollView) paintChild(p *Painter, width, extent, offset, viewport int) {
	clipWidth := min(width, viewport)
	if s.Style.Axis == AxisHorizontal {
		clipWidth = viewport - (p.Size().Width - width)
		p.ChildClipped(s.Child, Rect{
			X: -offset, Y: 0, Width: extent, Height: p.Size().Height,
		}, Rect{Width: clipWidth, Height: p.Size().Height})
		return
	}
	p.ChildClipped(s.Child, Rect{
		X: 0, Y: -offset, Width: width, Height: extent,
	}, Rect{Width: width, Height: viewport})
}

// virtualOffset is an optional Virtual extension that reports where item i
// starts along the scroll axis. A list with cheap item offsets lets a
// ScrollView seek to a deep offset instead of walking every earlier item.
type virtualOffset interface {
	ItemOffset(i int) int
}

// virtualHasFastPath reports whether a Virtual can skip the measured prefix
// offset scratch: either it caches its total extent or it can seek by index.
func virtualHasFastPath(virtual Virtual, axis ScrollAxis) bool {
	if _, ok := virtual.(interface{ Extent() int }); ok && axis != AxisHorizontal {
		return true
	}
	_, ok := virtual.(virtualOffset)
	return ok
}

// virtualKeyed is implemented by a Virtual whose prefix offsets can be cached
// across frames. The key must stay stable while its item extents do not change
// and differ when its data changes, such as a new row builder closure.
type virtualKeyed interface {
	VirtualCacheKey() uintptr
}

// cachedVirtualOffsets reports the prefix offsets for a keyed Virtual, or nil
// when the child has no stable key.
func (s ScrollView) cachedVirtualOffsets(virtual Virtual, width int, env Env) []int {
	cache := env.layout
	if cache == nil {
		return nil
	}
	keyed, ok := virtual.(virtualKeyed)
	if !ok {
		return nil
	}
	key := keyed.VirtualCacheKey()
	if key == 0 {
		return nil
	}
	count := virtual.ItemCount()
	return cache.virtualOffsets(key, virtual, count, width, s.Style.Axis, func(offsets []int) []int {
		return buildVirtualOffsets(virtual, width, env, s.Style.Axis, offsets)
	})
}

// buildVirtualOffsets fills offsets with the prefix extent of every item,
// measuring only items whose ItemExtent is unknown.
func buildVirtualOffsets(virtual Virtual, width int, env Env, axis ScrollAxis, offsets []int) []int {
	count := virtual.ItemCount()
	offsets[0] = 0
	for i := 0; i < count; i++ {
		extent := virtual.ItemExtent(i)
		if extent <= 0 {
			if item := virtual.Item(i); item != nil {
				size := item.Measure(Constraints{MaxWidth: width, Env: env})
				if axis == AxisHorizontal {
					extent = size.Width
				} else {
					extent = size.Height
				}
			}
		}
		if extent < 0 {
			extent = 0
		}
		offsets[i+1] = offsets[i] + extent
	}
	return offsets
}

// paintVirtualOffsets paints the items intersecting the viewport using the
// measured prefix offsets, so a dynamic list seeks without walking and
// measuring every earlier item during paint.
func (s ScrollView) paintVirtualOffsets(p *Painter, virtual Virtual, offsets []int, width, offset, viewport int) {
	count := len(offsets) - 1
	start := sort.Search(count, func(i int) bool {
		return offsets[i+1] >= offset
	})
	for i := start; i < count; i++ {
		cursor := offsets[i]
		extent := offsets[i+1] - cursor
		if cursor+extent >= offset && cursor < offset+viewport {
			if item := virtual.Item(i); item != nil {
				s.paintVirtualItem(p, item, cursor-offset, extent, width, viewport)
			}
		}
		if offsets[i+1] >= offset+viewport {
			break
		}
	}
}

// paintVirtual paints only items intersecting the viewport, plus one item of
// overscan on each side.
func (s ScrollView) paintVirtual(p *Painter, virtual Virtual, width, offset, viewport int) {
	count := virtual.ItemCount()
	start, cursor := 0, 0
	if lookup, ok := virtual.(virtualOffset); ok {
		first, found := seekVirtualItem(virtual, lookup, count, offset)
		if found {
			start = first
			if start < count {
				cursor = lookup.ItemOffset(start)
			}
		}
	}
	for i := start; i < count; i++ {
		extent := virtual.ItemExtent(i)
		var item Element
		if extent <= 0 {
			item = virtual.Item(i)
			if item != nil {
				size := item.Measure(Constraints{MaxWidth: width, Env: p.Env()})
				if s.Style.Axis == AxisHorizontal {
					extent = size.Width
				} else {
					extent = size.Height
				}
			}
		}
		if extent < 0 {
			extent = 0
		}
		if cursor+extent >= offset && cursor < offset+viewport {
			if item == nil {
				item = virtual.Item(i)
			}
			if item != nil {
				s.paintVirtualItem(p, item, cursor-offset, extent, width, viewport)
			}
		}
		cursor += extent
		if cursor >= offset+viewport {
			break
		}
	}
}

// seekVirtualItem binary-searches for the first item that meets offset. It
// reports false when an item has no known positive extent, which makes the
// prefix offsets unavailable.
func seekVirtualItem(virtual Virtual, lookup virtualOffset, count, offset int) (int, bool) {
	lo, hi := 0, count
	for lo < hi {
		mid := lo + (hi-lo)/2
		extent := virtual.ItemExtent(mid)
		if extent <= 0 {
			return 0, false
		}
		if lookup.ItemOffset(mid)+extent < offset {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo, true
}

// paintVirtualItem paints one visible item at its position in the window.
func (s ScrollView) paintVirtualItem(p *Painter, item Element, position, extent, width, viewport int) {
	clipWidth := min(width, viewport)
	if s.Style.Axis == AxisHorizontal {
		clipWidth = viewport - (p.Size().Width - width)
		p.ChildClipped(item, Rect{
			X: position, Y: 0, Width: extent, Height: p.Size().Height,
		}, Rect{Width: clipWidth, Height: p.Size().Height})
		return
	}
	p.ChildClipped(item, Rect{
		X: 0, Y: position, Width: width, Height: extent,
	}, Rect{Width: width, Height: viewport})
}

// barWidth reports the columns the configured scrollbar reserves, or zero when
// no bar is configured.
func (s ScrollView) barWidth() int {
	if s.Style.ScrollBarCustom.Paint != nil {
		return s.Style.ScrollBarCustom.width()
	}
	switch s.Style.ScrollBar {
	case ScrollBarNone:
		return 0
	case ScrollBarRail:
		return 2
	default:
		return 1
	}
}

// paintScrollBar draws the configured bar into rect. A custom bar owns the
// drawing; otherwise the built-in style draws into rect's last column or, for
// the rail, across all of rect.
func (s ScrollView) paintScrollBar(p *Painter, rect Rect, metrics ScrollBarMetrics) {
	if custom := s.Style.ScrollBarCustom; custom.Paint != nil {
		custom.Paint(p, rect, metrics)
		return
	}
	track := style.Style{Fg: s.Style.ScrollBarTrackColor}
	if s.Style.ScrollBarTrackColor == style.Default {
		track.Attrs = style.Dim
	}
	thumb := style.Style{Fg: s.Style.ScrollBarColor}
	if s.Style.ScrollBarColor == style.Default {
		thumb.Attrs = style.Reverse
	}
	if s.Style.ScrollBar == ScrollBarRail {
		s.paintRail(p, rect, metrics, track, thumb)
		return
	}
	start, length, trackRune, thumbRune := s.scrollBarGeometry(rect.Height, metrics.ContentHeight, metrics.Offset)
	for y := 0; y < rect.Height; y++ {
		if y >= start && y < start+length {
			p.Set(rect.X, y, thumbRune, thumb)
			continue
		}
		p.Set(rect.X, y, trackRune, track)
	}
}

// scrollBarGeometry reports the first row and the number of rows of the thumb
// along a track of trackLen rows, plus the track and thumb glyphs.
func (s ScrollView) scrollBarGeometry(trackLen, contentHeight, offset int) (start, length int, trackRune, thumbRune rune) {
	length = int(math.Round(float64(trackLen) * float64(trackLen) / float64(contentHeight)))
	length = min(max(length, 1), trackLen)
	switch s.Style.ScrollBar {
	case ScrollBarBox:
		trackRune, thumbRune = '░', '█'
	default:
		trackRune, thumbRune = '│', '┃'
	}
	maxOffset := max(contentHeight-trackLen, 0)
	if maxOffset == 0 {
		return 0, length, trackRune, thumbRune
	}
	if travel := trackLen - length; travel > 0 {
		start = int(math.Round(float64(offset) / float64(maxOffset) * float64(travel)))
	}
	return start, length, trackRune, thumbRune
}

// railLayout reports where the parts of a tick rail sit in a viewport.
type railLayout struct {
	pages  int
	active int
	start  int
	count  int
	top    int
	ticksY int
	downY  int
}

// layoutRail reports the rail layout, or ok false when the viewport is too
// short for a chevron, at least one tick, and a chevron.
func (s ScrollView) layoutRail(height, contentHeight, offset int) (railLayout, bool) {
	maxTicks := height - 2
	if maxTicks < 1 {
		return railLayout{}, false
	}
	pages := max((contentHeight+max(height, 1)-1)/max(height, 1), 1)
	active := min(max(offset/max(height, 1), 0), pages-1)
	start, count := 0, min(pages, maxTicks)
	if pages > maxTicks {
		start = (active / maxTicks) * maxTicks
		count = min(maxTicks, pages-start)
	}
	top := (height - (count + 2)) / 2
	ticksY := top + 1
	return railLayout{
		pages: pages, active: active, start: start, count: count,
		top: top, ticksY: ticksY, downY: ticksY + count,
	}, true
}

// paintRail draws the tick rail into rect.
func (s ScrollView) paintRail(p *Painter, rect Rect, metrics ScrollBarMetrics, track, thumb style.Style) {
	rail, ok := s.layoutRail(rect.Height, metrics.ContentHeight, metrics.Offset)
	if !ok {
		return
	}
	lastX := rect.X + rect.Width - 1
	chevronStyle := style.Style{Fg: s.Style.ScrollBarTrackColor}
	up := chevronStyle
	if rail.start == 0 {
		up.Attrs |= style.Dim
	}
	down := chevronStyle
	if rail.start+rail.count >= rail.pages {
		down.Attrs |= style.Dim
	}
	p.Set(lastX, rail.top, '▴', up)
	p.Set(lastX, rail.downY, '▾', down)
	for i := 0; i < rail.count; i++ {
		y := rail.ticksY + i
		if rail.start+i == rail.active {
			p.Text(rect.X, y, "━━", thumb)
			continue
		}
		p.Set(rect.X, y, ' ', track)
		p.Set(lastX, y, '─', track)
	}
}

// clampFraction reports f clamped to the unit interval.
func clampFraction(f float64) float64 { return min(max(f, 0), 1) }
