package element

// ScrollPhysics selects how a ScrollView treats an offset outside its content.
type ScrollPhysics uint8

// Scroll physics values. ScrollClamping is the zero value.
const (
	// ScrollClamping clamps the offset to the content, so the view stops at the
	// first and last row.
	ScrollClamping ScrollPhysics = iota
	// ScrollBounce lets the offset pass the ends by up to one viewport, which is
	// what a spring animation overshoots into.
	ScrollBounce
	// ScrollNever pins the offset to zero and draws the content from the top.
	ScrollNever
)

// ScrollStyle is the layout and scrolling behavior of a ScrollView.
type ScrollStyle struct {
	// Width fixes the viewport width. Zero takes the parent width, or the child
	// width when the parent does not limit it.
	Width int
	// Height fixes the viewport height. Zero fills the height the parent allows,
	// or the child height when the parent does not limit it.
	Height int
	// ShrinkWrap makes the viewport take the child height instead of filling the
	// parent height, up to the height the parent allows. It is the inline case: a
	// block that grows with its content and never taller than the screen.
	ShrinkWrap bool
	// Physics clamps or lets the offset overshoot. Zero clamps.
	Physics ScrollPhysics
}

// ScrollView shows one window of a taller child. The application owns Offset, as
// it owns Input.Value: render ScrollView with the offset from state, and move that
// state from OnScroll or key handlers.
//
// The whole child is laid out, and the painter clips it to the viewport. Only
// the part intersecting the viewport is painted, so content outside the window
// appears through the cell diff as it scrolls in without being repainted while
// hidden.
type ScrollView struct {
	// Style is the layout and scrolling behavior of the view.
	Style ScrollStyle
	// Offset is the number of content rows hidden above the viewport. Positive
	// scrolls down into the content.
	Offset int
	// Child is the content, measured at its full height and clipped to the view.
	Child Element
	// OnScroll runs when the pointer wheel scrolls the view. delta is the number of
	// rows to add to Offset, positive to scroll down. The application clamps and
	// stores the new offset; it decides whether the scroll is animated.
	OnScroll func(delta int)
}

// Measure implements Element. The child is measured at its full height so the
// viewport height and the offset range follow the content.
func (s ScrollView) Measure(c Constraints) Size {
	availableWidth := c.MaxWidth
	if s.Style.Width > 0 && (availableWidth <= 0 || s.Style.Width < availableWidth) {
		availableWidth = s.Style.Width
	}
	var child Size
	if s.Child != nil {
		child = s.Child.Measure(Constraints{MaxWidth: availableWidth, Env: c.Env})
	}
	width := availableWidth
	if s.Style.Width > 0 {
		width = s.Style.Width
	} else if width <= 0 {
		width = child.Width
	}
	if c.MaxWidth > 0 {
		width = min(width, c.MaxWidth)
	}
	height := child.Height
	if s.Style.Height > 0 {
		height = s.Style.Height
	} else if !s.Style.ShrinkWrap && c.MaxHeight > 0 {
		height = c.MaxHeight
	}
	if c.MaxHeight > 0 {
		height = min(height, c.MaxHeight)
	}
	return Size{Width: max(width, 0), Height: max(height, 0)}
}

// Paint implements Element. It lays the child out at its full height, moves it up
// by the resolved offset, and clips the painted cells to the viewport.
func (s ScrollView) Paint(p *Painter) {
	size := p.Size()
	if s.Child == nil || size.Width <= 0 || size.Height <= 0 {
		return
	}
	child := s.Child.Measure(Constraints{MaxWidth: size.Width, Env: p.Env()})
	contentHeight := max(child.Height, 1)
	offset := s.Offset
	maxOffset := max(contentHeight-size.Height, 0)
	switch s.Style.Physics {
	case ScrollNever:
		offset = 0
	case ScrollBounce:
		offset = min(max(offset, -size.Height), maxOffset+size.Height)
	default:
		offset = min(max(offset, 0), maxOffset)
	}
	p.ChildClipped(s.Child, Rect{
		X:      0,
		Y:      -offset,
		Width:  size.Width,
		Height: contentHeight,
	}, Rect{Width: size.Width, Height: size.Height})
}
