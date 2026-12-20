package element

// Wrap lays children out left to right and starts a new line when the next
// child would not fit in the available width.
type Wrap struct {
	// Children are painted in order.
	Children []Element
	// Gap is the number of empty cells between two children on one line.
	Gap int
	// LineGap is the number of empty rows between two lines.
	LineGap int
}

type wrapLine struct {
	items  []wrapItem
	width  int
	height int
}

type wrapItem struct {
	index int
	size  Size
}

// Measure implements Element.
func (w Wrap) Measure(c Constraints) Size {
	lines := w.lines(c)
	width, height := 0, 0
	for i, line := range lines {
		width = max(width, line.width)
		if i > 0 {
			height += max(w.LineGap, 0)
		}
		height += line.height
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
func (w Wrap) Paint(p *Painter) {
	size := p.Size()
	if size.Width <= 0 || size.Height <= 0 {
		return
	}
	lines := w.lines(Constraints{MaxWidth: size.Width, MaxHeight: size.Height, Env: p.Env()})
	y := 0
	for _, line := range lines {
		x := 0
		for _, item := range line.items {
			child := w.Children[item.index]
			if child == nil {
				continue
			}
			p.Child(child, Rect{X: x, Y: y, Width: item.size.Width, Height: item.size.Height})
			x += item.size.Width + max(w.Gap, 0)
		}
		y += line.height + max(w.LineGap, 0)
	}
}

func (w Wrap) lines(c Constraints) []wrapLine {
	var lines []wrapLine
	line := wrapLine{}
	gap := max(w.Gap, 0)
	for i, child := range w.Children {
		if child == nil {
			continue
		}
		childSize := child.Measure(c)
		if line.width > 0 && c.MaxWidth > 0 && line.width+gap+childSize.Width > c.MaxWidth {
			lines = append(lines, line)
			line = wrapLine{}
		}
		if line.width > 0 {
			line.width += gap
		}
		line.items = append(line.items, wrapItem{index: i, size: childSize})
		line.width += childSize.Width
		line.height = max(line.height, childSize.Height)
	}
	if len(line.items) > 0 {
		lines = append(lines, line)
	}
	return lines
}
