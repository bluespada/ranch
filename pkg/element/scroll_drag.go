package element

// ScrollBarDrag returns the drag and click commands for a bar press. It maps
// the pointer to a fraction of the scroll range using the same extent source as
// paint, and reports false when the bar is absent or hidden.
func (s ScrollView) ScrollBarDrag(local Point, rect Rect, env Env, path []int) (func(Point) ScrollCommand, ScrollCommand, bool) {
	size := rect.Size()
	if s.Child == nil || size.Width <= 0 || size.Height <= 0 || local.Y < 0 || local.Y >= size.Height {
		return nil, ScrollCommand{}, false
	}
	bar := s.barWidth()
	if bar == 0 || local.X < size.Width-bar || local.X >= size.Width {
		return nil, ScrollCommand{}, false
	}
	width := size.Width - bar
	if width <= 0 {
		return nil, ScrollCommand{}, false
	}
	contentHeight, _ := s.ScrollExtent(size, env)
	viewport := s.ViewportSize(size)
	if contentHeight <= viewport {
		return nil, ScrollCommand{}, false
	}
	barSize := size
	barSize.Width = width
	if s.Style.Axis == AxisHorizontal {
		barSize.Height = viewport
	}
	fraction := s.scrollBarFraction(local.Y, barSize, contentHeight)
	command := ScrollCommand{Path: path, Fraction: fraction, UseFraction: true}
	drag := func(pointer Point) ScrollCommand {
		y := min(max(pointer.Y-rect.Y, 0), size.Height-1)
		return ScrollCommand{Path: path, Fraction: s.scrollBarFraction(y, barSize, contentHeight), UseFraction: true}
	}
	return drag, command, true
}

// scrollBarFraction maps a pointer row to a fraction of the scroll range.
func (s ScrollView) scrollBarFraction(y int, size Size, contentHeight int) float64 {
	maxOffset := max(contentHeight-size.Height, 0)
	if maxOffset == 0 {
		return 0
	}
	if s.Style.ScrollBarCustom.Paint == nil && s.Style.ScrollBar == ScrollBarRail {
		offset := 0
		if s.Store != nil {
			offset = s.Store.ScrollOffsetValue()
		}
		rail, ok := s.layoutRail(size.Height, contentHeight, offset)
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
		return clampFraction(float64(page*size.Height) / float64(maxOffset))
	}
	if size.Height > 1 {
		return clampFraction(float64(y) / float64(size.Height-1))
	}
	return 0
}
