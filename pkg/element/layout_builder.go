package element

// LayoutBuilder calls Build with the constraints it receives and paints the
// returned child in its own rect. Build should be pure and cheap: it runs for
// Measure and again for Paint.
type LayoutBuilder struct {
	Build func(Constraints) Element
}

// Measure implements Element.
func (l LayoutBuilder) Measure(c Constraints) Size {
	if l.Build == nil {
		return Size{}
	}
	child := l.Build(c)
	if child == nil {
		return Size{}
	}
	size := child.Measure(c)
	if c.MaxWidth > 0 {
		size.Width = min(size.Width, c.MaxWidth)
	}
	if c.MaxHeight > 0 {
		size.Height = min(size.Height, c.MaxHeight)
	}
	return size
}

// Paint implements Element.
func (l LayoutBuilder) Paint(p *Painter) {
	if l.Build == nil {
		return
	}
	size := p.Size()
	child := l.Build(Constraints{MaxWidth: size.Width, MaxHeight: size.Height, Env: p.Env()})
	if child == nil {
		return
	}
	p.Child(child, Rect{Width: size.Width, Height: size.Height})
}
