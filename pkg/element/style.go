package element

import "github.com/bluespada/ranch/pkg/style"

// Flex selects the axis a Box stacks its children along.
type Flex uint8

// Flex directions. StyleFlexCol is the zero value.
const (
	// StyleFlexCol stacks children from top to bottom.
	StyleFlexCol Flex = iota
	// StyleFlexRow places children from left to right.
	StyleFlexRow
)

// StylePadding is the space a Box reserves between its border and its children.
type StylePadding struct {
	Top    int
	Right  int
	Bottom int
	Left   int
}

// Horizontal reports the cells the padding uses on the left and the right.
func (p StylePadding) Horizontal() int {
	return p.Left + p.Right
}

// Vertical reports the cells the padding uses on the top and the bottom.
func (p StylePadding) Vertical() int {
	return p.Top + p.Bottom
}

// BorderStyle is the frame a Box draws around its children. The implementations
// are BorderOutline and BorderNone; a nil BorderStyle draws nothing.
type BorderStyle interface {
	// sides reports which sides the border draws.
	sides() (top, bottom, left, right bool)
	// border keeps the set of implementations closed to this package.
	border()
}

// BorderNone draws no frame.
type BorderNone struct{}

func (BorderNone) sides() (top, bottom, left, right bool) {
	return false, false, false, false
}

func (BorderNone) border() {}

// BorderOutline draws a single line frame.
//
// A BorderOutline with no side set draws all four sides, so BorderOutline{}
// frames the box and BorderOutline{Bottom: true} draws only the bottom line.
type BorderOutline struct {
	Top    bool
	Bottom bool
	Left   bool
	Right  bool
}

func (b BorderOutline) sides() (top, bottom, left, right bool) {
	if !b.Top && !b.Bottom && !b.Left && !b.Right {
		return true, true, true, true
	}
	return b.Top, b.Bottom, b.Left, b.Right
}

func (BorderOutline) border() {}

// borderSides reports the sides a border draws, treating no border as no sides.
func borderSides(border BorderStyle) (top, bottom, left, right bool) {
	if border == nil {
		return false, false, false, false
	}
	return border.sides()
}

// borderChrome reports the cells a border spends on each axis.
func borderChrome(border BorderStyle) (horizontal, vertical int) {
	top, bottom, left, right := borderSides(border)
	return cells(left) + cells(right), cells(top) + cells(bottom)
}

// cells reports 1 when a side is drawn.
func cells(drawn bool) int {
	if drawn {
		return 1
	}
	return 0
}

// BoxStyle is the layout and appearance of a Box.
type BoxStyle struct {
	// Flex is the axis children are stacked along.
	Flex Flex
	// Gap is the number of empty cells between two children.
	Gap int
	// Padding is the space between the border and the children.
	Padding StylePadding
	// Border is the frame drawn around the box.
	Border BorderStyle
	// Color colors the border.
	Color style.Color
	// Background fills the whole rect of the box, including padding and border
	// cells.
	Background style.Color
}

// borderAppearance reports the style the border is drawn with.
func (s BoxStyle) borderAppearance() style.Style {
	return style.Style{Fg: s.Color}
}

// fillAppearance reports the style the box background is painted with.
func (s BoxStyle) fillAppearance() style.Style {
	return style.Style{Bg: s.Background}
}

// InputStyle is the appearance of an Input.
type InputStyle struct {
	// Color is the value foreground.
	Color style.Color
	// Background fills the whole input row.
	Background style.Color
	// Placeholder is the placeholder foreground.
	Placeholder style.Color
	// Cursor is the background of the cursor cell. Default reverses the cell
	// instead.
	Cursor style.Color
}

// TextStyle is the appearance of a Text.
type TextStyle struct {
	// Color is the foreground color.
	Color style.Color
	// Background is the background color.
	Background style.Color
	// Bold, Dim, Italic, Underline, Reverse and Strike turn on one text
	// attribute each. A terminal that does not support one ignores it.
	Bold      bool
	Dim       bool
	Italic    bool
	Underline bool
	Reverse   bool
	Strike    bool
}

// appearance converts the per attribute fields into one style.Style.
func (s TextStyle) appearance() style.Style {
	attrs := style.Attrs(0)
	for _, entry := range [...]struct {
		on   bool
		attr style.Attrs
	}{
		{s.Bold, style.Bold},
		{s.Dim, style.Dim},
		{s.Italic, style.Italic},
		{s.Underline, style.Underline},
		{s.Reverse, style.Reverse},
		{s.Strike, style.Strike},
	} {
		if entry.on {
			attrs |= entry.attr
		}
	}
	return style.Style{Fg: s.Color, Bg: s.Background, Attrs: attrs}
}
