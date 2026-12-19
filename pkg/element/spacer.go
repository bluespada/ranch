package element

// Spacer takes all free main-axis space its parent offers. Its base measure
// is zero; the flex grow weight claims the free space during distribution,
// so siblings keep their measured sizes.
type Spacer struct{}

// Measure implements Element.
func (Spacer) Measure(Constraints) Size { return Size{} }

// Paint implements Element.
func (Spacer) Paint(*Painter) {}

func (Spacer) flexGrow() int { return 1 }

func (Spacer) flexShrink() int { return 0 }

func (Spacer) flexMinMax(bool) (lower, upper int) { return 0, 0 }
