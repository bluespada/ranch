package element

// PointerRegion wraps a child and reports pointer events over its painted
// cells. It draws nothing itself; the child supplies the visible content.
type PointerRegion struct {
	Child Element
	// OnClick runs when the user clicks the region.
	OnClick func()
	// OnPress runs when the pointer presses the region.
	OnPress func()
	// OnSelect runs when a drag selection ends on the region.
	OnSelect func(string)
	// OnHover runs when the pointer moves over the region. The point is local
	// to the region.
	OnHover func(Point)
	// OnLeave runs when the pointer moves off the region.
	OnLeave func()
}

// Measure implements Element.
func (r PointerRegion) Measure(c Constraints) Size {
	if r.Child == nil {
		return Size{}
	}
	return r.Child.Measure(c)
}

// Paint implements Element.
func (r PointerRegion) Paint(p *Painter) {
	if r.Child == nil {
		return
	}
	size := p.Size()
	p.Child(r.Child, Rect{Width: size.Width, Height: size.Height})
}

func (r PointerRegion) onClick() func()        { return r.OnClick }
func (r PointerRegion) onPress() func()        { return r.OnPress }
func (r PointerRegion) onSelect() func(string) { return r.OnSelect }
func (r PointerRegion) onHover() func(Point)   { return r.OnHover }
func (r PointerRegion) onLeave() func()        { return r.OnLeave }
