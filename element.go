package ranch

import (
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/geometry"
	"github.com/bluespada/ranch/pkg/style"
)

// The node types, re-exported so an application can build a tree with one
// import. The documentation of each type lives in the element package.
type (
	// Element is one node of the interface tree.
	Element = element.Element
	// Frame is the cell grid a painter writes into.
	Frame = element.Frame
	// Painter draws into a frame, clipped to the rect of one element.
	Painter = element.Painter
	// Box groups children and draws a border and a background around them.
	Box = element.Box
	// BoxStyle is the layout and appearance of a Box.
	BoxStyle = element.BoxStyle
	// Text draws a word wrapped string.
	Text = element.Text
	// TextStyle is the appearance of a Text.
	TextStyle = element.TextStyle
	// Input draws one line of editable text.
	Input = element.Input
	// InputStyle is the appearance of an Input.
	InputStyle = element.InputStyle
	// Table draws typed rows as aligned columns.
	Table[T any] = element.Table[T]
	// Column describes one column of a Table.
	Column[T any] = element.Column[T]
	// TableStyle is the appearance of a Table.
	TableStyle = element.TableStyle
	// ScrollView shows one window of a taller child.
	ScrollView = element.ScrollView
	// ScrollStyle is the layout and scrolling behavior of a ScrollView.
	ScrollStyle = element.ScrollStyle
	// ScrollPhysics selects how a ScrollView treats an offset outside its content.
	ScrollPhysics = element.ScrollPhysics
	// Align places a cell inside a table column.
	Align = element.Align
	// Justify distributes Box children along the main axis.
	Justify = element.Justify
	// BoxAlign places Box children across the main axis.
	BoxAlign = element.BoxAlign
	// ResizeEdges selects the Box edges a pointer drag can move.
	ResizeEdges = element.ResizeEdges
	// Flex is the axis a box stacks its children along.
	Flex = element.Flex
	// StylePadding is the space between a border and its children.
	StylePadding = element.StylePadding
	// BorderStyle is the frame a box draws: BorderOutline or BorderNone.
	BorderStyle = element.BorderStyle
	// BorderOutline draws a single line frame around the sides it selects. A
	// BorderOutline with no side set draws every side.
	BorderOutline = element.BorderOutline
	// BorderNone draws no frame.
	BorderNone = element.BorderNone
	// Constraints bound a measure pass.
	Constraints = element.Constraints
	// Env is the geometry one element is laid out in: the terminal window, the box
	// the element was given, and the box of its parent.
	Env = element.Env
	// Node is one element of a painted frame with the rect it occupied.
	Node = element.Node
	// Point is a cell position.
	Point = geometry.Point
	// Size is a width and height in terminal cells.
	Size = element.Size
	// Rect is a rectangle in terminal cells.
	Rect = element.Rect
	// Style is the appearance of a cell, as the renderer stores it.
	Style = style.Style
	// Color identifies one terminal color.
	Color = style.Color
	// Attrs is a set of text attributes, the low level form of the TextStyle
	// flags.
	Attrs = style.Attrs
)

// Flex directions.
const (
	// StyleFlexCol stacks children from top to bottom and is the zero value.
	StyleFlexCol = element.StyleFlexCol
	// StyleFlexRow places children from left to right.
	StyleFlexRow = element.StyleFlexRow
)

// Table cell alignments.
const (
	// AlignLeft places a cell at the start of its column and is the zero value.
	AlignLeft = element.AlignLeft
	// AlignRight places a cell at the end of its column.
	AlignRight = element.AlignRight
	// AlignCenter centers a cell in its column.
	AlignCenter = element.AlignCenter
)

// Box justification values.
const (
	// JustifyStart packs children from the start of the main axis.
	JustifyStart = element.JustifyStart
	// JustifyCenter centers children on the main axis.
	JustifyCenter = element.JustifyCenter
	// JustifyEnd packs children against the end of the main axis.
	JustifyEnd = element.JustifyEnd
	// JustifySpaceBetween puts free space between the children.
	JustifySpaceBetween = element.JustifySpaceBetween
)

// Box cross-axis alignment values.
const (
	// BoxAlignStretch gives every child the full cross axis and is the zero value.
	BoxAlignStretch = element.BoxAlignStretch
	// BoxAlignStart places children at the start of the cross axis.
	BoxAlignStart = element.BoxAlignStart
	// BoxAlignCenter centers children on the cross axis.
	BoxAlignCenter = element.BoxAlignCenter
	// BoxAlignEnd places children at the end of the cross axis.
	BoxAlignEnd = element.BoxAlignEnd
)

// Scroll physics values.
const (
	// ScrollClamping clamps the offset to the content and is the zero value.
	ScrollClamping = element.ScrollClamping
	// ScrollBounce lets the offset pass the ends by up to one viewport.
	ScrollBounce = element.ScrollBounce
	// ScrollNever pins the offset to zero.
	ScrollNever = element.ScrollNever
)

// Box resize edges. Combine values with |.
const (
	// ResizeTop lets the pointer drag the top edge.
	ResizeTop = element.ResizeTop
	// ResizeRight lets the pointer drag the right edge.
	ResizeRight = element.ResizeRight
	// ResizeBottom lets the pointer drag the bottom edge.
	ResizeBottom = element.ResizeBottom
	// ResizeLeft lets the pointer drag the left edge.
	ResizeLeft = element.ResizeLeft
)

// Colors. ColorDefault leaves the terminal's own color in place.
const (
	ColorDefault Color = style.Default

	ColorBlack   Color = style.Black
	ColorRed     Color = style.Red
	ColorGreen   Color = style.Green
	ColorYellow  Color = style.Yellow
	ColorBlue    Color = style.Blue
	ColorMagenta Color = style.Magenta
	ColorCyan    Color = style.Cyan
	ColorWhite   Color = style.White

	ColorBrightBlack   Color = style.BrightBlack
	ColorBrightRed     Color = style.BrightRed
	ColorBrightGreen   Color = style.BrightGreen
	ColorBrightYellow  Color = style.BrightYellow
	ColorBrightBlue    Color = style.BrightBlue
	ColorBrightMagenta Color = style.BrightMagenta
	ColorBrightCyan    Color = style.BrightCyan
	ColorBrightWhite   Color = style.BrightWhite
)

// Palette returns the color at index of the 256 color palette.
func Palette(index uint8) Color {
	return style.Palette(index)
}

// Hex returns the 24 bit color packed as 0xRRGGBB.
func Hex(rgb uint32) Color {
	return style.Hex(rgb)
}

// RGB returns the 24 bit color built from its channels.
func RGB(r, g, b uint8) Color {
	return style.RGB(r, g, b)
}
