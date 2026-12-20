package ranch

import "github.com/bluespada/ranch/pkg/style"

// Divider paints the one-cell rule between two Split panes.
type Divider struct {
	Char rune
	Axis SplitAxis
}

// Measure implements Element.
func (d Divider) Measure(Constraints) Size {
	return Size{Width: 1, Height: 1}
}

// Paint implements Element.
func (d Divider) Paint(p *Painter) {
	size := p.Size()
	st := style.Style{Fg: style.BrightBlack, Attrs: style.Dim}
	if d.Axis == SplitHorizontal {
		for y := range size.Height {
			p.Set(0, y, d.Char, st)
		}
		return
	}
	for x := range size.Width {
		p.Set(x, 0, d.Char, st)
	}
}

// SplitAxis selects the axis the panes of a Split are stacked along.
type SplitAxis uint8

// Split axes. SplitHorizontal is the zero value.
const (
	// SplitHorizontal places the panes left and right with a vertical divider.
	SplitHorizontal SplitAxis = iota
	// SplitVertical places the panes top and bottom with a horizontal divider.
	SplitVertical
)

// Split places two panes beside each other with a draggable divider.
type Split struct {
	Axis SplitAxis
	// First is the pane on the left or above the divider.
	First Element
	// Second is the pane on the right or below the divider.
	Second Element
	// Size is the main-axis extent of the first pane before clamping.
	Size int
	// Min and Max bound the size of the first pane. Zero means unbounded.
	Min, Max int
	// OnResize receives the resolved size of the first pane after a drag.
	OnResize func(size int)
}

// FlexGrow reports that a Split takes the free main-axis space in its parent,
// so a split tree fills the frame instead of shrinking to its first pane plus
// a divider and the second pane's content.
func (Split) FlexGrow() int { return 1 }

// FlexShrink reports that a Split gives up main-axis space down to its minimum
// when its parent is too short for its measured size.
func (Split) FlexShrink() int { return 1 }

// FlexMinMax reports no bounds beyond the sizes the panes already clamp.
func (Split) FlexMinMax(bool) (lower, upper int) { return 0, 0 }

// Measure implements Element.
func (s Split) Measure(c Constraints) Size {
	return s.box(c.MaxWidth, c.MaxHeight).Measure(c)
}

// Paint implements Element.
func (s Split) Paint(p *Painter) {
	size := p.Size()
	s.box(size.Width, size.Height).Paint(p)
	axis := s.Axis == SplitHorizontal
	available := size.Height
	if axis {
		available = size.Width
	}
	pane := clampSplitSize(s.Size, s.Min, s.Max, available)
	handle := s.handle(pane, available)
	handle.base = pane + 1
	rect := Rect{X: 0, Y: 0, Width: pane + 1, Height: size.Height}
	if !axis {
		rect = Rect{X: 0, Y: 0, Width: size.Width, Height: pane + 1}
	}
	p.Child(dividerOverlay{handle: handle}, rect)
}

func (s Split) box(width, height int) Box {
	axis := s.Axis == SplitHorizontal
	available := height
	if axis {
		available = width
	}
	size := clampSplitSize(s.Size, s.Min, s.Max, available)
	first := Box{Children: []Element{s.First}}
	second := Box{Style: BoxStyle{Grow: 1, Shrink: 1}, Children: []Element{s.Second}}
	dividerStyle := BoxStyle{}
	if axis {
		first.Style.Width = size
		second.Style.Width = 1
		dividerStyle.Width = 1
	} else {
		first.Style.Height = size
		second.Style.Height = 1
		dividerStyle.Height = 1
	}
	outer := StyleFlexCol
	if axis {
		outer = StyleFlexRow
	}
	return Box{
		Style: BoxStyle{Flex: outer, Grow: 1},
		Children: []Element{
			first,
			dividerBox{
				style:  dividerStyle,
				handle: s.handle(size, available),
			},
			second,
		},
	}
}

// handle reports the divider drag handle for a first pane of pane cells.
func (s Split) handle(pane, available int) dividerHandle {
	axis := s.Axis == SplitHorizontal
	char := "─"
	if axis {
		char = "│"
	}
	return dividerHandle{
		divider: Divider{Char: []rune(char)[0], Axis: s.Axis},
		onResize: func(resized int) {
			if s.OnResize != nil {
				s.OnResize(clampSplitSize(resized, s.Min, s.Max, available))
			}
		},
		axis: axis, start: pane, min: s.Min, max: s.Max, available: available, base: 1,
	}
}

// dividerBox stretches one cell along the cross axis so every divider cell is
// a resize target and the rule spans the full length of the split.
type dividerBox struct {
	style  BoxStyle
	handle dividerHandle
}

// Measure implements Element.
func (d dividerBox) Measure(c Constraints) Size {
	return d.handle.Measure(c)
}

// Paint implements Element.
func (d dividerBox) Paint(p *Painter) {
	style := d.style
	if d.handle.axis {
		style.Height = p.Size().Height
	} else {
		style.Width = p.Size().Width
	}
	Box{Style: style, Draw: func(p *Painter, _ Rect) { d.handle.divider.Paint(p) }}.Paint(p)
}

// ResizeHandle implements Resizable.
func (d dividerBox) ResizeHandle() (func(Size), ResizeEdges) {
	return d.handle.ResizeHandle()
}

// ResizeLimits implements ResizeLimits.
func (d dividerBox) ResizeLimits() (Size, Size) { return d.handle.ResizeLimits() }

// clampSplitSize bounds a dragged first pane to Min, Max, and the space left
// after the one-cell divider for the second pane. available includes the divider.
func clampSplitSize(size, minSize, maxSize, available int) int {
	if available > 0 {
		minSize = min(minSize, max(available-2, 0))
	}
	if minSize > 0 && size < minSize {
		size = minSize
	}
	if maxSize > 0 && size > maxSize {
		size = maxSize
	}
	if available > 0 && size > available-2 {
		size = max(available-2, 0)
	}
	if minSize > 0 && size < minSize {
		size = minSize
	}
	return max(size, 0)
}

// dividerOverlay makes the pane-sized handle the pointer's resize target while
// painting nothing itself.
type dividerOverlay struct {
	handle dividerHandle
}

// Measure implements Element.
func (o dividerOverlay) Measure(Constraints) Size { return Size{} }

// Paint implements Element.
func (o dividerOverlay) Paint(*Painter) {}

// ResizeHandle implements Resizable.
func (o dividerOverlay) ResizeHandle() (func(Size), ResizeEdges) {
	return o.handle.ResizeHandle()
}

// ResizeLimits implements ResizeLimits.
func (o dividerOverlay) ResizeLimits() (Size, Size) { return o.handle.ResizeLimits() }

// dividerHandle converts a drag of the resize target into a pane size. The
// resolved extent is base plus the total pointer delta.
type dividerHandle struct {
	divider   Divider
	onResize  func(int)
	axis      bool
	start     int
	base      int
	min, max  int
	available int
}

// Measure implements Element.
func (d dividerHandle) Measure(Constraints) Size {
	size := d.divider.Measure(Constraints{})
	if d.axis {
		size.Height = 1
	} else {
		size.Width = 1
	}
	return size
}

// ResizeHandle implements Resizable.
func (d dividerHandle) ResizeHandle() (func(Size), ResizeEdges) {
	if d.onResize == nil {
		return nil, 0
	}
	edges := ResizeBottom
	if d.axis {
		edges = ResizeRight
	}
	base := max(d.base, 1)
	return func(resized Size) {
		delta := 0
		if d.axis {
			delta = resized.Width - base
		} else {
			delta = resized.Height - base
		}
		d.onResize(d.start + delta)
	}, edges
}

// ResizeLimits implements ResizeLimits in handle units so the engine clamps the
// dragged extent, not the pane size.
func (d dividerHandle) ResizeLimits() (Size, Size) {
	base := max(d.base, 1)
	lower := base + min(d.min-d.start, 0)
	upper := 0
	if d.max > 0 {
		upper = base + max(d.max-d.start, 0)
	}
	if d.available > 0 {
		bound := max(d.available-2+base-d.start, 0)
		if upper <= 0 || bound < upper {
			upper = bound
		}
	}
	if d.axis {
		return Size{Width: lower}, Size{Width: upper}
	}
	return Size{Height: lower}, Size{Height: upper}
}
