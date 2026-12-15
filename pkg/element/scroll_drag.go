package element

// scrollBarDrag implements scrollBarDraggable. It reports a drag closure when
// local lands on the configured scrollbar of a viewport of rect's size, or nil
// when the bar is absent, the content fits, or no OnScrollTo handler is set.
func (s ScrollView) scrollBarDrag(local Point, rect Rect, env Env) func(Point) {
	if s.OnScrollTo == nil || s.Child == nil || s.HideScrollBar {
		return nil
	}
	size := rect.Size()
	if size.Width <= 0 || size.Height <= 0 || local.Y < 0 || local.Y >= size.Height {
		return nil
	}
	bar := s.barWidth()
	if bar == 0 || local.X < size.Width-bar || local.X >= size.Width {
		return nil
	}
	width := size.Width - bar
	if width <= 0 {
		return nil
	}
	child := s.Child.Measure(Constraints{MaxWidth: width, Env: env})
	contentHeight := max(child.Height, 1)
	if contentHeight <= size.Height {
		return nil
	}
	last := s.scrollBarDragFraction(local.Y, size, contentHeight)
	return func(pointer Point) {
		y := pointer.Y - rect.Y
		y = min(max(y, 0), size.Height-1)
		fraction := s.scrollBarDragFraction(y, size, contentHeight)
		if fraction == last {
			return
		}
		last = fraction
		s.OnScrollTo(fraction)
	}
}

// scrollBarDragFraction maps a pointer row to the fraction of the scroll range a
// drag reports. A linear bar follows the row directly; the page rail snaps to
// the page of the nearest chevron or tick.
func (s ScrollView) scrollBarDragFraction(y int, size Size, contentHeight int) float64 {
	maxOffset := max(contentHeight-size.Height, 0)
	if maxOffset == 0 {
		return 0
	}
	if s.Style.ScrollBarCustom.Paint == nil && s.Style.ScrollBar == ScrollBarRail {
		rail, ok := s.layoutRail(size.Height, contentHeight, min(max(s.Offset, 0), maxOffset))
		if !ok {
			return 0
		}
		page := rail.start
		switch {
		case y <= rail.top:
			page = rail.active - 1
		case y >= rail.downY:
			page = rail.active + 1
		case y >= rail.ticksY:
			page = rail.start + (y - rail.ticksY)
		}
		page = min(max(page, 0), max(rail.pages-1, 0))
		fraction := float64(page*size.Height) / float64(maxOffset)
		return clampFraction(fraction)
	}
	if size.Height > 1 {
		return float64(y) / float64(size.Height-1)
	}
	return 0
}
