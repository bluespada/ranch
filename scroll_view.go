package ranch

import "github.com/bluespada/ranch/pkg/element"

// ScrollView shows one window of a child. Wheel, scrollbar clicks, and drags
// are handled by the engine. Offset, when set, is read and written by the
// engine so applications can observe or reset the scroll position.
type ScrollView struct {
	// Style is the layout and scrolling behavior of the view.
	Style ScrollStyle
	// Offset is the current scroll position. A nil store leaves the offset
	// engine-owned and retained across re-renders by painted node path.
	Offset *Store[int]
	// Child is the content, clipped to the viewport. A child implementing
	// Virtual is virtualized automatically.
	Child Element
}

// Measure implements Element.
func (s ScrollView) Measure(c Constraints) Size {
	return s.element().Measure(c)
}

// Paint implements Element. It attaches Offset for the engine to read and write.
func (s ScrollView) Paint(p *Painter) {
	view := s.element()
	if s.Offset != nil {
		view.Store = s
	}
	view.Paint(p)
}

// element converts the wrapper into the shared element implementation.
func (s ScrollView) element() element.ScrollView {
	return element.ScrollView{Style: s.Style, Child: s.Child}
}

// ScrollOffsetValue reports the store's value.
func (s ScrollView) ScrollOffsetValue() int { return s.Offset.Get() }

// ScrollOffsetSet writes the store's value. The next paint clamps it to content.
func (s ScrollView) ScrollOffsetSet(offset int) { s.Offset.Set(offset) }

// HasScrollOffsetStore reports whether the view has an application-owned offset.
func (s ScrollView) HasScrollOffsetStore() bool { return s.Offset != nil }

// ContentExtent reports the child's extent along the scroll axis.
func (s ScrollView) ContentExtent(width int, env Env) int {
	return s.element().ContentExtent(width, env)
}

// ScrollExtent reports the content extent and viewport for scrollbar mapping.
func (s ScrollView) ScrollExtent(size Size, env Env) (int, int) {
	return s.element().ScrollExtent(size, env)
}

// ScrollBarDrag implements element.ScrollBarDraggable for the root wrapper.
func (s ScrollView) ScrollBarDrag(local Point, rect Rect, env Env, path []int) (func(Point) ScrollCommand, ScrollCommand, bool) {
	return s.element().ScrollBarDrag(local, rect, env, path)
}

// ScrollViewMarker implements element.Scrollable for the root wrapper.
func (s ScrollView) ScrollViewMarker() {}
