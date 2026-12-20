package element

// Clip paints its child inside a rect and drops cells outside it. A zero Rect
// clips to the whole element rect.
type Clip struct {
	Child Element
	// Rect is the visible window in the Clip element's coordinates.
	Rect Rect
}

// Measure implements Element.
func (c Clip) Measure(cons Constraints) Size {
	if c.Child == nil {
		return Size{}
	}
	size := c.Child.Measure(cons)
	if cons.MaxWidth > 0 {
		size.Width = min(size.Width, cons.MaxWidth)
	}
	if cons.MaxHeight > 0 {
		size.Height = min(size.Height, cons.MaxHeight)
	}
	return size
}

// Paint implements Element.
func (c Clip) Paint(p *Painter) {
	if c.Child == nil {
		return
	}
	size := p.Size()
	clip := c.Rect
	if clip.Empty() {
		clip = Rect{Width: size.Width, Height: size.Height}
	}
	p.ChildClipped(c.Child, Rect{Width: size.Width, Height: size.Height}, clip)
}
