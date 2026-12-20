package element

import "github.com/bluespada/ranch/pkg/style"

// Separator draws a one-cell rule. The horizontal form fills its rect with a
// row of Char; the vertical form fills its rect with a column of Char.
type Separator struct {
	// Vertical draws a column instead of a row.
	Vertical bool
	// Char is the rule rune. Zero uses '─' horizontally and '│' vertically.
	Char rune
	// Color is the rule foreground.
	Color style.Color
}

// Measure implements Element.
func (s Separator) Measure(c Constraints) Size {
	if s.Vertical {
		return Size{Width: 1, Height: 0}
	}
	return Size{Width: 0, Height: 1}
}

// Paint implements Element.
func (s Separator) Paint(p *Painter) {
	size := p.Size()
	if size.Width <= 0 || size.Height <= 0 {
		return
	}
	ch := s.Char
	if ch == 0 {
		if s.Vertical {
			ch = '│'
		} else {
			ch = '─'
		}
	}
	appearance := style.Style{Fg: s.Color}
	if s.Vertical {
		for y := 0; y < size.Height; y++ {
			p.Set(0, y, ch, appearance)
		}
		return
	}
	for x := 0; x < size.Width; x++ {
		p.Set(x, 0, ch, appearance)
	}
}
