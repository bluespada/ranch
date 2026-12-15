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
	// OnClick runs when the user clicks the box.
	OnClick func()
	// OnSelect runs when a drag selection ends on this box. It receives the
	// selected text, and the application decides whether to copy it, store it, or
	// ignore it.
	OnSelect func(text string)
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
	inner := Constraints{MaxWidth: c.MaxWidth, MaxHeight: c.MaxHeight, Env: c.Env}
	if c.MaxWidth > 0 {
		inner.MaxWidth = max(c.MaxWidth-chromeWidth, 1)
	}
	if c.MaxHeight > 0 {
		inner.MaxHeight = max(c.MaxHeight-chromeHeight, 1)
	}
	var width, height int
	for i, child := range b.Children {
		constraints := inner
		if row {
			if inner.MaxWidth > 0 {
				constraints.MaxWidth = max(inner.MaxWidth-width, 1)
			}
		} else if inner.MaxHeight > 0 {
			constraints.MaxHeight = max(inner.MaxHeight-height, 1)
		}
		size := child.Measure(constraints)
		if i > 0 {
			if row {
				width += max(b.Style.Gap, 0)
			} else {
				height += max(b.Style.Gap, 0)
			}
		}
		if row {
			width += size.Width
			height = max(height, size.Height)
			continue
		}
		height += size.Height
		width = max(width, size.Width)
	}
	size := Size{Width: width + chromeWidth, Height: height + chromeHeight}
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
	if !b.Style.fillAppearance().IsDefault() {
		p.Fill(Rect{Width: size.Width, Height: size.Height}, ' ', b.Style.fillAppearance())
	}
	padding := b.Style.Padding
	inner := Rect{
		X:      padding.Left,
		Y:      padding.Top,
		Width:  size.Width - padding.Horizontal(),
		Height: size.Height - padding.Vertical(),
	}
	top, bottom, left, right := borderSides(b.Style.Border)
	if top || bottom || left || right {
		drawBorder(p, size, b.Style.Border, b.Style.borderAppearance())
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
	row := b.Style.Flex == StyleFlexRow
	limit := inner.Height
	if row {
		limit = inner.Width
	}
	cursor := 0
	for i, child := range b.Children {
		if i > 0 {
			cursor += max(b.Style.Gap, 0)
		}
		if cursor >= limit {
			return
		}
		rect := Rect{X: inner.X, Y: inner.Y + cursor, Width: inner.Width}
		constraints := Constraints{MaxWidth: inner.Width, MaxHeight: inner.Height - cursor}
		if row {
			rect = Rect{X: inner.X + cursor, Y: inner.Y, Height: inner.Height}
			constraints = Constraints{MaxWidth: inner.Width - cursor, MaxHeight: inner.Height}
		}
		childSize := child.Measure(constraints)
		if row {
			rect.Width = min(childSize.Width, inner.Width-cursor)
			cursor += rect.Width
		} else {
			rect.Height = min(childSize.Height, inner.Height-cursor)
			cursor += rect.Height
		}
		p.Child(child, rect)
	}
}

// frameRunes are the cells a single line frame is drawn with.
var frameRunes = struct {
	topLeft     rune
	topRight    rune
	bottomLeft  rune
	bottomRight rune
	horizontal  rune
	vertical    rune
}{'┌', '┐', '└', '┘', '─', '│'}

// drawBorder frames a rect of the given size, in the painter's coordinates. A
// side the border does not select keeps its cells for the box content.
func drawBorder(p *Painter, size Size, border BorderStyle, st style.Style) {
	top, bottom, left, right := borderSides(border)
	if size.Width <= 0 || size.Height <= 0 {
		return
	}
	lastX, lastY := size.Width-1, size.Height-1
	if top {
		for x := 0; x <= lastX; x++ {
			cell := frameRunes.horizontal
			switch {
			case x == 0 && left:
				cell = frameRunes.topLeft
			case x == lastX && right:
				cell = frameRunes.topRight
			}
			p.Set(x, 0, cell, st)
		}
	}
	if bottom {
		for x := 0; x <= lastX; x++ {
			cell := frameRunes.horizontal
			switch {
			case x == 0 && left:
				cell = frameRunes.bottomLeft
			case x == lastX && right:
				cell = frameRunes.bottomRight
			}
			p.Set(x, lastY, cell, st)
		}
	}
	if left {
		for y := 0; y <= lastY; y++ {
			if (y == 0 && top) || (y == lastY && bottom) {
				continue
			}
			p.Set(0, y, frameRunes.vertical, st)
		}
	}
	if right {
		for y := 0; y <= lastY; y++ {
			if (y == 0 && top) || (y == lastY && bottom) {
				continue
			}
			p.Set(lastX, y, frameRunes.vertical, st)
		}
	}
}
