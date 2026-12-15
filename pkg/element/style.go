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

// Justify distributes children along the main axis of a Box.
type Justify uint8

// Justify values. JustifyStart is the zero value.
const (
	// JustifyStart packs children from the start of the main axis.
	JustifyStart Justify = iota
	// JustifyCenter centers the children on the main axis.
	JustifyCenter
	// JustifyEnd packs children against the end of the main axis.
	JustifyEnd
	// JustifySpaceBetween puts the free space between the children, with the
	// first child at the start and the last at the end.
	JustifySpaceBetween
)

// BoxAlign places children across the main axis of a Box.
type BoxAlign uint8

// BoxAlign values. BoxAlignStretch is the zero value, so children get the full
// cross axis unless the box asks otherwise.
const (
	// BoxAlignStretch gives every child the full cross axis of the box.
	BoxAlignStretch BoxAlign = iota
	// BoxAlignStart places the child at the start of the cross axis.
	BoxAlignStart
	// BoxAlignCenter centers the child on the cross axis.
	BoxAlignCenter
	// BoxAlignEnd places the child at the end of the cross axis.
	BoxAlignEnd
)

// StylePadding is the space a Box reserves between its border and its children.
type StylePadding struct {
	// Top is the number of empty rows above the children.
	Top int
	// Right is the number of empty columns to the right of the children.
	Right int
	// Bottom is the number of empty rows below the children.
	Bottom int
	// Left is the number of empty columns to the left of the children.
	Left int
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
	// Top draws the top side.
	Top bool
	// Bottom draws the bottom side.
	Bottom bool
	// Left draws the left side.
	Left bool
	// Right draws the right side.
	Right bool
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
	// Width fixes the outer width of the box, border and padding included, when
	// positive. Zero fits the content.
	Width int
	// Height fixes the outer height of the box, border and padding included, when
	// positive. Zero fits the content.
	Height int
	// Justify distributes children along the main axis when the box has spare
	// room from Width, Height, or the parent.
	Justify Justify
	// Align places children across the main axis. The zero value stretches
	// them to the box.
	Align BoxAlign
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
	// Bold draws the text in a heavier weight.
	Bold bool
	// Dim draws the text fainter.
	Dim bool
	// Italic draws the text in italics.
	Italic bool
	// Underline draws a line under the text.
	Underline bool
	// Reverse swaps the foreground and background.
	Reverse bool
	// Strike draws a line through the text.
	Strike bool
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
