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
	// InputBlocker is implemented by elements that absorb input over their rect
	// so elements painted before them do not receive clicks, selections,
	// scrolls, resizes, or focus.
	InputBlocker = element.InputBlocker
	// Box groups children and draws a border and a background around them.
	Box = element.Box
	// BoxStyle is the layout and appearance of a Box.
	BoxStyle = element.BoxStyle
	// Text draws a word wrapped string.
	Text = element.Text
	// Link draws a label as an OSC 8 terminal hyperlink.
	Link = element.Link
	// TextStyle is the appearance of a Text.
	TextStyle = element.TextStyle
	// WrapStyle controls text wrapping and overflow.
	WrapStyle = element.WrapStyle
	// TextOverflow selects how text past the rect width or MaxLine is handled.
	TextOverflow = element.TextOverflow
	// Input draws one line of editable text.
	Input = element.Input
	// InputStyle is the appearance of an Input.
	InputStyle = element.InputStyle
	// InputCursor is a caret position in an Input value.
	InputCursor = element.InputCursor
	// InputCursorHandler overrides built-in cursor movement.
	InputCursorHandler = element.InputCursorHandler
	// InputType selects single-line or multi-line layout.
	InputType = element.InputType
	// Image draws a picture with half-block cells.
	Image = element.Image
	// ImageStyle is the appearance of an Image.
	ImageStyle = element.ImageStyle
	// ImageSource supplies a decoded image to Image.
	ImageSource = element.ImageSource
	// ImageProtocol names how an Image draws its pixels.
	ImageProtocol = element.ImageProtocol
	// BlendMode selects how an image tint combines with pixels.
	BlendMode = element.BlendMode
	// Alignment places content in the space it was given.
	Alignment = element.Alignment
	// Anchor names the corner where a border label sits.
	Anchor = element.Anchor
	// Table draws typed rows as aligned columns.
	Table[T any] = element.Table[T]
	// Column describes one column of a Table.
	Column[T any] = element.Column[T]
	// TableStyle is the appearance of a Table.
	TableStyle = element.TableStyle
	// TableVariant selects the border style of a Table.
	TableVariant = element.TableVariant
	// Animate cycles through child frames on the frame clock.
	Animate = element.Animate
	// ScrollView shows one window of a taller child.
	ScrollView = element.ScrollView
	// ScrollStyle is the layout and scrolling behavior of a ScrollView.
	ScrollStyle = element.ScrollStyle
	// ScrollPhysics selects how a ScrollView treats an offset outside its content.
	ScrollPhysics = element.ScrollPhysics
	// ScrollBarStyle selects the scrollbar a ScrollView draws.
	ScrollBarStyle = element.ScrollBarStyle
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
	// BorderStyle is the frame a box draws: BorderOutline, BorderNone, or
	// BorderStyleCustom.
	BorderStyle = element.BorderStyle
	// BorderVariant selects the glyph set of an outline border.
	BorderVariant = element.BorderVariant
	// BorderOutline draws a single line frame around the sides it selects. A
	// BorderOutline with no side set draws every side. Variant selects square
	// or rounded corners. It can carry a label on one horizontal side with
	// BorderLabel, BorderLabelGap, and Position.
	BorderOutline = element.BorderOutline
	// BorderNone draws no frame.
	BorderNone = element.BorderNone
	// BorderStyleCustom draws a frame with caller-chosen glyphs.
	BorderStyleCustom = element.BorderStyleCustom
	// ScrollBarCustom draws a scrollbar with an application callback.
	ScrollBarCustom = element.ScrollBarCustom
	// ScrollBarMetrics is the scroll state a custom scrollbar draws from.
	ScrollBarMetrics = element.ScrollBarMetrics
	// Constraints bound a measure pass.
	Constraints = element.Constraints
	// Env is the geometry one element is laid out in: the terminal window, the box
	// the element was given, the box of its parent, and the resolved image path.
	Env = element.Env
	// ImageCapability is the image path one run resolved.
	ImageCapability = element.ImageCapability
	// ImageGraphics is the image path and sink carried in an Env.
	ImageGraphics = element.ImageGraphics
	// ImageSink receives the transmissions and usage of one frame's images.
	ImageSink = element.ImageSink
	// Builder builds a reusable flat tree that paints as an Element.
	Builder = element.Builder
	// BuilderRoot is the Element handle for one flat Builder node.
	BuilderRoot = element.BuilderRoot
	// BuilderNodeID identifies one node in a Builder.
	BuilderNodeID = element.BuilderNodeID
	// BuilderKind is the built-in element a flat Builder node draws.
	BuilderKind = element.BuilderKind
	// BuilderBoxConfig is the reusable state of a built-in Box node.
	BuilderBoxConfig = element.BuilderBoxConfig
	// BuilderTextConfig is the reusable state of a built-in Text node.
	BuilderTextConfig = element.BuilderTextConfig
	// BuilderInputConfig is the reusable state of a built-in Input node.
	BuilderInputConfig = element.BuilderInputConfig
	// BuilderImageConfig is the reusable state of a built-in Image node.
	BuilderImageConfig = element.BuilderImageConfig
	// BuilderTableConfig is the reusable state of a built-in Table node.
	BuilderTableConfig = element.BuilderTableConfig
	// BuilderScrollViewConfig is the reusable state of a built-in ScrollView node.
	BuilderScrollViewConfig = element.BuilderScrollViewConfig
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

// Input layout modes.
const (
	// InputTypeSingleLine keeps the value on one row.
	InputTypeSingleLine = element.InputTypeSingleLine
	// InputTypeMultiLine splits the value on newlines.
	InputTypeMultiLine = element.InputTypeMultiLine
)

// InputCursorEnd reports the caret position at the end of value.
func InputCursorEnd(value string) InputCursor {
	return element.InputCursorEnd(value)
}

// Text overflow modes.
const (
	// TextOverflowWrap wraps text to fit the width and is the zero value.
	TextOverflowWrap = element.TextOverflowWrap
	// TextOverflowClip drops text past the width.
	TextOverflowClip = element.TextOverflowClip
	// TextOverflowEllipsis truncates text with an ellipsis.
	TextOverflowEllipsis = element.TextOverflowEllipsis
	// TextOverflowFade truncates text and dims the last cells.
	TextOverflowFade = element.TextOverflowFade
)

// Table variants.
const (
	// TableVariantNone draws no border and is the zero value.
	TableVariantNone = element.TableVariantNone
	// TableVariantHorizontal draws joined horizontal rules between rows.
	TableVariantHorizontal = element.TableVariantHorizontal
	// TableVariantGrid draws an outer border and grid lines between cells.
	TableVariantGrid = element.TableVariantGrid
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
	// JustifyBetween is another name for JustifySpaceBetween.
	JustifyBetween = element.JustifyBetween
)

// Built-in Builder node kinds.
const (
	BuilderKindBox        = element.BuilderKindBox
	BuilderKindText       = element.BuilderKindText
	BuilderKindInput      = element.BuilderKindInput
	BuilderKindImage      = element.BuilderKindImage
	BuilderKindTable      = element.BuilderKindTable
	BuilderKindScrollView = element.BuilderKindScrollView
	BuilderKindCustom     = element.BuilderKindCustom
)

// NewBuilder returns an empty reusable flat-tree builder with room for
// capacity nodes.
func NewBuilder(capacity int) *Builder {
	return element.NewBuilder(capacity)
}

// Alignment values. Combine horizontal and vertical bits with |.
const (
	// AlignmentLeft places content at the left edge.
	AlignmentLeft Alignment = element.AlignmentLeft
	// AlignmentRight places content at the right edge.
	AlignmentRight Alignment = element.AlignmentRight
	// AlignmentCenter centers content horizontally.
	AlignmentCenter Alignment = element.AlignmentCenter
	// AlignmentTop places content at the top edge.
	AlignmentTop Alignment = element.AlignmentTop
	// AlignmentBottom places content at the bottom edge.
	AlignmentBottom Alignment = element.AlignmentBottom
	// AlignmentMiddle centers content vertically.
	AlignmentMiddle Alignment = element.AlignmentMiddle
)

// Border label anchors.
const (
	// AnchorTopLeft draws a border label on the top side near the left corner.
	AnchorTopLeft Anchor = element.AnchorTopLeft
	// AnchorTopRight draws a border label on the top side near the right corner.
	AnchorTopRight Anchor = element.AnchorTopRight
	// AnchorBottomLeft draws a border label on the bottom side near the left corner.
	AnchorBottomLeft Anchor = element.AnchorBottomLeft
	// AnchorBottomRight draws a border label on the bottom side near the right corner.
	AnchorBottomRight Anchor = element.AnchorBottomRight
)

// Image protocols.
const (
	// ImageProtocolAuto detects Kitty placeholder support from the environment
	// and falls back to half-block cells. It is the zero value.
	ImageProtocolAuto ImageProtocol = element.ImageProtocolAuto
	// ImageProtocolHalfBlock samples the image into half-block cells on every
	// terminal.
	ImageProtocolHalfBlock ImageProtocol = element.ImageProtocolHalfBlock
	// ImageProtocolKitty transmits the image once and draws placeholder cells.
	ImageProtocolKitty ImageProtocol = element.ImageProtocolKitty
	// ImageProtocolNone draws no image.
	ImageProtocolNone ImageProtocol = element.ImageProtocolNone
)

// ImageProtocolEnv names the environment variable that overrides the detected
// image protocol. It accepts kitty, blocks, and none.
const ImageProtocolEnv = element.ImageProtocolEnv

// Image blend modes.
const (
	// BlendModeNormal leaves image pixels unchanged.
	BlendModeNormal BlendMode = element.BlendModeNormal
	// BlendModeMultiply multiplies each channel by the tint.
	BlendModeMultiply BlendMode = element.BlendModeMultiply
	// BlendModeScreen screens each channel with the tint.
	BlendModeScreen BlendMode = element.BlendModeScreen
	// BlendModeOverlay overlays the tint on the image.
	BlendModeOverlay BlendMode = element.BlendModeOverlay
)

// ImageNetwork returns a source that fetches and decodes an image from an URL.
func ImageNetwork(url string) ImageSource {
	return element.ImageNetwork(url)
}

// ImageBinary returns a source from a base64 encoded image.
func ImageBinary(data string) ImageSource {
	return element.ImageBinary(data)
}

// Border variants.
const (
	// BorderVariantSquare draws light single-line corners.
	BorderVariantSquare = element.BorderVariantSquare
	// BorderVariantRounded draws rounded corners.
	BorderVariantRounded = element.BorderVariantRounded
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

// Scrollbar styles.
const (
	// ScrollBarNone draws no scrollbar and is the zero value.
	ScrollBarNone = element.ScrollBarNone
	// ScrollBarThin draws a one-column bar with a proportional thumb.
	ScrollBarThin = element.ScrollBarThin
	// ScrollBarBox draws a proportional thumb on a shaded track.
	ScrollBarBox = element.ScrollBarBox
	// ScrollBarRail draws a rail with a single position marker.
	ScrollBarRail = element.ScrollBarRail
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

// StringWidth reports how many terminal cells s occupies when drawn. A grapheme
// cluster counts by its own width, so a wide rune, a ZWJ emoji sequence, or an
// emoji modifier adds only the cells its cluster spans.
func StringWidth(s string) int {
	return element.StringWidth(s)
}
