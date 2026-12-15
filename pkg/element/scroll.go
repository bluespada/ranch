package element

import (
	"math"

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
func (c ScrollBarCustom) width() int {
	return max(c.Width, 1)
}

// ScrollStyle is the layout and scrolling behavior of a ScrollView.
type ScrollStyle struct {
	// Width fixes the viewport width. Zero takes the parent width, or the child
	// width when the parent does not limit it.
	Width int
	// Height fixes the viewport height. Zero fills the height the parent allows,
	// or the child height when the parent does not limit it.
	Height int
	// ShrinkWrap makes the viewport take the child height instead of filling the
	// parent height, up to the height the parent allows. It is the inline case: a
	// block that grows with its content and never taller than the screen.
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

// ScrollView shows one window of a taller child. The application owns Offset, as
// it owns Input.Value: render ScrollView with the offset from state, and move that
// state from OnScroll or key handlers.
//
// The whole child is laid out, and the painter clips it to the viewport. Only
// the part intersecting the viewport is painted, so content outside the window
// appears through the cell diff as it scrolls in without being repainted while
// hidden.
type ScrollView struct {
	// Style is the layout and scrolling behavior of the view.
	Style ScrollStyle
	// Offset is the number of content rows hidden above the viewport. Positive
	// scrolls down into the content.
	Offset int
	// Child is the content, measured at its full height and clipped to the view.
	Child Element
	// OnScroll runs when the pointer wheel scrolls the view. delta is the number of
	// rows to add to Offset, positive to scroll down. The application clamps and
	// stores the new offset; it decides whether the scroll is animated.
	OnScroll func(delta int)
	// OnScrollTo runs when the pointer clicks or drags the scrollbar column.
	// fraction is the position along the track, 0 at the top and 1 at the
	// bottom; the application maps it to an offset and stores it. A nil handler
	// draws the bar without handling pointer input.
	OnScrollTo func(fraction float64)
	// HideScrollBar hides the bar without changing the content width. The
	// columns stay reserved so the content does not reflow when the bar appears
	// and disappears. Clicks and drags on the hidden bar do nothing. It is the
	// hook for an application-owned auto-hide timer.
	HideScrollBar bool
}

// Measure implements Element. The child is measured at its full height so the
// viewport height and the offset range follow the content.
func (s ScrollView) Measure(c Constraints) Size {
	availableWidth := c.MaxWidth
	if s.Style.Width > 0 && (availableWidth <= 0 || s.Style.Width < availableWidth) {
		availableWidth = s.Style.Width
	}
	var child Size
	if s.Child != nil {
		child = s.Child.Measure(Constraints{MaxWidth: availableWidth, Env: c.Env})
	}
	width := availableWidth
	if s.Style.Width > 0 {
		width = s.Style.Width
	} else if width <= 0 {
		width = child.Width
	}
	if c.MaxWidth > 0 {
		width = min(width, c.MaxWidth)
	}
	height := child.Height
	if s.Style.Height > 0 {
		height = s.Style.Height
	} else if !s.Style.ShrinkWrap && c.MaxHeight > 0 {
		height = c.MaxHeight
	}
	if c.MaxHeight > 0 {
		height = min(height, c.MaxHeight)
	}
	return Size{Width: max(width, 0), Height: max(height, 0)}
}

// Paint implements Element. It lays the child out at its full height, moves it up
// by the resolved offset, and clips the painted cells to the viewport.
func (s ScrollView) Paint(p *Painter) {
	size := p.Size()
	if s.Child == nil || size.Width <= 0 || size.Height <= 0 {
		return
	}
	width := size.Width
	child := s.Child.Measure(Constraints{MaxWidth: width, Env: p.Env()})
	contentHeight := max(child.Height, 1)
	bar := s.barWidth()
	if bar > 0 && contentHeight > size.Height && size.Width > bar {
		// The bar owns the last columns, so the content wraps narrower.
		width = size.Width - bar
		child = s.Child.Measure(Constraints{MaxWidth: width, Env: p.Env()})
		contentHeight = max(child.Height, 1)
	} else {
		bar = 0
	}
	offset := s.Offset
	maxOffset := max(contentHeight-size.Height, 0)
	switch s.Style.Physics {
	case ScrollNever:
		offset = 0
	case ScrollBounce:
		offset = min(max(offset, -size.Height), maxOffset+size.Height)
	default:
		offset = min(max(offset, 0), maxOffset)
	}
	p.ChildClipped(s.Child, Rect{
		X:      0,
		Y:      -offset,
		Width:  width,
		Height: contentHeight,
	}, Rect{Width: width, Height: size.Height})
	if bar > 0 && !s.HideScrollBar {
		rect := Rect{X: size.Width - bar, Y: 0, Width: bar, Height: size.Height}
		metrics := ScrollBarMetrics{
			ViewportHeight: size.Height,
			ContentHeight:  contentHeight,
			Offset:         offset,
			MaxOffset:      maxOffset,
		}
		s.paintScrollBar(p, rect, metrics)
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
	x := rect.X
	for y := 0; y < rect.Height; y++ {
		if y >= start && y < start+length {
			p.Set(x, y, thumbRune, thumb)
			continue
		}
		p.Set(x, y, trackRune, track)
	}
}

// scrollBarGeometry reports the first row and the number of rows of the thumb
// along a track of trackLen rows, plus the track and thumb glyphs.
func (s ScrollView) scrollBarGeometry(trackLen, contentHeight, offset int) (start, length int, trackRune, thumbRune rune) {
	length = 1
	switch s.Style.ScrollBar {
	case ScrollBarBox:
		trackRune, thumbRune = '░', '█'
	default:
		trackRune, thumbRune = '│', '┃'
	}
	length = int(math.Round(float64(trackLen) * float64(trackLen) / float64(contentHeight)))
	length = min(max(length, 1), trackLen)
	maxOffset := max(contentHeight-trackLen, 0)
	if maxOffset == 0 {
		return 0, length, trackRune, thumbRune
	}
	if travel := trackLen - length; travel > 0 {
		start = int(math.Round(float64(offset) / float64(maxOffset) * float64(travel)))
	}
	return start, length, trackRune, thumbRune
}

// railLayout reports where the parts of a tick rail sit in a viewport of the
// given height. A page is one viewport of content: pages follow content order,
// the active page is the one holding the viewport top, and the window of ticks
// holds a fixed block of pages that slides as the active page crosses a block.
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
		// The window holds a fixed block of pages and slides only when the
		// active page leaves it, so a clicked tick stays under the pointer
		// instead of the rail recentering and moving it away. The last block
		// may be shorter than maxTicks rather than overlap the one before it,
		// which keeps a tick's row the same for every page in its block.
		start = (active / maxTicks) * maxTicks
		count = min(maxTicks, pages-start)
	}
	top := (height - (count + 2)) / 2
	ticksY := top + 1
	return railLayout{
		pages:  pages,
		active: active,
		start:  start,
		count:  count,
		top:    top,
		ticksY: ticksY,
		downY:  ticksY + count,
	}, true
}

// paintRail draws the tick rail: an up chevron, one tick per visible page, and
// a down chevron, centered in rect. The active page draws a double heavy tick,
// an idle page a light tick in the last column, and a chevron dims when there
// is no page past it.
func (s ScrollView) paintRail(p *Painter, rect Rect, metrics ScrollBarMetrics, track, thumb style.Style) {
	rail, ok := s.layoutRail(rect.Height, metrics.ContentHeight, metrics.Offset)
	if !ok {
		return
	}
	lastX := rect.X + rect.Width - 1
	// An enabled chevron uses the track color without the Dim the idle ticks
	// carry, so it reads brighter than a tick while there is a page to move to.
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

// clickAt implements positionClickable. A click in the scrollbar columns maps
// the row to a position along the track and reports it as the fraction of
// maxOffset, so the application's OnScrollTo turns it back into an offset. For
// the rail a chevron is the previous or next page and a tick is its page. A
// click on the content does nothing, so it still reaches a parent handler.
func (s ScrollView) clickAt(x, y int, size Size) func() {
	if s.OnScrollTo == nil || s.Child == nil || s.HideScrollBar || size.Width <= 0 || size.Height <= 0 || y < 0 || y >= size.Height {
		return nil
	}
	bar := s.barWidth()
	if bar == 0 || x < size.Width-bar || x >= size.Width {
		return nil
	}
	width := size.Width - bar
	if width <= 0 {
		return nil
	}
	child := s.Child.Measure(Constraints{MaxWidth: width, Env: Env{Terminal: size, Element: size}})
	contentHeight := max(child.Height, 1)
	if contentHeight <= size.Height {
		return nil
	}
	maxOffset := contentHeight - size.Height
	fraction := 0.0
	if s.Style.ScrollBarCustom.Paint == nil && s.Style.ScrollBar == ScrollBarRail {
		target := s.railClickTarget(x, y, size, contentHeight)
		fraction = float64(target) / float64(maxOffset)
	} else if size.Height > 1 {
		fraction = float64(y) / float64(size.Height-1)
	}
	return func() { s.OnScrollTo(clampFraction(fraction)) }
}

// railClickTarget reports the content offset a click at y lands on in the rail.
// A chevron steps one page back or forward; a tick jumps to its page.
func (s ScrollView) railClickTarget(x, y int, size Size, contentHeight int) int {
	offset := min(max(s.Offset, 0), max(contentHeight-size.Height, 0))
	rail, ok := s.layoutRail(size.Height, contentHeight, offset)
	if !ok {
		return 0
	}
	pageHeight := size.Height
	snap := func(first int) int { return min(max(first, 0), rail.pages-1) * pageHeight }
	switch {
	case y == rail.top:
		return snap(rail.active - 1)
	case y == rail.downY:
		return snap(rail.active + 1)
	case y >= rail.ticksY && y < rail.ticksY+rail.count:
		return snap(rail.start + (y - rail.ticksY))
	default:
		return 0
	}
}

// clampFraction reports f clamped to the unit interval.
func clampFraction(f float64) float64 {
	return min(max(f, 0), 1)
}
