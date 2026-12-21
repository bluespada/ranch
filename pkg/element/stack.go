package element

// Stack paints its children over one another in the same rect. A child that is
// not a Positioned is placed at the top left with the size it measures.
type Stack struct {
	// Children are painted in order, so a later child covers an earlier one.
	Children []Element
}

// Positioned places its child at an offset inside a Stack. Left and Top place
// the child from the top left. A positive Right or Bottom places it from that
// edge instead. Width and Height fix the child's size when positive.
type Positioned struct {
	Child Element
	Left  int
	Top   int
	// Right and Bottom place the child from the opposite edge when positive.
	Right  int
	Bottom int
	// Width and Height fix the child's size when positive.
	Width  int
	Height int
}

// Measure implements Element.
func (s Stack) Measure(c Constraints) Size {
	width, height := 0, 0
	for _, child := range s.Children {
		if child == nil {
			continue
		}
		if positioned, ok := positionedOf(child); ok {
			if positioned.Child == nil {
				continue
			}
			childSize := positioned.Child.Measure(Constraints{
				MaxWidth:  constraintWidth(c.MaxWidth, positioned.Width),
				MaxHeight: constraintHeight(c.MaxHeight, positioned.Height),
				Env:       c.Env,
			})
			w := positioned.Width
			if w <= 0 {
				w = childSize.Width
			}
			h := positioned.Height
			if h <= 0 {
				h = childSize.Height
			}
			width = max(width, positioned.Left+w, positioned.Right+w)
			height = max(height, positioned.Top+h, positioned.Bottom+h)
			continue
		}
		childSize := child.Measure(c)
		width = max(width, childSize.Width)
		height = max(height, childSize.Height)
	}
	if c.MaxWidth > 0 {
		width = min(width, c.MaxWidth)
	}
	if c.MaxHeight > 0 {
		height = min(height, c.MaxHeight)
	}
	return Size{Width: width, Height: height}
}

// Paint implements Element.
func (s Stack) Paint(p *Painter) {
	size := p.Size()
	if size.Width <= 0 || size.Height <= 0 {
		return
	}
	placements := takePlacements(p.env.layout, len(s.Children))
	defer putPlacements(p.env.layout, placements)
	for _, child := range s.Children {
		if child == nil {
			continue
		}
		positioned, ok := positionedOf(child)
		if !ok {
			childSize := child.Measure(Constraints{MaxWidth: size.Width, MaxHeight: size.Height, Env: p.Env()})
			placements = append(placements, boxPlacement{
				child: child,
				rect:  Rect{Width: min(childSize.Width, size.Width), Height: min(childSize.Height, size.Height)},
			})
			continue
		}
		if positioned.Child == nil {
			continue
		}
		childSize := positioned.Child.Measure(Constraints{
			MaxWidth:  constraintWidth(size.Width, positioned.Width),
			MaxHeight: constraintHeight(size.Height, positioned.Height),
			Env:       p.Env(),
		})
		w := positioned.Width
		if w <= 0 {
			w = childSize.Width
		}
		h := positioned.Height
		if h <= 0 {
			h = childSize.Height
		}
		x, y := positioned.Left, positioned.Top
		if positioned.Right > 0 {
			x = size.Width - positioned.Right - w
		}
		if positioned.Bottom > 0 {
			y = size.Height - positioned.Bottom - h
		}
		placements = append(placements, boxPlacement{
			child: positioned.Child,
			rect:  Rect{X: x, Y: y, Width: w, Height: h},
		})
	}
	for i, placement := range placements {
		if coveredByLater(placement.rect, placements[i+1:]) {
			continue
		}
		p.Child(placement.child, placement.rect)
	}
}

func positionedOf(child Element) (Positioned, bool) {
	if positioned, ok := child.(Positioned); ok {
		return positioned, true
	}
	positioned, ok := child.(*Positioned)
	if !ok || positioned == nil {
		return Positioned{}, false
	}
	return *positioned, true
}

func constraintWidth(maxWidth, fixed int) int {
	if fixed > 0 && (maxWidth <= 0 || fixed < maxWidth) {
		return fixed
	}
	return maxWidth
}

func constraintHeight(maxHeight, fixed int) int {
	if fixed > 0 && (maxHeight <= 0 || fixed < maxHeight) {
		return fixed
	}
	return maxHeight
}

// Measure implements Element. A Positioned used outside a Stack measures its
// child at the child's own size.
func (p Positioned) Measure(c Constraints) Size {
	if p.Child == nil {
		return Size{}
	}
	size := p.Child.Measure(Constraints{
		MaxWidth:  constraintWidth(c.MaxWidth, p.Width),
		MaxHeight: constraintHeight(c.MaxHeight, p.Height),
		Env:       c.Env,
	})
	if p.Width > 0 {
		size.Width = p.Width
	}
	if p.Height > 0 {
		size.Height = p.Height
	}
	if c.MaxWidth > 0 {
		size.Width = min(size.Width, c.MaxWidth)
	}
	if c.MaxHeight > 0 {
		size.Height = min(size.Height, c.MaxHeight)
	}
	return size
}

// Paint implements Element. A Positioned used outside a Stack paints its child
// in the painter rect.
func (p Positioned) Paint(painter *Painter) {
	if p.Child == nil {
		return
	}
	painter.Child(p.Child, Rect{Width: painter.Size().Width, Height: painter.Size().Height})
}
