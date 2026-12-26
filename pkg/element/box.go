package element

import "github.com/bluespada/ranch/pkg/style"

// Box groups children, adds padding and an optional border, and stacks its
// children along one axis.
//
// A box measures itself from its children: it asks for the height its content
// needs and never for a height it cannot fill. It does paint the whole rect its
// parent gives it, including padding and border cells.
type Box struct {
	// Children are painted in order, so a later child covers an earlier one
	// where their rects overlap.
	Children []Element
	// Style is the layout and appearance of the box.
	Style BoxStyle
	// OnPress runs when the pointer presses the box.
	OnPress func()
	// OnClick runs when the user clicks the box.
	OnClick func()
	// OnSelect runs when a drag selection ends on this box. It receives the
	// selected text, and the application decides whether to copy it, store it, or
	// ignore it.
	OnSelect func(text string)
	// OnResize runs while the pointer drags an enabled edge of this box. It
	// receives the resolved size of the box. The application owns the size and
	// renders the next frame with it in BoxStyle.Width and BoxStyle.Height.
	OnResize func(size Size)
	// Resize selects which edges the pointer can drag. Zero disables resizing.
	Resize ResizeEdges
	// Draw paints cells inside the box, under its children. Coordinates are local
	// to the box; rect is the area the children occupy.
	Draw func(p *Painter, rect Rect)
}

// chrome reports the cells the box spends on its border and padding.
func (b Box) chrome() (horizontal, vertical int) {
	borderHorizontal, borderVertical := borderChrome(b.Style.Border)
	return b.Style.Padding.Horizontal() + borderHorizontal, b.Style.Padding.Vertical() + borderVertical
}

// Measure implements Element.
func (b Box) Measure(c Constraints) Size {
	row := b.Style.Flex == StyleFlexRow
	chromeWidth, chromeHeight := b.chrome()
	marginWidth, marginHeight := b.Style.Margin.Horizontal(), b.Style.Margin.Vertical()
	outerWidth, outerHeight := c.MaxWidth, c.MaxHeight
	if b.Style.Width > 0 && (outerWidth <= 0 || b.Style.Width+marginWidth < outerWidth) {
		outerWidth = b.Style.Width + marginWidth
	}
	if b.Style.Height > 0 && (outerHeight <= 0 || b.Style.Height+marginHeight < outerHeight) {
		outerHeight = b.Style.Height + marginHeight
	}
	inner := Constraints{MaxWidth: outerWidth, MaxHeight: outerHeight, Env: c.Env}
	if outerWidth > 0 {
		inner.MaxWidth = max(outerWidth-marginWidth-chromeWidth, 1)
	}
	if outerHeight > 0 {
		inner.MaxHeight = max(outerHeight-marginHeight-chromeHeight, 1)
	}
	var width, height int
	main := 0
	if row {
		main = inner.MaxWidth
	} else {
		main = inner.MaxHeight
	}
	if len(b.Children) > 0 {
		sizes := takeSizes(c.Env.layout, len(b.Children))
		defer putSizes(c.Env.layout, sizes)
		measureChildren(b.Children, inner, row, main, b.Style.Gap, sizes)
		for i, childSize := range sizes {
			if i > 0 {
				if row {
					width += max(b.Style.Gap, 0)
				} else {
					height += max(b.Style.Gap, 0)
				}
			}
			if row {
				width += childSize.Width
				height = max(height, childSize.Height)
			} else {
				height += childSize.Height
				width = max(width, childSize.Width)
			}
		}
	}
	size := Size{Width: width + chromeWidth + marginWidth, Height: height + chromeHeight + marginHeight}
	if b.Style.Width > 0 {
		size.Width = b.Style.Width + marginWidth
	}
	if b.Style.Height > 0 {
		size.Height = b.Style.Height + marginHeight
	}
	if c.MaxWidth > 0 {
		size.Width = min(size.Width, c.MaxWidth)
	}
	if c.MaxHeight > 0 {
		size.Height = min(size.Height, c.MaxHeight)
	}
	return size
}

// Paint implements Element.
func (b Box) Paint(p *Painter) {
	size := p.Size()
	if p.clip.Empty() || size.Width <= 0 || size.Height <= 0 {
		return
	}
	margin := b.Style.Margin
	area := Rect{
		X:      margin.Left,
		Y:      margin.Top,
		Width:  size.Width - margin.Horizontal(),
		Height: size.Height - margin.Vertical(),
	}
	if area.Width <= 0 || area.Height <= 0 {
		return
	}
	if !b.Style.fillAppearance().IsDefault() {
		p.Fill(area, ' ', b.Style.fillAppearance())
	}
	// Background fills cells that leave their own background unset.
	if b.Style.Background != style.Default {
		overlay := p.Advanced().Overlay()
		if overlay.Bg == style.Default {
			previous := overlay
			overlay.Bg = b.Style.Background
			p.Advanced().SetOverlay(overlay)
			defer p.Advanced().SetOverlay(previous)
		}
	}
	padding := b.Style.Padding
	inner := Rect{
		X:      area.X + padding.Left,
		Y:      area.Y + padding.Top,
		Width:  area.Width - padding.Horizontal(),
		Height: area.Height - padding.Vertical(),
	}
	top, bottom, left, right := borderSides(b.Style.Border)
	if top || bottom || left || right {
		drawBorder(p, area, b.Style.Border, b.Style.borderAppearance())
	}
	if left {
		inner.X++
		inner.Width--
	}
	if right {
		inner.Width--
	}
	if top {
		inner.Y++
		inner.Height--
	}
	if bottom {
		inner.Height--
	}
	if inner.Width <= 0 || inner.Height <= 0 {
		return
	}
	if b.Draw != nil {
		b.Draw(p, inner)
	}
	row := b.Style.Flex == StyleFlexRow
	mainAvailable, crossAvailable := inner.Height, inner.Width
	if row {
		mainAvailable, crossAvailable = inner.Width, inner.Height
	}
	count := len(b.Children)
	if count == 0 || mainAvailable <= 0 {
		return
	}
	// Reserve nodes only for children that fit the main axis and clip.
	clipExtent := p.clip.Height
	if row {
		clipExtent = p.clip.Width
	}
	p.reserveChildren(min(count, min(mainAvailable, clipExtent)))
	gap := max(b.Style.Gap, 0)
	align := b.Style.Align
	sizes := takeSizes(p.env.layout, count)
	defer putSizes(p.env.layout, sizes)
	measureChildren(b.Children, Constraints{MaxWidth: inner.Width, MaxHeight: inner.Height, Env: p.Env()}, row, mainAvailable, gap, sizes)
	used := 0
	for i := range sizes {
		if i > 0 {
			used += gap
		}
		used += mainSize(row, sizes[i])
	}
	extra := max(mainAvailable-used, 0)
	start, gapExtra := 0, 0
	switch b.Style.Justify {
	case JustifyCenter:
		start = extra / 2
	case JustifyEnd:
		start = extra
	case JustifySpaceBetween:
		if count > 1 {
			gapExtra = extra / (count - 1)
		}
	}
	cursor := start
	reserve := min(count, max(mainAvailable+1, 1))
	placements := takePlacements(p.env.layout, reserve)
	defer putPlacements(p.env.layout, placements)
	clip := p.ClipRect()
	for i, child := range b.Children {
		if i > 0 {
			cursor += gap + gapExtra
		}
		if cursor >= mainAvailable {
			break
		}
		childSize := sizes[i]
		rect := boxChildRect(row, inner, crossAvailable, align, childSize, cursor)
		if row {
			cursor += childSize.Width
		} else {
			cursor += childSize.Height
		}
		absolute := Rect{X: p.Rect().X + rect.X, Y: p.Rect().Y + rect.Y, Width: rect.Width, Height: rect.Height}
		if !absolute.Intersect(clip).Empty() {
			placements = append(placements, boxPlacement{child: child, rect: rect})
		}
		// Children advance along the main axis in order, so once a child starts
		// past the clip end every later child is outside too.
		if row {
			if absolute.X >= clip.X+clip.Width {
				break
			}
		} else if absolute.Y >= clip.Y+clip.Height {
			break
		}
	}
	if pool := p.parallelPaintPool(placements); pool != nil {
		active := make([]boxPlacement, 0, len(placements))
		for i, placement := range placements {
			if coveredByLater(placement.rect, placements[i+1:]) {
				continue
			}
			active = append(active, placement)
		}
		results := make([]detachedPaint, len(active))
		pool.Parallel(len(active), func(i int) {
			results[i] = p.paintDetached(active[i].child, active[i].rect)
		})
		for _, result := range results {
			p.replayDetached(result)
		}
		return
	}
	for i, placement := range placements {
		if coveredByLater(placement.rect, placements[i+1:]) {
			continue
		}
		p.Child(placement.child, placement.rect)
	}
}

type boxPlacement struct {
	child Element
	rect  Rect
}

// coveredByLater reports whether a later sibling paints every cell of rect with
// an opaque background, so painting rect would only be overwritten.
func coveredByLater(rect Rect, later []boxPlacement) bool {
	for _, placement := range later {
		box, ok := placement.child.(Box)
		if !ok || box.Style.Background == style.Default || box.Style.Margin != (Padding{}) {
			continue
		}
		cover := placement.rect
		if rect.X >= cover.X && rect.Y >= cover.Y &&
			rect.X+rect.Width <= cover.X+cover.Width &&
			rect.Y+rect.Height <= cover.Y+cover.Height {
			return true
		}
	}
	return false
}

// boxChildRect reports the rect rect gives a child at cursor along the main
// axis, aligned across the other axis.
func boxChildRect(row bool, inner Rect, crossAvailable int, align Align, childSize Size, cursor int) Rect {
	if row {
		offset, extent := alignCross(align, childSize.Height, crossAvailable)
		return Rect{
			X:      inner.X + cursor,
			Y:      inner.Y + offset,
			Width:  min(childSize.Width, inner.Width-cursor),
			Height: extent,
		}
	}
	offset, extent := alignCross(align, childSize.Width, crossAvailable)
	return Rect{
		X:      inner.X + offset,
		Y:      inner.Y + cursor,
		Width:  extent,
		Height: min(childSize.Height, inner.Height-cursor),
	}
}

// alignCross reports where a child of size sits across the available cross axis
// and how many cells it gets.
func alignCross(align Align, size, available int) (offset, extent int) {
	if available <= 0 {
		return 0, 0
	}
	extent = min(max(size, 0), available)
	switch align {
	case AlignStart:
		return 0, extent
	case AlignCenter:
		return (available - extent) / 2, extent
	case AlignEnd:
		return available - extent, extent
	default:
		return 0, available
	}
}

// drawBorder frames area, in the painter's coordinates. A side the border does
// not select keeps its cells for the box content.
func drawBorder(p *Painter, area Rect, border BorderStyle, st style.Style) {
	top, bottom, left, right := borderSides(border)
	if area.Width <= 0 || area.Height <= 0 {
		return
	}
	glyphs := border.glyphs()
	firstX, firstY := area.X, area.Y
	lastX, lastY := firstX+area.Width-1, firstY+area.Height-1
	label, labelGap, labelPosition := border.label()
	labelTop, labelBottom := labelSide(labelPosition)
	labelFromRight := labelNearRight(labelPosition)
	labelWidth, labelX := 0, 0
	var labelY int
	if label != "" && ((labelTop && top) || (labelBottom && bottom)) {
		labelWidth = StringWidth(label)
		gap := max(labelGap, 0)
		span := labelWidth + gap*2 + 4
		if span <= area.Width {
			if labelFromRight {
				labelX = lastX - gap - labelWidth - 1
			} else {
				labelX = firstX + gap + 2
			}
			labelY = lastY
			if labelTop {
				labelY = firstY
			}
		} else {
			labelWidth = 0
		}
	}
	if top {
		p.borderRun(firstX, firstY, firstX, lastX, left, right,
			glyphs.horizontal, glyphs.topLeft, glyphs.topRight, st)
	}
	if bottom {
		p.borderRun(firstX, lastY, firstX, lastX, left, right,
			glyphs.horizontal, glyphs.bottomLeft, glyphs.bottomRight, st)
	}
	if left {
		for y := firstY; y <= lastY; y++ {
			if (y == firstY && top) || (y == lastY && bottom) {
				continue
			}
			p.Set(firstX, y, glyphs.vertical, st)
		}
	}
	if right {
		for y := firstY; y <= lastY; y++ {
			if (y == firstY && top) || (y == lastY && bottom) {
				continue
			}
			p.Set(lastX, y, glyphs.vertical, st)
		}
	}
	if labelWidth > 0 {
		p.Fill(Rect{X: labelX, Y: labelY, Width: labelWidth, Height: 1}, ' ', st)
		p.Text(labelX, labelY, label, st)
	}
}

// borderRun paints one horizontal edge, batching the middle run when the frame
// supports it and keeping the corner cells as individual writes.
func (p *Painter) borderRun(x, y, first, last int, left, right bool, horizontal, start, end rune, st style.Style) {
	if p.batch == nil {
		for cx := first; cx <= last; cx++ {
			cell := horizontal
			if cx == first && left {
				cell = start
			} else if cx == last && right {
				cell = end
			}
			p.Set(cx, y, cell, st)
		}
		return
	}
	from, to := first, last
	if left {
		p.Set(from, y, start, st)
		from++
	}
	if right {
		to--
	}
	if !left && !right {
		p.batchRow(x, y, last-first+1, horizontal, st)
		return
	}
	if from <= to {
		p.batchRow(from, y, to-from+1, horizontal, st)
	}
	if right {
		p.Set(last, y, end, st)
	}
}
